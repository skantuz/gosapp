package backend

import (
	"context"
	"database/sql"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/skantuz/gosapp/internal/archive"
	"github.com/skantuz/gosapp/internal/model"
	"github.com/skantuz/gosapp/internal/paths"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
	_ "modernc.org/sqlite"
)

// WhatsmeowBackend manages a single WhatsApp companion device session using whatsmeow.
type WhatsmeowBackend struct {
	accountID model.AccountID
	dirs      paths.AccountDirs
	waker     Waker

	cmds   chan Command
	events chan Event

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu               sync.Mutex
	arch             *archive.Archive
	client           *whatsmeow.Client
	sessionDB        *sql.DB
	status           model.LinkStatus
	filter           model.ChatFilter
	searchQuery      string
	sendReadReceipts bool
	showTyping       bool
}

// NewWhatsmeowBackend spawns an isolated worker goroutine for one WhatsApp account.
func NewWhatsmeowBackend(dirs paths.AccountDirs, sendReadReceipts, showTyping bool, waker Waker) *WhatsmeowBackend {
	ctx, cancel := context.WithCancel(context.Background())
	b := &WhatsmeowBackend{
		accountID:        dirs.AccountID,
		dirs:             dirs,
		waker:            waker,
		cmds:             make(chan Command, 128),
		events:           make(chan Event, 256),
		ctx:              ctx,
		cancel:           cancel,
		status:           model.LinkStatus{Phase: model.LinkStarting},
		filter:           model.FilterAll,
		sendReadReceipts: sendReadReceipts,
		showTyping:       showTyping,
	}
	b.wg.Add(1)
	go b.run()
	return b
}

func (b *WhatsmeowBackend) AccountID() model.AccountID { return b.accountID }
func (b *WhatsmeowBackend) Events() <-chan Event       { return b.events }

func (b *WhatsmeowBackend) Send(cmd Command) {
	select {
	case b.cmds <- cmd:
	case <-b.ctx.Done():
	}
}

func (b *WhatsmeowBackend) Shutdown() {
	b.cancel()
	b.wg.Wait()
}

func (b *WhatsmeowBackend) emit(ev Event) {
	select {
	case b.events <- ev:
		if b.waker != nil {
			b.waker()
		}
	case <-b.ctx.Done():
	}
}

func (b *WhatsmeowBackend) base() BaseEvent {
	return BaseEvent{AccountID: b.accountID}
}

func (b *WhatsmeowBackend) setStatus(st model.LinkStatus) {
	b.mu.Lock()
	b.status = st
	b.mu.Unlock()
	b.emit(EvLinkStatus{BaseEvent: b.base(), Status: st})
}

func (b *WhatsmeowBackend) run() {
	defer b.wg.Done()
	defer b.cleanup()

	for {
		select {
		case <-b.ctx.Done():
			return
		case cmd := <-b.cmds:
			b.handleCommand(cmd)
		}
	}
}

func (b *WhatsmeowBackend) cleanup() {
	b.mu.Lock()
	cli := b.client
	arch := b.arch
	sdb := b.sessionDB
	b.client = nil
	b.arch = nil
	b.sessionDB = nil
	b.mu.Unlock()

	if cli != nil {
		cli.Disconnect()
	}
	if arch != nil {
		_ = arch.Close()
	}
	if sdb != nil {
		_ = sdb.Close()
	}
}

func (b *WhatsmeowBackend) start() {
	if b.arch != nil {
		return
	}
	if err := b.dirs.Ensure(); err != nil {
		b.setStatus(model.LinkStatus{Phase: model.LinkFailed, Reason: err.Error()})
		return
	}

	arch, err := archive.Open(b.dirs.ArchiveDB())
	if err != nil {
		b.setStatus(model.LinkStatus{Phase: model.LinkFailed, Reason: err.Error()})
		return
	}
	b.arch = arch

	// Emit locally archived chats right away so the user can read offline history immediately.
	b.emitChats()

	// Configure WhatsApp companion identity ("Gosapp on <hostname>").
	host, _ := os.Hostname()
	if host == "" {
		host = "Desktop"
	}
	store.SetOSInfo("Gosapp ("+host+")", [3]uint32{0, 1, 0})

	// Open whatsmeow SQLite session store via pure-Go modernc.org/sqlite.
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", b.dirs.SessionDB())
	sdb, err := sql.Open("sqlite", dsn)
	if err != nil {
		b.setStatus(model.LinkStatus{Phase: model.LinkFailed, Reason: err.Error()})
		return
	}
	sdb.SetMaxOpenConns(1)
	b.sessionDB = sdb

	container := sqlstore.NewWithDB(sdb, "sqlite", waLog.Noop)
	if err := container.Upgrade(b.ctx); err != nil {
		b.setStatus(model.LinkStatus{Phase: model.LinkFailed, Reason: err.Error()})
		return
	}

	device, err := container.GetFirstDevice(b.ctx)
	if err != nil {
		b.setStatus(model.LinkStatus{Phase: model.LinkFailed, Reason: err.Error()})
		return
	}

	cli := whatsmeow.NewClient(device, waLog.Noop)
	cli.AddEventHandler(b.onWAEvent)
	b.client = cli

	if cli.Store.ID == nil {
		b.startPairing(cli)
		return
	}

	b.setStatus(model.LinkStatus{
		Phase:    model.LinkConnecting,
		SelfJID:  cli.Store.ID.ToNonAD().String(),
		SelfName: cli.Store.PushName,
	})
	if err := cli.Connect(); err != nil {
		b.setStatus(model.LinkStatus{Phase: model.LinkFailed, Reason: err.Error()})
	}
}

