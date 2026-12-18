package archive

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/skantuz/gosapp/internal/model"
)

// ExportChat writes the locally archived history of chatID as a plain-text transcript
// or as a ZIP archive containing chat.txt plus any locally downloaded attachments.
func (a *Archive) ExportChat(chatID model.ChatID, format model.ExportFormat, dstPath string) (int, error) {
	chat, ok, err := a.GetChat(chatID)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, fmt.Errorf("chat %q not found", chatID)
	}

	msgs, err := a.loadAllMessages(chatID)
	if err != nil {
		return 0, err
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o700); err != nil {
		return 0, err
	}

	transcript := FormatTranscript(chat, msgs)

	switch format {
	case model.ExportZIP:
		if err := writeExportZIP(dstPath, transcript, msgs); err != nil {
			return 0, err
		}
		return len(msgs), nil
	default:
		if err := os.WriteFile(dstPath, []byte(transcript), 0o600); err != nil {
			return 0, err
		}
		return len(msgs), nil
	}
}

func (a *Archive) loadAllMessages(chatID model.ChatID) ([]model.Message, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	rows, err := a.db.Query(`
		SELECT id, chat_id, sender_id, sender_name, from_me, timestamp, content_json, quote_json, delivery, edited, starred, (raw_proto IS NOT NULL)
		FROM messages
		WHERE chat_id = ?
		ORDER BY timestamp ASC, id ASC
	`, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []model.Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := a.attachReactionsLocked(chatID, msgs); err != nil {
		return nil, err
	}
	return msgs, nil
}

// FormatTranscript renders messages in WhatsApp's readable sharing format:
// "[2026-12-18 09:30] Name: body".
func FormatTranscript(chat model.Chat, msgs []model.Message) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Gosapp — Exportación de chat: %s\n", chat.DisplayName())
	fmt.Fprintf(&b, "# Generado: %s\n\n", time.Now().Format("2006-01-02 15:04:05"))

	for _, m := range msgs {
		ts := time.Unix(m.Timestamp, 0).Local().Format("2006-01-02 15:04")
		sender := m.SenderName
		if m.FromMe {
			sender = "Tú"
		} else if sender == "" {
			sender = chat.DisplayName()
		}

		body := m.Content.Text
		if m.Content.Kind != model.ContentText {
			body = m.Content.PreviewText()
			if m.Content.Media != nil && m.Content.Media.LocalPath != "" {
				body += fmt.Sprintf(" (archivo: media/%s)", filepath.Base(m.Content.Media.LocalPath))
			}
		}
		if m.Edited {
			body += " [editado]"
		}
		fmt.Fprintf(&b, "[%s] %s: %s\n", ts, sender, body)

		if len(m.Reactions) > 0 {
			var rx []string
			for _, r := range m.Reactions {
				rx = append(rx, r.Emoji)
			}
			fmt.Fprintf(&b, "    Reacciones: %s\n", strings.Join(rx, " "))
		}
	}
	return b.String()
}

func writeExportZIP(dstPath string, transcript string, msgs []model.Message) error {
	f, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	defer zw.Close()

	tw, err := zw.Create("chat.txt")
	if err != nil {
		return err
	}
	if _, err := io.WriteString(tw, transcript); err != nil {
		return err
	}

	added := make(map[string]bool)
	for _, m := range msgs {
		if m.Content.Media == nil || m.Content.Media.LocalPath == "" {
			continue
		}
		src := m.Content.Media.LocalPath
		name := filepath.Base(src)
		if added[name] {
			continue
		}
		sf, err := os.Open(src)
		if err != nil {
			continue
		}
		entry, err := zw.Create(filepath.Join("media", name))
		if err == nil {
			_, _ = io.Copy(entry, sf)
			added[name] = true
		}
		_ = sf.Close()
	}
	return zw.Close()
}
