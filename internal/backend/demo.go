package backend

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/skantuz/gosapp/internal/archive"
	"github.com/skantuz/gosapp/internal/model"
)

// DemoBackend simulates a live WhatsApp account backed by a real SQLite archive
// so users can explore the full Gosapp UI without linking a phone (`--demo`).
type DemoBackend struct {
	accountID model.AccountID
	waker     Waker
	tempDir   string

	cmds   chan Command
	events chan Event
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	arch        *archive.Archive
	filter      model.ChatFilter
	searchQuery string
	msgSeq      int
	simulateQR  bool
}

// NewDemoBackend creates a rich interactive demo backend for the given account ID.
// If simulateQR is true, the account starts in the QR login screen (useful for account #2).
func NewDemoBackend(accountID model.AccountID, simulateQR bool, waker Waker) *DemoBackend {
	ctx, cancel := context.WithCancel(context.Background())
	d := &DemoBackend{
		accountID:  accountID,
		waker:      waker,
		cmds:       make(chan Command, 64),
		events:     make(chan Event, 128),
		ctx:        ctx,
		cancel:     cancel,
		filter:     model.FilterAll,
		simulateQR: simulateQR,
	}
	d.wg.Add(1)
	go d.run()
	return d
}

func (d *DemoBackend) AccountID() model.AccountID { return d.accountID }
func (d *DemoBackend) Events() <-chan Event       { return d.events }

func (d *DemoBackend) Send(cmd Command) {
	select {
	case d.cmds <- cmd:
	case <-d.ctx.Done():
	}
}

func (d *DemoBackend) Shutdown() {
	d.cancel()
	d.wg.Wait()
}

func (d *DemoBackend) emit(ev Event) {
	select {
	case d.events <- ev:
		if d.waker != nil {
			d.waker()
		}
	case <-d.ctx.Done():
	}
}

func (d *DemoBackend) base() BaseEvent { return BaseEvent{AccountID: d.accountID} }

func (d *DemoBackend) run() {
	defer d.wg.Done()
	defer func() {
		if d.arch != nil {
			_ = d.arch.Close()
		}
		if d.tempDir != "" {
			_ = os.RemoveAll(d.tempDir)
		}
	}()

	for {
		select {
		case <-d.ctx.Done():
			return
		case cmd := <-d.cmds:
			d.handleCommand(cmd)
		}
	}
}

func (d *DemoBackend) start() {
	if d.arch != nil {
		return
	}
	dir, err := os.MkdirTemp("", "gosapp-demo-*")
	if err != nil {
		return
	}
	d.tempDir = dir

	arch, err := archive.Open(filepath.Join(dir, "archive.db"))
	if err != nil {
		return
	}
	d.arch = arch

	if d.simulateQR {
		d.emit(EvLinkStatus{
			BaseEvent: d.base(),
			Status: model.LinkStatus{
				Phase:  model.LinkUnlinked,
				QRCode: "2@gosapp-demo-qr-payload-not-a-real-session-key,demoKey1234567890,companion",
			},
		})
		return
	}

	d.seedFixtures(dir)

	d.emit(EvLinkStatus{
		BaseEvent: d.base(),
		Status: model.LinkStatus{
			Phase:    model.LinkConnected,
			SelfJID:  "573000000000@s.whatsapp.net",
			SelfName: "Sergio (Demo)",
		},
	})
	d.emitChats()
}