func (b *WhatsmeowBackend) startPairing(cli *whatsmeow.Client) {
	qrChan, err := cli.GetQRChannel(b.ctx)
	if err != nil {
		b.setStatus(model.LinkStatus{Phase: model.LinkFailed, Reason: err.Error()})
		return
	}
	if err := cli.Connect(); err != nil {
		b.setStatus(model.LinkStatus{Phase: model.LinkFailed, Reason: err.Error()})
		return
	}

	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		for {
			select {
			case <-b.ctx.Done():
				return
			case item, ok := <-qrChan:
				if !ok {
					return
				}
				switch item.Event {
				case "code":
					b.mu.Lock()
					prev := b.status
					b.mu.Unlock()
					b.setStatus(model.LinkStatus{
						Phase:        model.LinkUnlinked,
						QRCode:       item.Code,
						PairCode:     prev.PairCode,
						PairingPhone: prev.PairingPhone,
					})
				case "success":
					b.setStatus(model.LinkStatus{Phase: model.LinkConnecting})
				case "timeout":
					b.setStatus(model.LinkStatus{Phase: model.LinkDisconnected, Reason: "Código QR expirado — reconectando..."})
				default:
					if item.Error != nil {
						b.setStatus(model.LinkStatus{Phase: model.LinkFailed, Reason: item.Error.Error()})
					}
				}
			}
		}
	}()
}

func (b *WhatsmeowBackend) onWAEvent(rawEvt any) {
	switch evt := rawEvt.(type) {
	case *events.Connected:
		selfJID := ""
		selfName := ""
		if b.client != nil && b.client.Store != nil {
			if b.client.Store.ID != nil {
				selfJID = b.client.Store.ID.ToNonAD().String()
			}
			selfName = b.client.Store.PushName
		}
		b.setStatus(model.LinkStatus{
			Phase:    model.LinkConnected,
			SelfJID:  selfJID,
			SelfName: selfName,
		})
		_ = b.client.SendPresence(b.ctx, types.PresenceAvailable)
		go b.syncGroups()

	case *events.Disconnected:
		b.setStatus(model.LinkStatus{Phase: model.LinkDisconnected, Reason: "Conexión interrumpida, reconectando..."})

	case *events.LoggedOut:
		b.setStatus(model.LinkStatus{Phase: model.LinkLoggedOut, Reason: evt.Reason.String()})

	case *events.HistorySync:
		b.handleHistorySync(evt)

	case *events.Message:
		b.handleIncomingMessage(evt)

	case *events.Receipt:
		b.handleReceipt(evt)

	case *events.ChatPresence:
		chatID := b.canonicalJID(evt.Chat)
		act := model.ActivityNone
		if evt.State == types.ChatPresenceComposing {
			if evt.Media == types.ChatPresenceMediaAudio {
				act = model.ActivityRecordingAudio
			} else {
				act = model.ActivityTyping
			}
		}
		by := ""
		if !evt.Sender.IsEmpty() {
			by = b.displayNameFor(evt.Sender)
		}
		b.emit(EvActivityChanged{
			BaseEvent: b.base(),
			ChatID:    chatID,
			Activity:  act,
			By:        by,
		})

	case *events.PushName:
		if b.arch != nil && evt.NewPushName != "" {
			_ = b.arch.UpsertContact(model.Contact{
				JID:      b.canonicalJID(evt.JID),
				PushName: evt.NewPushName,
				Phone:    evt.JID.User,
			})
			b.emitChats()
		}
	}
}

func (b *WhatsmeowBackend) syncGroups() {
	if b.client == nil || b.arch == nil {
		return
	}
	groups, err := b.client.GetJoinedGroups(b.ctx)
	if err != nil {
		return
	}
	for _, g := range groups {
		_ = b.arch.UpsertChat(model.Chat{
			ID:          g.JID.ToNonAD().String(),
			Kind:        model.ChatKindGroup,
			Name:        g.Name,
			MemberCount: len(g.Participants),
			Description: g.Topic,
		})
	}
	b.emitChats()
}

