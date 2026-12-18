package archive

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skantuz/gosapp/internal/model"
)

func TestArchiveCRUDReactionsEditsAndBarriers(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "archive.db")
	arch, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer arch.Close()

	chatID := "573001112233@s.whatsapp.net"
	if err := arch.UpsertChat(model.Chat{
		ID:   chatID,
		Kind: model.ChatKindDirect,
		Name: "Ana Pérez",
	}); err != nil {
		t.Fatal(err)
	}

	// Batch insert messages
	err = arch.UpsertMessageBatch([]BatchMessage{
		{
			Message: model.Message{
				ID:         "m1",
				ChatID:     chatID,
				SenderID:   chatID,
				SenderName: "Ana Pérez",
				Timestamp:  1000,
				Content:    model.Content{Kind: model.ContentText, Text: "Hola Sergio"},
			},
			RawProto: []byte{1, 2, 3},
		},
		{
			Message: model.Message{
				ID:         "m2",
				ChatID:     chatID,
				SenderID:   "me",
				SenderName: "Tú",
				FromMe:     true,
				Timestamp:  1010,
				Content:    model.Content{Kind: model.ContentText, Text: "Todo bien por acá"},
				Delivery:   model.DeliverySent,
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	// Raw protobuf preserved
	raw, err := arch.GetRawProto(chatID, "m1")
	if err != nil || len(raw) != 3 {
		t.Fatalf("expected raw proto len 3, got %v (err=%v)", raw, err)
	}

	// Reactions
	if err := arch.SetReaction(chatID, "m1", model.Reaction{
		SenderID: "me", Emoji: "🔥", Timestamp: 1015,
	}); err != nil {
		t.Fatal(err)
	}

	// Edit message
	if err := arch.EditMessage(chatID, "m2", "Todo excelente por acá"); err != nil {
		t.Fatal(err)
	}

	// Delivery receipt upgrade
	if err := arch.UpdateDelivery(chatID, []string{"m2"}, model.DeliveryRead); err != nil {
		t.Fatal(err)
	}

	msgs, err := arch.LoadMessages(chatID, 0, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 {
		t.Fatalf("got %d msgs, want 2", len(msgs))
	}
	if len(msgs[0].Reactions) != 1 || msgs[0].Reactions[0].Emoji != "🔥" {
		t.Fatalf("expected reaction on m1, got %+v", msgs[0].Reactions)
	}
	if !msgs[1].Edited || msgs[1].Content.Text != "Todo excelente por acá" || msgs[1].Delivery != model.DeliveryRead {
		t.Fatalf("unexpected edited m2: %+v", msgs[1])
	}

	// Search
	hits, err := arch.SearchMessages("1", "excelente", "", 10)
	if err != nil || len(hits) != 1 || hits[0].Message.ID != "m2" {
		t.Fatalf("unexpected search hits: %+v (err=%v)", hits, err)
	}

	// Local delete + deletion barrier prevents history replay resurrection
	if err := arch.DeleteMessageLocal(chatID, "m1", 2000); err != nil {
		t.Fatal(err)
	}
	if err := arch.UpsertMessage(model.Message{
		ID:        "m1",
		ChatID:    chatID,
		Timestamp: 1000,
		Content:   model.Content{Kind: model.ContentText, Text: "Resurrected?"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	msgs, _ = arch.LoadMessages(chatID, 0, "", 50)
	if len(msgs) != 1 || msgs[0].ID != "m2" {
		t.Fatalf("deletion barrier failed, msgs=%+v", msgs)
	}
}

func TestArchiveExportTextAndZIP(t *testing.T) {
	dir := t.TempDir()
	arch, err := Open(filepath.Join(dir, "archive.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer arch.Close()

	attPath := filepath.Join(dir, "foto.png")
	if err := os.WriteFile(attPath, []byte("PNGDATA"), 0o600); err != nil {
		t.Fatal(err)
	}

	chatID := "12036301@g.us"
	_ = arch.UpsertChat(model.Chat{ID: chatID, Kind: model.ChatKindGroup, Name: "Equipo Go"})
	_ = arch.UpsertMessage(model.Message{
		ID:         "m1",
		ChatID:     chatID,
		SenderName: "Carlos",
		Timestamp:  1700000000,
		Content: model.Content{
			Kind:    model.ContentImage,
			Caption: "Arquitectura lista",
			Media:   &model.Media{LocalPath: attPath, MIME: "image/png"},
		},
	}, nil)

	txtOut := filepath.Join(dir, "export.txt")
	n, err := arch.ExportChat(chatID, model.ExportText, txtOut)
	if err != nil || n != 1 {
		t.Fatalf("export txt failed: n=%d err=%v", n, err)
	}
	rawTxt, err := os.ReadFile(txtOut)
	if err != nil || !strings.Contains(string(rawTxt), "Arquitectura lista") {
		t.Fatalf("unexpected transcript: %s", string(rawTxt))
	}

	zipOut := filepath.Join(dir, "export.zip")
	if _, err := arch.ExportChat(chatID, model.ExportZIP, zipOut); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(zipOut)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	foundTxt, foundMedia := false, false
	for _, f := range zr.File {
		if f.Name == "chat.txt" {
			foundTxt = true
		}
		if f.Name == "media/foto.png" {
			foundMedia = true
		}
	}
	if !foundTxt || !foundMedia {
		t.Fatalf("expected chat.txt and media/foto.png in zip (foundTxt=%v, foundMedia=%v)", foundTxt, foundMedia)
	}
}