func (d *DemoBackend) seedFixtures(dir string) {
	now := time.Now().Unix()

	// Create a real PNG sample attachment so inline image rendering works in --demo mode.
	sampleImgPath := filepath.Join(dir, "benchmark_preview.png")
	_ = writeDemoImage(sampleImgPath)

	chats := []model.Chat{
		{
			ID: "120363010001@g.us", Kind: model.ChatKindGroup,
			Name: "Equipo Gosapp", Pinned: true, MemberCount: 5, UnreadCount: 2,
			Description: "Desarrollo del cliente nativo de WhatsApp en Go + Gio + whatsmeow",
		},
		{
			ID: "573001112233@s.whatsapp.net", Kind: model.ChatKindDirect,
			Name: "Camila Restrepo", Phone: "+57 300 111 2233", UnreadCount: 1,
		},
		{
			ID: "573104445566@s.whatsapp.net", Kind: model.ChatKindDirect,
			Name: "Mateo Silva", Phone: "+57 310 444 5566",
		},
		{
			ID: "120363099888@g.us", Kind: model.ChatKindGroup,
			Name: "Familia", MemberCount: 9, Muted: true,
		},
		{
			ID: "573159998877@s.whatsapp.net", Kind: model.ChatKindDirect,
			Name: "Soporte Infraestructura", Phone: "+57 315 999 8877", Archived: true,
		},
	}
	for _, c := range chats {
		_ = d.arch.UpsertChat(c)
	}

	batch := []archive.BatchMessage{
		// Group: Equipo Gosapp
		{Message: model.Message{
			ID: "g1", ChatID: "120363010001@g.us", SenderID: "573001112233@s.whatsapp.net", SenderName: "Camila",
			Timestamp: now - 3600,
			Content:   model.Content{Kind: model.ContentText, Text: "¡Oigan! Ya probaron *Gosapp* con Gio? Abre en menos de medio segundo y usa poquísima RAM 🚀"},
		}},
		{Message: model.Message{
			ID: "g2", ChatID: "120363010001@g.us", SenderID: "573104445566@s.whatsapp.net", SenderName: "Mateo",
			Timestamp: now - 3300,
			Content:   model.Content{Kind: model.ContentText, Text: "Sí, sin Electron ni WebView. Solo `gioui.org` + `whatsmeow` + `modernc.org/sqlite` en un binario limpio."},
			Quote:     &model.Quote{MessageID: "g1", SenderName: "Camila", Preview: "¡Oigan! Ya probaron *Gosapp* con Gio?"},
		}},
		{Message: model.Message{
			ID: "g3", ChatID: "120363010001@g.us", SenderID: "me", SenderName: "Tú", FromMe: true,
			Timestamp: now - 2800, Delivery: model.DeliveryRead,
			Content: model.Content{
				Kind:    model.ContentImage,
				Caption: "Así quedó la paleta oscura y el consumo de memoria",
				Media:   &model.Media{MIME: "image/png", FileName: "benchmark_preview.png", SizeBytes: 48210, LocalPath: sampleImgPath, Width: 320, Height: 180},
			},
		}},
		{Message: model.Message{
			ID: "g4", ChatID: "120363010001@g.us", SenderID: "573001112233@s.whatsapp.net", SenderName: "Camila",
			Timestamp: now - 900,
			Content:   model.Content{Kind: model.ContentText, Text: "Quedó _brutal_ 😍 Podemos exportar el historial en TXT o ZIP desde el encabezado del chat."},
		}},
		{Message: model.Message{
			ID: "g5", ChatID: "120363010001@g.us", SenderID: "573104445566@s.whatsapp.net", SenderName: "Mateo",
			Timestamp: now - 300,
			Content:   model.Content{Kind: model.ContentText, Text: "Revisa https://github.com/skantuz/gosapp para ver el código y las novedades."},
		}},

		// Direct: Camila
		{Message: model.Message{
			ID: "c1", ChatID: "573001112233@s.whatsapp.net", SenderID: "573001112233@s.whatsapp.net", SenderName: "Camila Restrepo",
			Timestamp: now - 7200,
			Content:   model.Content{Kind: model.ContentText, Text: "Hola Sergio, ¿alcanzas a revisar el PR hoy?"},
		}},
		{Message: model.Message{
			ID: "c2", ChatID: "573001112233@s.whatsapp.net", SenderID: "me", SenderName: "Tú", FromMe: true,
			Timestamp: now - 7000, Delivery: model.DeliveryRead, Edited: true,
			Content: model.Content{Kind: model.ContentText, Text: "Claro, en *15 minutos* lo reviso y te dejo comentarios."},
		}},
		{Message: model.Message{
			ID: "c3", ChatID: "573001112233@s.whatsapp.net", SenderID: "573001112233@s.whatsapp.net", SenderName: "Camila Restrepo",
			Timestamp: now - 600,
			Content: model.Content{
				Kind:    model.ContentDocument,
				Caption: "Te comparto la especificación actualizada",
				Media:   &model.Media{MIME: "application/pdf", FileName: "arquitectura-gosapp.pdf", SizeBytes: 245760},
			},
		}},

		// Direct: Mateo
		{Message: model.Message{
			ID: "mt1", ChatID: "573104445566@s.whatsapp.net", SenderID: "573104445566@s.whatsapp.net", SenderName: "Mateo Silva",
			Timestamp: now - 14400,
			Content: model.Content{
				Kind:  model.ContentAudio,
				Media: &model.Media{MIME: "audio/ogg", DurationS: 27, IsVoice: true, SizeBytes: 34200},
			},
		}},
		{Message: model.Message{
			ID: "mt2", ChatID: "573104445566@s.whatsapp.net", SenderID: "me", SenderName: "Tú", FromMe: true,
			Timestamp: now - 14000, Delivery: model.DeliveryDelivered,
			Content: model.Content{Kind: model.ContentText, Text: "Recibido, ya quedó ~pendiente~ *listo* en `main`."},
		}},

		// Group: Familia
		{Message: model.Message{
			ID: "f1", ChatID: "120363099888@g.us", SenderID: "573201110000@s.whatsapp.net", SenderName: "Mamá",
			Timestamp: now - 86400,
			Content:   model.Content{Kind: model.ContentText, Text: "¿Almuerzo el domingo a la 1pm? 🍲"},
		}},

		// Archived chat
		{Message: model.Message{
			ID: "a1", ChatID: "573159998877@s.whatsapp.net", SenderID: "573159998877@s.whatsapp.net", SenderName: "Soporte Infraestructura",
			Timestamp: now - 172800,
			Content:   model.Content{Kind: model.ContentText, Text: "Ticket #402 resuelto y archivado."},
		}},
	}
	_ = d.arch.UpsertMessageBatch(batch)

	// Add reactions and a starred message
	_ = d.arch.SetReaction("120363010001@g.us", "g3", model.Reaction{SenderID: "camila", SenderName: "Camila", Emoji: "🔥", Timestamp: now - 2700})
	_ = d.arch.SetReaction("120363010001@g.us", "g3", model.Reaction{SenderID: "mateo", SenderName: "Mateo", Emoji: "🚀", Timestamp: now - 2650})
	_ = d.arch.SetReaction("120363010001@g.us", "g1", model.Reaction{SenderID: "me", SenderName: "Tú", Emoji: "👍", Timestamp: now - 3500})
	_, _ = d.arch.ToggleMessageStarred("120363010001@g.us", "g2")

	// Preserve unread badges after batch insert
	_ = d.arch.IncrementUnread("120363010001@g.us", 2)
	_ = d.arch.IncrementUnread("573001112233@s.whatsapp.net", 1)
}