func (b *WhatsmeowBackend) handleHistorySync(evt *events.HistorySync) {
	if b.arch == nil || evt.Data == nil {
		return
	}
	for _, pn := range evt.Data.GetPushnames() {
		if pn.GetID() != "" && pn.GetPushname() != "" {
			_ = b.arch.UpsertContact(model.Contact{
				JID:      pn.GetID(),
				PushName: pn.GetPushname(),
			})
		}
	}
	for _, m := range evt.Data.GetPhoneNumberToLidMappings() {
		if m.GetLidJID() != "" && m.GetPnJID() != "" {
			_ = b.arch.MapLID(m.GetLidJID(), m.GetPnJID())
		}
	}

	var batch []archive.BatchMessage
	for _, conv := range evt.Data.GetConversations() {
		chatID := b.arch.ResolveCanonical(conv.GetID())
		if chatID == "" || strings.HasSuffix(chatID, "@broadcast") && chatID == "status@broadcast" {
			continue
		}
		chat := model.Chat{
			ID:            chatID,
			Kind:          model.ChatKindFromID(chatID),
			Name:          conv.GetName(),
			UnreadCount:   int(conv.GetUnreadCount()),
			Archived:      conv.GetArchived(),
			Pinned:        conv.GetPinned() > 0,
			LastTimestamp: int64(conv.GetConversationTimestamp()),
		}
		if chat.Name == "" {
			chat.Name = conv.GetDisplayName()
		}
		_ = b.arch.UpsertChat(chat)

		for _, hmsg := range conv.GetMessages() {
			wm := hmsg.GetMessage()
			if wm == nil || wm.GetMessage() == nil {
				continue
			}
			cl := ClassifyMessage(wm.GetMessage())
			if cl.Ignore || cl.IsReaction || cl.IsEdit || cl.IsRevoke {
				continue
			}
			msgID := wm.GetKey().GetID()
			if msgID == "" {
				continue
			}
			fromMe := wm.GetKey().GetFromMe()
			senderID := wm.GetParticipant()
			if senderID == "" {
				senderID = wm.GetKey().GetRemoteJID()
			}
			senderID = b.arch.ResolveCanonical(senderID)
			senderName := wm.GetPushName()
			if fromMe {
				senderName = "Tú"
			} else if senderName == "" {
				senderName = b.arch.ContactName(senderID)
			}

			rawBytes, _ := proto.Marshal(wm.GetMessage())
			batch = append(batch, archive.BatchMessage{
				Message: model.Message{
					ID:         msgID,
					ChatID:     chatID,
					SenderID:   senderID,
					SenderName: senderName,
					FromMe:     fromMe,
					Timestamp:  int64(wm.GetMessageTimestamp()),
					Content:    cl.Content,
					Quote:      cl.Quote,
					Delivery:   model.DeliveryDelivered,
					HasRaw:     len(rawBytes) > 0,
				},
				RawProto: rawBytes,
			})
		}
	}

	if len(batch) > 0 {
		_ = b.arch.UpsertMessageBatch(batch)
	}
	b.emitChats()
}

func (b *WhatsmeowBackend) handleIncomingMessage(evt *events.Message) {
	if b.arch == nil || evt.Message == nil {
		return
	}
	chatID := b.canonicalJID(evt.Info.Chat)
	if chatID == "status@broadcast" {
		return
	}

	cl := ClassifyMessage(evt.Message)
	if cl.Ignore {
		return
	}

	if cl.IsRevoke && cl.RevokeTarget != "" {
		_ = b.arch.MarkMessageRevoked(chatID, cl.RevokeTarget)
		b.emit(EvMessageDeleted{
			BaseEvent:   b.base(),
			ChatID:      chatID,
			MessageID:   cl.RevokeTarget,
			ForEveryone: true,
		})
		b.emitChats()
		return
	}

	if cl.IsEdit && cl.EditTarget != "" {
		_ = b.arch.EditMessage(chatID, cl.EditTarget, cl.EditText)
		b.emit(EvMessageEdited{
			BaseEvent: b.base(),
			ChatID:    chatID,
			MessageID: cl.EditTarget,
			NewText:   cl.EditText,
		})
		b.emitChats()
		return
	}

	if cl.IsReaction && cl.ReactionTarget != "" {
		r := model.Reaction{
			SenderID:   b.canonicalJID(evt.Info.Sender),
			SenderName: evt.Info.PushName,
			Emoji:      cl.ReactionEmoji,
			Timestamp:  evt.Info.Timestamp.Unix(),
		}
		_ = b.arch.SetReaction(chatID, cl.ReactionTarget, r)
		b.emit(EvReactionUpdated{
			BaseEvent: b.base(),
			ChatID:    chatID,
			MessageID: cl.ReactionTarget,
			Reaction:  r,
		})
		return
	}

	senderID := b.canonicalJID(evt.Info.Sender)
	senderName := evt.Info.PushName
	if evt.Info.IsFromMe {
		senderName = "Tú"
	} else if senderName == "" {
		senderName = b.arch.ContactName(senderID)
	}
	if senderName != "" && !evt.Info.IsFromMe {
		_ = b.arch.UpsertContact(model.Contact{
			JID:      senderID,
			PushName: senderName,
			Phone:    evt.Info.Sender.User,
		})
	}

	rawBytes, _ := proto.Marshal(evt.Message)
	msg := model.Message{
		ID:         evt.Info.ID,
		ChatID:     chatID,
		SenderID:   senderID,
		SenderName: senderName,
		FromMe:     evt.Info.IsFromMe,
		Timestamp:  evt.Info.Timestamp.Unix(),
		Content:    cl.Content,
		Quote:      cl.Quote,
		Delivery:   model.DeliveryDelivered,
		HasRaw:     len(rawBytes) > 0,
	}
	if err := b.arch.UpsertMessage(msg, rawBytes); err != nil {
		return
	}
	if !msg.FromMe {
		_ = b.arch.IncrementUnread(chatID, 1)
	}

	b.emit(EvMessageUpserted{BaseEvent: b.base(), Msg: msg})
	b.emitChats()
}

func (b *WhatsmeowBackend) handleReceipt(evt *events.Receipt) {
	if b.arch == nil || len(evt.MessageIDs) == 0 {
		return
	}
	chatID := b.canonicalJID(evt.Chat)
	var delivery model.Delivery
	switch evt.Type {
	case types.ReceiptTypeRead, types.ReceiptTypeReadSelf, types.ReceiptTypePlayed:
		delivery = model.DeliveryRead
	case types.ReceiptTypeDelivered:
		delivery = model.DeliveryDelivered
	default:
		return
	}
	ids := make([]string, len(evt.MessageIDs))
	for i, id := range evt.MessageIDs {
		ids[i] = string(id)
	}
	_ = b.arch.UpdateDelivery(chatID, ids, delivery)
	b.emit(EvDeliveryUpdated{
		BaseEvent:  b.base(),
		ChatID:     chatID,
		MessageIDs: ids,
		Delivery:   delivery,
	})
}

func (b *WhatsmeowBackend) handleCommand(cmd Command) {
	switch c := cmd.(type) {
	case CmdStart:
		b.start()

	case CmdRequestPairPhone:
		b.handlePairPhone(c.Phone)

	case CmdRefreshChats:
		b.filter = c.Filter
		b.searchQuery = c.Query
		b.emitChats()

	case CmdLoadMessages:
		if b.arch == nil {
			return
		}
		limit := c.Limit
		if limit <= 0 {
			limit = 60
		}
		msgs, err := b.arch.LoadMessages(c.ChatID, c.BeforeTS, c.BeforeID, limit+1)
		if err != nil {
			b.toast("Error cargando mensajes: "+err.Error(), true)
			return
		}
		hasMore := false
		if len(msgs) > limit {
			hasMore = true
			msgs = msgs[len(msgs)-limit:]
		}
		b.emit(EvMessagesLoaded{
			BaseEvent: b.base(),
			ChatID:    c.ChatID,
			Prepend:   c.BeforeTS > 0,
			HasMore:   hasMore,
			Msgs:      msgs,
		})

	case CmdFetchOlderHistory:
		b.handleFetchOlderHistory(c.ChatID)

	case CmdSendText:
		b.handleSendText(c)

	case CmdSendAttachment:
		b.handleSendAttachment(c)

	case CmdEditMessage:
		b.handleEditMessage(c)

	case CmdReactMessage:
		b.handleReactMessage(c)

	case CmdDeleteMessage:
		b.handleDeleteMessage(c)

	case CmdDownloadMedia:
		go b.handleDownloadMedia(c)

	case CmdMarkRead:
		b.handleMarkRead(c.ChatID)

	case CmdSendTyping:
		if b.client != nil && b.showTyping && b.client.IsConnected() {
			if jid, err := types.ParseJID(c.ChatID); err == nil {
				st := types.ChatPresencePaused
				if c.Typing {
					st = types.ChatPresenceComposing
				}
				_ = b.client.SendChatPresence(b.ctx, jid, st, types.ChatPresenceMediaText)
			}
		}

	case CmdSearchMessages:
		if b.arch == nil {
			return
		}
		hits, err := b.arch.SearchMessages(b.accountID, c.Query, c.ChatID, 50)
		if err != nil {
			b.toast("Error en búsqueda: "+err.Error(), true)
			return
		}
		b.emit(EvSearchResults{BaseEvent: b.base(), Query: c.Query, Hits: hits})

	case CmdExportChat:
		if b.arch == nil {
			return
		}
		n, err := b.arch.ExportChat(c.ChatID, c.Format, c.DstPath)
		errStr := ""
		if err != nil {
			errStr = err.Error()
		}
		b.emit(EvExportDone{
			BaseEvent: b.base(),
			ChatID:    c.ChatID,
			DstPath:   c.DstPath,
			Count:     n,
			Err:       errStr,
		})

	case CmdTogglePin:
		if b.arch != nil {
			_ = b.arch.SetChatPinned(c.ChatID, c.Pinned)
			b.emitChats()
		}

	case CmdToggleArchive:
		if b.arch != nil {
			_ = b.arch.SetChatArchived(c.ChatID, c.Archived)
			b.emitChats()
		}

	case CmdToggleMute:
		if b.arch != nil {
			_ = b.arch.SetChatMuted(c.ChatID, c.Muted)
			b.emitChats()
		}

	case CmdToggleStar:
		if b.arch != nil {
			_, _ = b.arch.ToggleMessageStarred(c.ChatID, c.MessageID)
			if msgs, err := b.arch.LoadStarredMessages(100); err == nil {
				b.emit(EvStarredLoaded{BaseEvent: b.base(), Msgs: msgs})
			}
		}

	case CmdStartNewChat:
		b.handleStartNewChat(c.Phone, c.Name)

	case CmdUpdateSettings:
		b.sendReadReceipts = c.SendReadReceipts
		b.showTyping = c.ShowTyping

	case CmdLogout:
		b.handleLogout()
	}
}