func (d *DemoBackend) handleCommand(cmd Command) {
	switch c := cmd.(type) {
	case CmdStart:
		d.start()

	case CmdRequestPairPhone:
		d.emit(EvLinkStatus{
			BaseEvent: d.base(),
			Status: model.LinkStatus{
				Phase:        model.LinkUnlinked,
				QRCode:       "2@gosapp-demo-qr-payload",
				PairCode:     "GOSA-PP26",
				PairingPhone: digitsOnly(c.Phone),
			},
		})
		d.emit(EvToast{BaseEvent: d.base(), Text: "Código demo generado: GOSA-PP26"})

	case CmdRefreshChats:
		d.filter = c.Filter
		d.searchQuery = c.Query
		d.emitChats()

	case CmdLoadMessages:
		if d.arch == nil {
			return
		}
		msgs, _ := d.arch.LoadMessages(c.ChatID, c.BeforeTS, c.BeforeID, 60)
		d.emit(EvMessagesLoaded{
			BaseEvent: bOr(d.base()),
			ChatID:    c.ChatID,
			Prepend:   c.BeforeTS > 0,
			Msgs:      msgs,
		})

	case CmdSendText:
		if d.arch == nil {
			return
		}
		d.msgSeq++
		id := fmt.Sprintf("demo-out-%d", d.msgSeq)
		msg := model.Message{
			ID:         id,
			ChatID:     c.ChatID,
			SenderID:   "me",
			SenderName: "Tú",
			FromMe:     true,
			Timestamp:  time.Now().Unix(),
			Content:    model.Content{Kind: model.ContentText, Text: c.Text},
			Quote:      c.ReplyTo,
			Delivery:   model.DeliverySent,
		}
		_ = d.arch.UpsertMessage(msg, nil)
		d.emit(EvMessageUpserted{BaseEvent: d.base(), Msg: msg})
		d.emitChats()

		// Simulate realistic delivery + typing + reply in demo mode.
		go d.simulateReply(c.ChatID, id, c.Text)

	case CmdSendAttachment:
		if d.arch == nil {
			return
		}
		d.msgSeq++
		info, err := os.Stat(c.FilePath)
		var size uint64
		if err == nil {
			size = uint64(info.Size())
		}
		ext := strings.ToLower(filepath.Ext(c.FilePath))
		kind := model.ContentDocument
		if ext == ".png" || ext == ".jpg" || ext == ".jpeg" || ext == ".webp" {
			kind = model.ContentImage
		}
		msg := model.Message{
			ID:         fmt.Sprintf("demo-att-%d", d.msgSeq),
			ChatID:     c.ChatID,
			SenderID:   "me",
			SenderName: "Tú",
			FromMe:     true,
			Timestamp:  time.Now().Unix(),
			Content: model.Content{
				Kind:    kind,
				Caption: c.Caption,
				Media: &model.Media{
					FileName:  filepath.Base(c.FilePath),
					SizeBytes: size,
					LocalPath: c.FilePath,
				},
			},
			Quote:    c.ReplyTo,
			Delivery: model.DeliveryRead,
		}
		_ = d.arch.UpsertMessage(msg, nil)
		d.emit(EvMessageUpserted{BaseEvent: d.base(), Msg: msg})
		d.emitChats()

	case CmdEditMessage:
		if d.arch == nil {
			return
		}
		_ = d.arch.EditMessage(c.ChatID, c.MessageID, c.NewText)
		d.emit(EvMessageEdited{BaseEvent: d.base(), ChatID: c.ChatID, MessageID: c.MessageID, NewText: c.NewText})
		d.emitChats()

	case CmdReactMessage:
		if d.arch == nil {
			return
		}
		r := model.Reaction{SenderID: "me", SenderName: "Tú", Emoji: c.Emoji, Timestamp: time.Now().Unix()}
		_ = d.arch.SetReaction(c.ChatID, c.MessageID, r)
		d.emit(EvReactionUpdated{BaseEvent: d.base(), ChatID: c.ChatID, MessageID: c.MessageID, Reaction: r})

	case CmdDeleteMessage:
		if d.arch == nil {
			return
		}
		if c.ForEveryone {
			_ = d.arch.MarkMessageRevoked(c.ChatID, c.MessageID)
		} else {
			_ = d.arch.DeleteMessageLocal(c.ChatID, c.MessageID, time.Now().Unix())
		}
		d.emit(EvMessageDeleted{BaseEvent: d.base(), ChatID: c.ChatID, MessageID: c.MessageID, ForEveryone: c.ForEveryone})
		d.emitChats()

	case CmdDownloadMedia:
		// Create a local placeholder file in tempDir so download flow works in demo mode.
		dst := filepath.Join(d.tempDir, c.MessageID+".txt")
		_ = os.WriteFile(dst, []byte("Archivo de demostración descargado por Gosapp\n"), 0o600)
		if d.arch != nil {
			_ = d.arch.SetMediaLocalPath(c.ChatID, c.MessageID, dst, "")
		}
		d.emit(EvMediaReady{BaseEvent: d.base(), ChatID: c.ChatID, MessageID: c.MessageID, LocalPath: dst})

	case CmdMarkRead:
		if d.arch != nil {
			_ = d.arch.MarkChatRead(c.ChatID)
			b := d.base()
			_ = b
			d.emitChats()
		}

	case CmdSearchMessages:
		if d.arch == nil {
			return
		}
		hits, _ := d.arch.SearchMessages(d.accountID, c.Query, c.ChatID, 50)
		d.emit(EvSearchResults{BaseEvent: d.base(), Query: c.Query, Hits: hits})

	case CmdExportChat:
		if d.arch == nil {
			return
		}
		n, err := d.arch.ExportChat(c.ChatID, c.Format, c.DstPath)
		errStr := ""
		if err != nil {
			errStr = err.Error()
		}
		d.emit(EvExportDone{BaseEvent: d.base(), ChatID: c.ChatID, DstPath: c.DstPath, Count: n, Err: errStr})

	case CmdTogglePin:
		if d.arch != nil {
			_ = d.arch.SetChatPinned(c.ChatID, c.Pinned)
			d.emitChats()
		}
	case CmdToggleArchive:
		if d.arch != nil {
			_ = d.arch.SetChatArchived(c.ChatID, c.Archived)
			d.emitChats()
		}
	case CmdToggleMute:
		if d.arch != nil {
			_ = d.arch.SetChatMuted(c.ChatID, c.Muted)
			d.emitChats()
		}
	case CmdToggleStar:
		if d.arch != nil {
			_, _ = d.arch.ToggleMessageStarred(c.ChatID, c.MessageID)
			if msgs, err := d.arch.LoadStarredMessages(100); err == nil {
				d.emit(EvStarredLoaded{BaseEvent: d.base(), Msgs: msgs})
			}
		}
	case CmdStartNewChat:
		clean := digitsOnly(c.Phone)
		if len(clean) < 7 {
			d.emit(EvToast{BaseEvent: d.base(), Text: "Número inválido", IsError: true})
			return
		}
		chat := model.Chat{
			ID:            clean + "@s.whatsapp.net",
			Kind:          model.ChatKindDirect,
			Name:          strings.TrimSpace(c.Name),
			Phone:         "+" + clean,
			LastTimestamp: time.Now().Unix(),
		}
		_ = d.arch.UpsertChat(chat)
		d.emitChats()
		d.emit(EvChatOpened{BaseEvent: d.base(), Chat: chat})

	case CmdLogout:
		d.emit(EvLinkStatus{
			BaseEvent: d.base(),
			Status: model.LinkStatus{
				Phase:  model.LinkUnlinked,
				QRCode: "2@gosapp-demo-relink-qr",
			},
		})
	}
}