func (b *WhatsmeowBackend) handlePairPhone(phone string) {
	if b.client == nil {
		b.toast("Cliente aún no inicializado", true)
		return
	}
	clean := digitsOnly(phone)
	if len(clean) < 7 {
		b.toast("Ingresa un número con código de país (ej: 573001234567)", true)
		return
	}
	code, err := b.client.PairPhone(b.ctx, clean, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
	if err != nil {
		b.toast("Error al generar código: "+err.Error(), true)
		return
	}
	b.mu.Lock()
	prev := b.status
	b.mu.Unlock()
	b.setStatus(model.LinkStatus{
		Phase:        model.LinkUnlinked,
		QRCode:       prev.QRCode,
		PairCode:     code,
		PairingPhone: clean,
	})
}

func (b *WhatsmeowBackend) handleSendText(c CmdSendText) {
	if b.client == nil || !b.client.IsConnected() {
		b.toast("Sin conexión con WhatsApp", true)
		return
	}
	jid, err := types.ParseJID(c.ChatID)
	if err != nil {
		b.toast("JID inválido: "+err.Error(), true)
		return
	}

	var waMsg *waE2E.Message
	if c.ReplyTo != nil && c.ReplyTo.MessageID != "" {
		waMsg = &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: proto.String(c.Text),
				ContextInfo: &waE2E.ContextInfo{
					StanzaID:      proto.String(c.ReplyTo.MessageID),
					Participant:   proto.String(c.ReplyTo.SenderID),
					QuotedMessage: &waE2E.Message{Conversation: proto.String(c.ReplyTo.Preview)},
				},
			},
		}
	} else {
		waMsg = &waE2E.Message{Conversation: proto.String(c.Text)}
	}

	resp, err := b.client.SendMessage(b.ctx, jid, waMsg)
	if err != nil {
		b.toast("Error enviando mensaje: "+err.Error(), true)
		return
	}

	rawBytes, _ := proto.Marshal(waMsg)
	msg := model.Message{
		ID:         resp.ID,
		ChatID:     c.ChatID,
		SenderID:   b.selfJID(),
		SenderName: "Tú",
		FromMe:     true,
		Timestamp:  resp.Timestamp.Unix(),
		Content:    model.Content{Kind: model.ContentText, Text: c.Text},
		Quote:      c.ReplyTo,
		Delivery:   model.DeliverySent,
		HasRaw:     true,
	}
	_ = b.arch.UpsertMessage(msg, rawBytes)
	b.emit(EvMessageUpserted{BaseEvent: b.base(), Msg: msg})
	b.emitChats()
}

func (b *WhatsmeowBackend) handleSendAttachment(c CmdSendAttachment) {
	if b.client == nil || !b.client.IsConnected() {
		b.toast("Sin conexión con WhatsApp", true)
		return
	}
	jid, err := types.ParseJID(c.ChatID)
	if err != nil {
		b.toast("JID inválido: "+err.Error(), true)
		return
	}
	data, err := os.ReadFile(c.FilePath)
	if err != nil {
		b.toast("No se pudo leer el archivo: "+err.Error(), true)
		return
	}

	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(c.FilePath)))
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	fileName := filepath.Base(c.FilePath)

	var (
		mediaType whatsmeow.MediaType
		waMsg     *waE2E.Message
		content   model.Content
	)

	switch {
	case strings.HasPrefix(mimeType, "image/"):
		mediaType = whatsmeow.MediaImage
	case strings.HasPrefix(mimeType, "video/"):
		mediaType = whatsmeow.MediaVideo
	case strings.HasPrefix(mimeType, "audio/"):
		mediaType = whatsmeow.MediaAudio
	default:
		mediaType = whatsmeow.MediaDocument
	}

	up, err := b.client.Upload(b.ctx, data, mediaType)
	if err != nil {
		b.toast("Error subiendo adjunto: "+err.Error(), true)
		return
	}

	var ctxInfo *waE2E.ContextInfo
	if c.ReplyTo != nil && c.ReplyTo.MessageID != "" {
		ctxInfo = &waE2E.ContextInfo{
			StanzaID:      proto.String(c.ReplyTo.MessageID),
			Participant:   proto.String(c.ReplyTo.SenderID),
			QuotedMessage: &waE2E.Message{Conversation: proto.String(c.ReplyTo.Preview)},
		}
	}

	switch mediaType {
	case whatsmeow.MediaImage:
		waMsg = &waE2E.Message{
			ImageMessage: &waE2E.ImageMessage{
				Caption:       proto.String(c.Caption),
				Mimetype:      proto.String(mimeType),
				URL:           proto.String(up.URL),
				DirectPath:    proto.String(up.DirectPath),
				MediaKey:      up.MediaKey,
				FileEncSHA256: up.FileEncSHA256,
				FileSHA256:    up.FileSHA256,
				FileLength:    proto.Uint64(up.FileLength),
				ContextInfo:   ctxInfo,
			},
		}
		content = model.Content{
			Kind:    model.ContentImage,
			Caption: c.Caption,
			Media:   &model.Media{MIME: mimeType, FileName: fileName, SizeBytes: up.FileLength, LocalPath: c.FilePath},
		}
	case whatsmeow.MediaVideo:
		waMsg = &waE2E.Message{
			VideoMessage: &waE2E.VideoMessage{
				Caption:       proto.String(c.Caption),
				Mimetype:      proto.String(mimeType),
				URL:           proto.String(up.URL),
				DirectPath:    proto.String(up.DirectPath),
				MediaKey:      up.MediaKey,
				FileEncSHA256: up.FileEncSHA256,
				FileSHA256:    up.FileSHA256,
				FileLength:    proto.Uint64(up.FileLength),
				ContextInfo:   ctxInfo,
			},
		}
		content = model.Content{
			Kind:    model.ContentVideo,
			Caption: c.Caption,
			Media:   &model.Media{MIME: mimeType, FileName: fileName, SizeBytes: up.FileLength, LocalPath: c.FilePath},
		}
	case whatsmeow.MediaAudio:
		waMsg = &waE2E.Message{
			AudioMessage: &waE2E.AudioMessage{
				Mimetype:      proto.String(mimeType),
				URL:           proto.String(up.URL),
				DirectPath:    proto.String(up.DirectPath),
				MediaKey:      up.MediaKey,
				FileEncSHA256: up.FileEncSHA256,
				FileSHA256:    up.FileSHA256,
				FileLength:    proto.Uint64(up.FileLength),
				ContextInfo:   ctxInfo,
			},
		}
		content = model.Content{
			Kind:  model.ContentAudio,
			Media: &model.Media{MIME: mimeType, FileName: fileName, SizeBytes: up.FileLength, LocalPath: c.FilePath},
		}
	default:
		waMsg = &waE2E.Message{
			DocumentMessage: &waE2E.DocumentMessage{
				Caption:       proto.String(c.Caption),
				Title:         proto.String(fileName),
				FileName:      proto.String(fileName),
				Mimetype:      proto.String(mimeType),
				URL:           proto.String(up.URL),
				DirectPath:    proto.String(up.DirectPath),
				MediaKey:      up.MediaKey,
				FileEncSHA256: up.FileEncSHA256,
				FileSHA256:    up.FileSHA256,
				FileLength:    proto.Uint64(up.FileLength),
				ContextInfo:   ctxInfo,
			},
		}
		content = model.Content{
			Kind:    model.ContentDocument,
			Caption: c.Caption,
			Media:   &model.Media{MIME: mimeType, FileName: fileName, SizeBytes: up.FileLength, LocalPath: c.FilePath},
		}
	}

	resp, err := b.client.SendMessage(b.ctx, jid, waMsg)
	if err != nil {
		b.toast("Error enviando adjunto: "+err.Error(), true)
		return
	}

	rawBytes, _ := proto.Marshal(waMsg)
	msg := model.Message{
		ID:         resp.ID,
		ChatID:     c.ChatID,
		SenderID:   b.selfJID(),
		SenderName: "Tú",
		FromMe:     true,
		Timestamp:  resp.Timestamp.Unix(),
		Content:    content,
		Quote:      c.ReplyTo,
		Delivery:   model.DeliverySent,
		HasRaw:     true,
	}
	_ = b.arch.UpsertMessage(msg, rawBytes)
	b.emit(EvMessageUpserted{BaseEvent: b.base(), Msg: msg})
	b.emitChats()
}

func (b *WhatsmeowBackend) handleEditMessage(c CmdEditMessage) {
	if b.client == nil || !b.client.IsConnected() {
		b.toast("Sin conexión con WhatsApp", true)
		return
	}
	jid, err := types.ParseJID(c.ChatID)
	if err != nil {
		return
	}
	editMsg := b.client.BuildEdit(jid, types.MessageID(c.MessageID), &waE2E.Message{
		Conversation: proto.String(c.NewText),
	})
	if _, err := b.client.SendMessage(b.ctx, jid, editMsg); err != nil {
		b.toast("No se pudo editar el mensaje: "+err.Error(), true)
		return
	}
	_ = b.arch.EditMessage(c.ChatID, c.MessageID, c.NewText)
	b.emit(EvMessageEdited{
		BaseEvent: b.base(),
		ChatID:    c.ChatID,
		MessageID: c.MessageID,
		NewText:   c.NewText,
	})
	b.emitChats()
}