func (d *DemoBackend) simulateReply(chatID model.ChatID, msgID, text string) {
	select {
	case <-time.After(400 * time.Millisecond):
	case <-d.ctx.Done():
		return
	}
	_ = d.arch.UpdateDelivery(chatID, []string{msgID}, model.DeliveryRead)
	d.emit(EvDeliveryUpdated{BaseEvent: d.base(), ChatID: chatID, MessageIDs: []string{msgID}, Delivery: model.DeliveryRead})

	d.emit(EvActivityChanged{BaseEvent: d.base(), ChatID: chatID, Activity: model.ActivityTyping, By: "Camila"})
	select {
	case <-time.After(900 * time.Millisecond):
	case <-d.ctx.Done():
		return
	}
	d.emit(EvActivityChanged{BaseEvent: d.base(), ChatID: chatID, Activity: model.ActivityNone})

	chat, _, _ := d.arch.GetChat(chatID)
	sender := chat.DisplayName()
	if chat.Kind == model.ChatKindGroup {
		sender = "Camila"
	}
	reply := model.Message{
		ID:         fmt.Sprintf("demo-in-%d", time.Now().UnixNano()),
		ChatID:     chatID,
		SenderID:   chatID,
		SenderName: sender,
		Timestamp:  time.Now().Unix(),
		Content: model.Content{
			Kind: model.ContentText,
			Text: fmt.Sprintf("¡Recibido en modo demo! Dijiste: _%s_", strings.TrimSpace(text)),
		},
		Quote: &model.Quote{MessageID: msgID, SenderName: "Tú", Preview: text},
	}
	_ = d.arch.UpsertMessage(reply, nil)
	d.emit(EvMessageUpserted{BaseEvent: d.base(), Msg: reply})
	d.emitChats()
}

func (d *DemoBackend) emitChats() {
	if d.arch == nil {
		return
	}
	chats, _ := d.arch.ListChats(d.filter, d.searchQuery)
	d.emit(EvChatsLoaded{
		BaseEvent:   d.base(),
		Chats:       chats,
		UnreadChats: d.arch.UnreadChatCount(),
	})
}

func bOr(b BaseEvent) BaseEvent { return b }

func writeDemoImage(dst string) error {
	const w, h = 320, 180
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	// Clean dark card gradient with Gosapp emerald accent bars
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			bg := color.RGBA{R: 18, G: 27, B: 34, A: 255}
			if y > 24 && y < 40 && x > 24 && x < 200 {
				bg = color.RGBA{R: 0, G: 168, B: 132, A: 255}
			}
			// Bar 1 (Gosapp ~45 MB)
			if y >= 70 && y <= 98 && x >= 24 && x <= 110 {
				bg = color.RGBA{R: 0, G: 168, B: 132, A: 255}
			}
			// Bar 2 (Web Electron ~1.1 GB)
			if y >= 116 && y <= 144 && x >= 24 && x <= 296 {
				bg = color.RGBA{R: 83, G: 109, B: 122, A: 255}
			}
			img.Set(x, y, bg)
		}
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