func (b *WhatsmeowBackend) handleReactMessage(c CmdReactMessage) {
	if b.client == nil || !b.client.IsConnected() {
		b.toast("Sin conexión con WhatsApp", true)
		return
	}
	chatJID, err := types.ParseJID(c.ChatID)
	if err != nil {
		return
	}
	senderJID, _ := types.ParseJID(c.SenderID)
	rxMsg := b.client.BuildReaction(chatJID, senderJID, types.MessageID(c.MessageID), c.Emoji)
	if _, err := b.client.SendMessage(b.ctx, chatJID, rxMsg); err != nil {
		b.toast("No se pudo enviar reacción: "+err.Error(), true)
		return
	}
	r := model.Reaction{
		SenderID:   b.selfJID(),
		SenderName: "Tú",
		Emoji:      c.Emoji,
		Timestamp:  time.Now().Unix(),
	}
	_ = b.arch.SetReaction(c.ChatID, c.MessageID, r)
	b.emit(EvReactionUpdated{
		BaseEvent: b.base(),
		ChatID:    c.ChatID,
		MessageID: c.MessageID,
		Reaction:  r,
	})
}

func (b *WhatsmeowBackend) handleDeleteMessage(c CmdDeleteMessage) {
	if b.arch == nil {
		return
	}
	if c.ForEveryone {
		if b.client == nil || !b.client.IsConnected() {
			b.toast("Sin conexión con WhatsApp", true)
			return
		}
		chatJID, err := types.ParseJID(c.ChatID)
		if err != nil {
			return
		}
		var senderJID types.JID
		if c.SenderID != "" && c.SenderID != b.selfJID() {
			senderJID, _ = types.ParseJID(c.SenderID)
		}
		rev := b.client.BuildRevoke(chatJID, senderJID, types.MessageID(c.MessageID))
		if _, err := b.client.SendMessage(b.ctx, chatJID, rev); err != nil {
			b.toast("No se pudo eliminar para todos: "+err.Error(), true)
			return
		}
		_ = b.arch.MarkMessageRevoked(c.ChatID, c.MessageID)
	} else {
		_ = b.arch.DeleteMessageLocal(c.ChatID, c.MessageID, time.Now().Unix())
	}
	b.emit(EvMessageDeleted{
		BaseEvent:   b.base(),
		ChatID:      c.ChatID,
		MessageID:   c.MessageID,
		ForEveryone: c.ForEveryone,
	})
	b.emitChats()
}

func (b *WhatsmeowBackend) handleDownloadMedia(c CmdDownloadMedia) {
	if b.client == nil || b.arch == nil {
		return
	}
	raw, err := b.arch.GetRawProto(c.ChatID, c.MessageID)
	if err != nil || len(raw) == 0 {
		b.emit(EvMediaReady{BaseEvent: b.base(), ChatID: c.ChatID, MessageID: c.MessageID, Err: "Sin datos de descarga guardados"})
		return
	}
	var waMsg waE2E.Message
	if err := proto.Unmarshal(raw, &waMsg); err != nil {
		b.emit(EvMediaReady{BaseEvent: b.base(), ChatID: c.ChatID, MessageID: c.MessageID, Err: err.Error()})
		return
	}
	inner := UnwrapMessage(&waMsg)
	var (
		dl   whatsmeow.DownloadableMessage
		ext  string
		name string
	)
	switch {
	case inner.GetImageMessage() != nil:
		dl = inner.GetImageMessage()
		ext = extForMIME(inner.GetImageMessage().GetMimetype(), ".jpg")
	case inner.GetVideoMessage() != nil:
		dl = inner.GetVideoMessage()
		ext = extForMIME(inner.GetVideoMessage().GetMimetype(), ".mp4")
	case inner.GetAudioMessage() != nil:
		dl = inner.GetAudioMessage()
		ext = extForMIME(inner.GetAudioMessage().GetMimetype(), ".ogg")
	case inner.GetDocumentMessage() != nil:
		dl = inner.GetDocumentMessage()
		name = filepath.Base(inner.GetDocumentMessage().GetFileName())
		ext = extForMIME(inner.GetDocumentMessage().GetMimetype(), ".bin")
	case inner.GetStickerMessage() != nil:
		dl = inner.GetStickerMessage()
		ext = ".webp"
	default:
		b.emit(EvMediaReady{BaseEvent: b.base(), ChatID: c.ChatID, MessageID: c.MessageID, Err: "Tipo de adjunto no descargable"})
		return
	}

	data, err := b.client.Download(b.ctx, dl)
	if err != nil {
		_ = b.arch.SetMediaLocalPath(c.ChatID, c.MessageID, "", err.Error())
		b.emit(EvMediaReady{BaseEvent: b.base(), ChatID: c.ChatID, MessageID: c.MessageID, Err: err.Error()})
		return
	}

	if name == "" || name == "." || name == "/" {
		name = c.MessageID + ext
	} else {
		name = c.MessageID + "_" + name
	}
	dst := filepath.Join(b.dirs.MediaDir, name)
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		b.emit(EvMediaReady{BaseEvent: b.base(), ChatID: c.ChatID, MessageID: c.MessageID, Err: err.Error()})
		return
	}
	_ = b.arch.SetMediaLocalPath(c.ChatID, c.MessageID, dst, "")
	b.emit(EvMediaReady{BaseEvent: b.base(), ChatID: c.ChatID, MessageID: c.MessageID, LocalPath: dst})
}

func (b *WhatsmeowBackend) handleMarkRead(chatID model.ChatID) {
	if b.arch == nil {
		return
	}
	_ = b.arch.MarkChatRead(chatID)
	if b.client != nil && b.sendReadReceipts && b.client.IsConnected() {
		msgs, err := b.arch.LoadMessages(chatID, 0, "", 20)
		if err == nil {
			chatJID, err := types.ParseJID(chatID)
			if err == nil {
				bySender := make(map[string][]types.MessageID)
				for _, m := range msgs {
					if !m.FromMe {
						bySender[m.SenderID] = append(bySender[m.SenderID], types.MessageID(m.ID))
					}
				}
				for senderStr, ids := range bySender {
					senderJID, _ := types.ParseJID(senderStr)
					_ = b.client.MarkRead(b.ctx, ids, time.Now(), chatJID, senderJID)
				}
			}
		}
	}
	b.emitChats()
}

func (b *WhatsmeowBackend) handleFetchOlderHistory(chatID model.ChatID) {
	if b.client == nil || !b.client.IsConnected() || b.arch == nil {
		return
	}
	chatJID, err := types.ParseJID(chatID)
	if err != nil {
		return
	}
	msgs, _ := b.arch.LoadMessages(chatID, 0, "", 1)
	info := &types.MessageInfo{
		MessageSource: types.MessageSource{Chat: chatJID},
		Timestamp:     time.Now(),
	}
	if len(msgs) > 0 {
		info.ID = types.MessageID(msgs[0].ID)
		info.Timestamp = time.Unix(msgs[0].Timestamp, 0)
		info.IsFromMe = msgs[0].FromMe
	}
	req := b.client.BuildHistorySyncRequest(info, 50)
	if _, err := b.client.SendPeerMessage(b.ctx, req); err != nil {
		b.toast("No se pudo solicitar historial al teléfono: "+err.Error(), true)
		return
	}
	b.toast("Solicitando mensajes anteriores al teléfono...", false)
}

func (b *WhatsmeowBackend) handleStartNewChat(phone, name string) {
	clean := digitsOnly(phone)
	if len(clean) < 7 {
		b.toast("Número inválido: incluye código de país sin '+'", true)
		return
	}
	chatID := clean + "@s.whatsapp.net"
	chat := model.Chat{
		ID:            chatID,
		Kind:          model.ChatKindDirect,
		Name:          strings.TrimSpace(name),
		Phone:         "+" + clean,
		LastTimestamp: time.Now().Unix(),
	}
	if b.arch != nil {
		_ = b.arch.UpsertChat(chat)
		b.emitChats()
	}
	b.emit(EvChatOpened{BaseEvent: b.base(), Chat: chat})
}

func (b *WhatsmeowBackend) handleLogout() {
	if b.client != nil {
		_ = b.client.Logout(b.ctx)
		b.client.Disconnect()
	}
	b.setStatus(model.LinkStatus{Phase: model.LinkLoggedOut, Reason: "Sesión cerrada"})
}

func (b *WhatsmeowBackend) emitChats() {
	if b.arch == nil {
		return
	}
	chats, err := b.arch.ListChats(b.filter, b.searchQuery)
	if err != nil {
		return
	}
	b.emit(EvChatsLoaded{
		BaseEvent:   b.base(),
		Chats:       chats,
		UnreadChats: b.arch.UnreadChatCount(),
	})
}

func (b *WhatsmeowBackend) canonicalJID(j types.JID) model.ChatID {
	s := j.ToNonAD().String()
	if b.arch != nil {
		return b.arch.ResolveCanonical(s)
	}
	return s
}

func (b *WhatsmeowBackend) displayNameFor(j types.JID) string {
	if b.arch != nil {
		if n := b.arch.ContactName(b.canonicalJID(j)); n != "" {
			return n
		}
	}
	return j.User
}

func (b *WhatsmeowBackend) selfJID() string {
	if b.client != nil && b.client.Store != nil && b.client.Store.ID != nil {
		return b.client.Store.ID.ToNonAD().String()
	}
	return "me"
}

func (b *WhatsmeowBackend) toast(text string, isErr bool) {
	b.emit(EvToast{BaseEvent: b.base(), Text: text, IsError: isErr})
}

func digitsOnly(s string) string {
	var out strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func extForMIME(m, fallback string) string {
	if m == "" {
		return fallback
	}
	if idx := strings.Index(m, ";"); idx >= 0 {
		m = strings.TrimSpace(m[:idx])
	}
	if exts, err := mime.ExtensionsByType(m); err == nil && len(exts) > 0 {
		return exts[0]
	}
	return fallback
}
