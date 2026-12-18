// Package ui implements Gosapp's native immediate-mode desktop interface
// using Gio (gioui.org).
package ui

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/skantuz/gosapp/internal/backend"
	"github.com/skantuz/gosapp/internal/model"
	"github.com/skantuz/gosapp/internal/paths"
	"github.com/skantuz/gosapp/internal/settings"
	"github.com/skantuz/gosapp/internal/theme"
)

type navTab int

const (
	navChats navTab = iota
	navArchived
	navStarred
)

type dialogKind int

const (
	dialogNone dialogKind = iota
	dialogAccounts
	dialogSettings
	dialogNewChat
	dialogExport
	dialogChatInfo
)

type toastMsg struct {
	text    string
	isError bool
	until   time.Time
}

type accountState struct {
	summary model.AccountSummary
	backend backend.Backend
	status  model.LinkStatus

	chats        []model.Chat
	unreadChats  int
	selectedChat model.ChatID
	messages     map[model.ChatID][]model.Message
	hasMore      map[model.ChatID]bool
	searchHits   []model.SearchHit
	starred      []model.Message

	// Cached QR bitmap so we only re-encode when WhatsApp rotates the QR payload.
	cachedQRPayload string
	cachedQRImage   paint.ImageOp

	// Per-row widget state maps
	chatClicks map[model.ChatID]*widget.Clickable
	hitClicks  map[string]*widget.Clickable
	msgClicks  map[string]*widget.Clickable
	dlClicks   map[string]*widget.Clickable
}

func newAccountState(summary model.AccountSummary, b backend.Backend) *accountState {
	return &accountState{
		summary:    summary,
		backend:    b,
		status:     model.LinkStatus{Phase: model.LinkStarting},
		messages:   make(map[model.ChatID][]model.Message),
		hasMore:    make(map[model.ChatID]bool),
		chatClicks: make(map[model.ChatID]*widget.Clickable),
		hitClicks:  make(map[string]*widget.Clickable),
		msgClicks:  make(map[string]*widget.Clickable),
		dlClicks:   make(map[string]*widget.Clickable),
	}
}

func (s *accountState) initials() string {
	name := strings.TrimSpace(s.status.SelfName)
	if name == "" {
		name = strings.TrimSpace(s.summary.Label)
	}
	if name == "" {
		return "A" + s.summary.ID.String()
	}
	parts := strings.Fields(name)
	if len(parts) >= 2 {
		return strings.ToUpper(string([]rune(parts[0])[0]) + string([]rune(parts[1])[0]))
	}
	r := []rune(name)
	if len(r) >= 2 {
		return strings.ToUpper(string(r[:2]))
	}
	return strings.ToUpper(string(r[:1]))
}

func (s *accountState) chatClickable(id model.ChatID) *widget.Clickable {
	c, ok := s.chatClicks[id]
	if !ok {
		c = new(widget.Clickable)
		s.chatClicks[id] = c
	}
	return c
}

func (s *accountState) hitClickable(key string) *widget.Clickable {
	c, ok := s.hitClicks[key]
	if !ok {
		c = new(widget.Clickable)
		s.hitClicks[key] = c
	}
	return c
}

func (s *accountState) msgClickable(id string) *widget.Clickable {
	c, ok := s.msgClicks[id]
	if !ok {
		c = new(widget.Clickable)
		s.msgClicks[id] = c
	}
	return c
}

func (s *accountState) dlClickable(id string) *widget.Clickable {
	c, ok := s.dlClicks[id]
	if !ok {
		c = new(widget.Clickable)
		s.dlClicks[id] = c
	}
	return c
}

func (s *accountState) currentChat() (model.Chat, bool) {
	for _, c := range s.chats {
		if c.ID == s.selectedChat {
			return c, true
		}
	}
	return model.Chat{}, false
}

// App is the top-level Gio application shell coordinating multiple accounts,
// views, themes, dialogs, and backend event delivery.
type App struct {
	dirs     paths.AppDirs
	settings settings.Settings
	theme    *theme.Theme
	icons    *IconSet
	demo     bool
	waker    backend.Waker

	accounts     map[model.AccountID]*accountState
	accountOrder []model.AccountID
	activeID     model.AccountID

	// Navigation & filter state
	navTab          navTab
	activeFilter    model.ChatFilter
	lastSearchQuery string
	dialog          dialogKind
	toast           *toastMsg

	// Composer & message action state
	selectedMsgID string
	replyTo       *model.Quote
	editingMsgID  string
	showAttachBar bool
	showEmojiBar  bool
	imageCache    map[string]paint.ImageOp

	// Rail buttons
	railChatsBtn    widget.Clickable
	railArchivedBtn widget.Clickable
	railStarredBtn  widget.Clickable
	railNewChatBtn  widget.Clickable
	railThemeBtn    widget.Clickable
	railSettingsBtn widget.Clickable
	railAccountBtn  widget.Clickable

	// Login widgets
	showPhonePair   bool
	pairToggleBtn   widget.Clickable
	pairSubmitBtn   widget.Clickable
	reconnectBtn    widget.Clickable
	pairPhoneEditor widget.Editor

	// Chat list widgets
	searchEditor   widget.Editor
	chipAll        widget.Clickable
	chipUnread     widget.Clickable
	chipGroups     widget.Clickable
	chipArchived   widget.Clickable
	chatList       widget.List
	searchHitsList widget.List
	starredList    widget.List

	// Conversation header & list widgets
	hdrPinBtn     widget.Clickable
	hdrArchiveBtn widget.Clickable
	hdrHistoryBtn widget.Clickable
	hdrExportBtn  widget.Clickable
	hdrInfoBtn    widget.Clickable
	loadMoreBtn   widget.Clickable
	msgList       widget.List

	// Selected message inline action buttons
	actReplyBtn      widget.Clickable
	actEditBtn       widget.Clickable
	actStarBtn       widget.Clickable
	actDeleteMeBtn   widget.Clickable
	actDeleteAllBtn  widget.Clickable
	actCloseBarBtn   widget.Clickable
	actQuickReacts   [5]widget.Clickable

	// Composer widgets
	composerEditor widget.Editor
	attachEditor   widget.Editor
	sendBtn        widget.Clickable
	attachToggle   widget.Clickable
	emojiToggle    widget.Clickable
	attachSendBtn  widget.Clickable
	cancelModeBtn  widget.Clickable
	quickEmojiBtns [6]widget.Clickable

	// Dialog widgets
	dlgCloseBtn       widget.Clickable
	addAccountBtn     widget.Clickable
	accSwitchClicks   map[model.AccountID]*widget.Clickable
	accRemoveClicks   map[model.AccountID]*widget.Clickable
	themeClicks       map[string]*widget.Clickable
	readReceiptBool   widget.Bool
	typingBool        widget.Bool
	logoutBtn         widget.Clickable
	newChatPhone      widget.Editor
	newChatName       widget.Editor
	newChatSubmitBtn  widget.Clickable
	exportPathEditor  widget.Editor
	exportTxtBtn      widget.Clickable
	exportZipBtn      widget.Clickable
	infoPinBtn        widget.Clickable
	infoMuteBtn       widget.Clickable
	infoArchiveBtn    widget.Clickable
	infoExportBtn     widget.Clickable
}

// Config configures a new Gosapp UI App.
type Config struct {
	Dirs          paths.AppDirs
	Demo          bool
	ThemeOverride string
	Waker         backend.Waker
}

// NewApp initializes settings, theme, and account backends.
func NewApp(cfg Config) (*App, error) {
	if err := cfg.Dirs.EnsureBase(); err != nil {
		return nil, err
	}
	s, err := settings.Load(cfg.Dirs.SettingsFile())
	if err != nil {
		s = settings.Defaults()
	}
	if cfg.ThemeOverride != "" {
		s.ThemeName = cfg.ThemeOverride
	}

	a := &App{
		dirs:            cfg.Dirs,
		settings:        s,
		theme:           theme.New(s.ThemeName),
		icons:           NewIconSet(),
		demo:            cfg.Demo,
		waker:           cfg.Waker,
		accounts:        make(map[model.AccountID]*accountState),
		activeID:        s.ActiveAccount,
		activeFilter:    model.FilterAll,
		imageCache:      make(map[string]paint.ImageOp),
		accSwitchClicks: make(map[model.AccountID]*widget.Clickable),
		accRemoveClicks: make(map[model.AccountID]*widget.Clickable),
		themeClicks:     make(map[string]*widget.Clickable),
	}

	a.searchEditor.SingleLine = true
	a.pairPhoneEditor.SingleLine = true
	a.newChatPhone.SingleLine = true
	a.newChatName.SingleLine = true
	a.attachEditor.SingleLine = true
	a.exportPathEditor.SingleLine = true
	a.composerEditor.Submit = true
	a.readReceiptBool.Value = s.SendReadReceipt
	a.typingBool.Value = s.ShowTyping
	a.msgList.ScrollToEnd = true

	if cfg.Demo {
		// Demo mode always shows two accounts: #1 connected with sample chats,
		// #2 unlinked showing the live QR/phone-pairing workflow.
		acc1 := model.AccountSummary{ID: "1", Label: "Personal (Demo)", Phone: "+57 300 000 0000"}
		acc2 := model.AccountSummary{ID: "2", Label: "Trabajo (Vincular QR)"}
		a.settings.Accounts = []model.AccountSummary{acc1, acc2}
		a.settings.ActiveAccount = "1"
		a.activeID = "1"
		a.spawnAccount(acc1, false)
		a.spawnAccount(acc2, true)
	} else {
		for _, acc := range s.Accounts {
			a.spawnAccount(acc, false)
		}
	}

	return a, nil
}

func (a *App) spawnAccount(summary model.AccountSummary, demoQR bool) {
	var b backend.Backend
	if a.demo {
		b = backend.NewDemoBackend(summary.ID, demoQR, a.waker)
	} else {
		accDirs, err := a.dirs.Account(summary.ID)
		if err != nil {
			return
		}
		b = backend.NewWhatsmeowBackend(accDirs, a.settings.SendReadReceipt, a.settings.ShowTyping, a.waker)
	}
	st := newAccountState(summary, b)
	a.accounts[summary.ID] = st
	a.accountOrder = append(a.accountOrder, summary.ID)
	b.Send(backend.CmdStart{})
}

// Shutdown cleanly stops all account backends and persists settings.
func (a *App) Shutdown() {
	if !a.demo {
		_ = settings.Save(a.dirs.SettingsFile(), a.settings)
	}
	for _, id := range a.accountOrder {
		if st, ok := a.accounts[id]; ok && st.backend != nil {
			st.backend.Shutdown()
		}
	}
}

func (a *App) activeAccount() *accountState {
	if st, ok := a.accounts[a.activeID]; ok {
		return st
	}
	if len(a.accountOrder) > 0 {
		return a.accounts[a.accountOrder[0]]
	}
	return nil
}

func (a *App) otherAccountsHaveUnread() bool {
	for id, st := range a.accounts {
		if id != a.activeID && st.unreadChats > 0 {
			return true
		}
	}
	return false
}

// Layout drains all pending backend events and renders the full frame.
func (a *App) Layout(gtx layout.Context) layout.Dimensions {
	a.drainEvents()

	if a.toast != nil && time.Now().After(a.toast.until) {
		a.toast = nil
	}

	acc := a.activeAccount()

	dims := layout.Stack{}.Layout(gtx,
		// Main workspace: Rail + (Login OR ChatList + Conversation)
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(a.layoutRail),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return dividerV(gtx, a.theme.Palette.Border)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if acc == nil {
						return layout.Dimensions{}
					}
					if a.shouldShowLogin(acc) {
						return a.layoutLogin(gtx, acc)
					}
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return a.layoutChatList(gtx, acc)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return dividerV(gtx, a.theme.Palette.Border)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return a.layoutConversation(gtx, acc)
						}),
					)
				}),
			)
		}),

		// Active modal dialog overlay
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if a.dialog == dialogNone {
				return layout.Dimensions{}
			}
			return a.layoutDialogOverlay(gtx)
		}),

		// Toast overlay at bottom center
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			if a.toast == nil {
				return layout.Dimensions{}
			}
			return layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 20}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					bg := a.theme.Palette.HeaderBg
					fg := a.theme.Palette.Text
					if a.toast.isError {
						bg = a.theme.Palette.Danger
						fg = a.theme.Palette.AccentText
					}
					return layout.Background{}.Layout(gtx,
						func(gtx layout.Context) layout.Dimensions {
							fillRounded(gtx, gtx.Constraints.Min, 10, bg)
							return layout.Dimensions{Size: gtx.Constraints.Min}
						},
						func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: 10, Bottom: 10, Left: 18, Right: 18}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								l := material.Body2(a.theme.Material, a.toast.text)
								l.Color = fg
								l.Font.Weight = font.SemiBold
								return l.Layout(gtx)
							})
						},
					)
				})
			})
		}),
	)

	return dims
}

func (a *App) shouldShowLogin(acc *accountState) bool {
	if len(acc.chats) > 0 && acc.status.Phase != model.LinkUnlinked && acc.status.Phase != model.LinkLoggedOut {
		return false
	}
	switch acc.status.Phase {
	case model.LinkUnlinked, model.LinkLoggedOut, model.LinkFailed:
		return true
	case model.LinkStarting:
		return len(acc.chats) == 0
	default:
		return false
	}
}

func (a *App) drainEvents() {
	for _, id := range a.accountOrder {
		acc := a.accounts[id]
		if acc == nil || acc.backend == nil {
			continue
		}
		isHidden := id != a.activeID
		for {
			select {
			case ev := <-acc.backend.Events():
				a.applyEvent(acc, ev, isHidden)
			default:
				goto nextAccount
			}
		}
	nextAccount:
	}
}

func (a *App) applyEvent(acc *accountState, ev backend.Event, hidden bool) {
	switch e := ev.(type) {
	case backend.EvLinkStatus:
		acc.status = e.Status
		acc.summary.Connected = e.Status.Phase == model.LinkConnected
		if e.Status.SelfName != "" {
			acc.summary.Label = e.Status.SelfName
		}

	case backend.EvChatsLoaded:
		// Preserve live typing activity across chat list refreshes.
		actMap := make(map[model.ChatID]model.ChatActivity)
		byMap := make(map[model.ChatID]string)
		for _, old := range acc.chats {
			if old.Activity != model.ActivityNone {
				actMap[old.ID] = old.Activity
				byMap[old.ID] = old.ActivityBy
			}
		}
		for i := range e.Chats {
			if act, ok := actMap[e.Chats[i].ID]; ok {
				e.Chats[i].Activity = act
				e.Chats[i].ActivityBy = byMap[e.Chats[i].ID]
			}
		}
		acc.chats = e.Chats
		acc.unreadChats = e.UnreadChats
		acc.summary.UnreadChats = e.UnreadChats
		if !hidden && acc.selectedChat == "" && len(e.Chats) > 0 {
			a.selectChat(acc, e.Chats[0].ID)
		}

	case backend.EvMessagesLoaded:
		if e.Prepend {
			acc.messages[e.ChatID] = append(e.Msgs, acc.messages[e.ChatID]...)
		} else {
			acc.messages[e.ChatID] = e.Msgs
		}
		acc.hasMore[e.ChatID] = e.HasMore

	case backend.EvMessageUpserted:
		msgs := acc.messages[e.Msg.ChatID]
		updated := false
		for i := range msgs {
			if msgs[i].ID == e.Msg.ID {
				msgs[i] = e.Msg
				updated = true
				break
			}
		}
		if !updated {
			msgs = append(msgs, e.Msg)
		}
		acc.messages[e.Msg.ChatID] = msgs
		if !hidden && acc.selectedChat == e.Msg.ChatID && !e.Msg.FromMe {
			acc.backend.Send(backend.CmdMarkRead{ChatID: e.Msg.ChatID})
		}

	case backend.EvMessageEdited:
		msgs := acc.messages[e.ChatID]
		for i := range msgs {
			if msgs[i].ID == e.MessageID {
				if msgs[i].Content.Kind == model.ContentText {
					msgs[i].Content.Text = e.NewText
				} else {
					msgs[i].Content.Caption = e.NewText
				}
				msgs[i].Edited = true
				break
			}
		}

	case backend.EvMessageDeleted:
		msgs := acc.messages[e.ChatID]
		for i := range msgs {
			if msgs[i].ID == e.MessageID {
				if e.ForEveryone {
					msgs[i].Content = model.Content{Kind: model.ContentDeleted, Text: "Mensaje eliminado"}
					msgs[i].Reactions = nil
					msgs[i].Quote = nil
				} else {
					msgs = append(msgs[:i], msgs[i+1:]...)
					acc.messages[e.ChatID] = msgs
				}
				break
			}
		}

	case backend.EvReactionUpdated:
		msgs := acc.messages[e.ChatID]
		for i := range msgs {
			if msgs[i].ID != e.MessageID {
				continue
			}
			filtered := msgs[i].Reactions[:0]
			for _, r := range msgs[i].Reactions {
				if r.SenderID != e.Reaction.SenderID {
					filtered = append(filtered, r)
				}
			}
			if e.Reaction.Emoji != "" {
				filtered = append(filtered, e.Reaction)
			}
			msgs[i].Reactions = filtered
			break
		}

	case backend.EvDeliveryUpdated:
		idSet := make(map[string]bool, len(e.MessageIDs))
		for _, id := range e.MessageIDs {
			idSet[id] = true
		}
		msgs := acc.messages[e.ChatID]
		for i := range msgs {
			if idSet[msgs[i].ID] && e.Delivery > msgs[i].Delivery {
				msgs[i].Delivery = e.Delivery
			}
		}

	case backend.EvActivityChanged:
		for i := range acc.chats {
			if acc.chats[i].ID == e.ChatID {
				acc.chats[i].Activity = e.Activity
				acc.chats[i].ActivityBy = e.By
				break
			}
		}

	case backend.EvMediaReady:
		msgs := acc.messages[e.ChatID]
		for i := range msgs {
			if msgs[i].ID == e.MessageID {
				if msgs[i].Content.Media == nil {
					msgs[i].Content.Media = &model.Media{}
				}
				msgs[i].Content.Media.LocalPath = e.LocalPath
				msgs[i].Content.Media.DownloadErr = e.Err
				break
			}
		}
		if e.Err != "" && !hidden {
			a.showToast("Error descargando adjunto: "+e.Err, true)
		}

	case backend.EvSearchResults:
		acc.searchHits = e.Hits

	case backend.EvStarredLoaded:
		acc.starred = e.Msgs

	case backend.EvExportDone:
		if !hidden {
			if e.Err != "" {
				a.showToast("Error exportando: "+e.Err, true)
			} else {
				a.showToast(fmt.Sprintf("Exportados %d mensajes en %s", e.Count, e.DstPath), false)
			}
		}

	case backend.EvChatOpened:
		if !hidden {
			a.selectChat(acc, e.Chat.ID)
		}

	case backend.EvToast:
		if !hidden {
			a.showToast(e.Text, e.IsError)
		}
	}
}

func (a *App) selectChat(acc *accountState, chatID model.ChatID) {
	if acc == nil {
		return
	}
	acc.selectedChat = chatID
	a.selectedMsgID = ""
	a.replyTo = nil
	a.editingMsgID = ""
	a.msgList.ScrollToEnd = true
	acc.backend.Send(backend.CmdLoadMessages{ChatID: chatID, Limit: 60})
	acc.backend.Send(backend.CmdMarkRead{ChatID: chatID})
}

func (a *App) refreshActiveChats() {
	if acc := a.activeAccount(); acc != nil {
		acc.backend.Send(backend.CmdRefreshChats{
			Filter: a.activeFilter,
			Query:  strings.TrimSpace(a.searchEditor.Text()),
		})
	}
}

func (a *App) switchAccount(id model.AccountID) {
	if _, ok := a.accounts[id]; !ok {
		return
	}
	a.activeID = id
	a.settings.ActiveAccount = id
	a.selectedMsgID = ""
	a.replyTo = nil
	a.editingMsgID = ""
	a.showPhonePair = false
	if !a.demo {
		_ = settings.Save(a.dirs.SettingsFile(), a.settings)
	}
	a.refreshActiveChats()
}

func (a *App) addNewAccount() {
	entry := a.settings.AddAccount("")
	a.spawnAccount(entry, a.demo)
	a.switchAccount(entry.ID)
	if !a.demo {
		_ = settings.Save(a.dirs.SettingsFile(), a.settings)
	}
	a.showToast("Cuenta "+entry.Label+" añadida", false)
}

func (a *App) removeAccount(id model.AccountID) {
	if len(a.accountOrder) <= 1 {
		a.showToast("Debe existir al menos una cuenta", true)
		return
	}
	if st, ok := a.accounts[id]; ok {
		st.backend.Shutdown()
		delete(a.accounts, id)
	}
	nextOrder := a.accountOrder[:0]
	for _, x := range a.accountOrder {
		if x != id {
			nextOrder = append(nextOrder, x)
		}
	}
	a.accountOrder = nextOrder
	a.settings.RemoveAccount(id)
	if !a.demo {
		if accDirs, err := a.dirs.Account(id); err == nil {
			_ = accDirs.Remove()
		}
		_ = settings.Save(a.dirs.SettingsFile(), a.settings)
	}
	if a.activeID == id && len(a.accountOrder) > 0 {
		a.switchAccount(a.accountOrder[0])
	}
	a.showToast("Cuenta eliminada", false)
}

func (a *App) cycleTheme() {
	names := theme.BuiltinNames()
	cur := a.theme.Palette.Name
	next := names[0]
	for i, n := range names {
		if n == cur {
			next = names[(i+1)%len(names)]
			break
		}
	}
	a.setTheme(next)
}

func (a *App) setTheme(name string) {
	a.theme.SetPalette(name)
	a.settings.ThemeName = name
	if !a.demo {
		_ = settings.Save(a.dirs.SettingsFile(), a.settings)
	}
	a.showToast("Tema: "+a.theme.Palette.DisplayName, false)
}

func (a *App) showToast(text string, isErr bool) {
	a.toast = &toastMsg{
		text:    text,
		isError: isErr,
		until:   time.Now().Add(3500 * time.Millisecond),
	}
}

func (a *App) loadImageOp(path string) (paint.ImageOp, bool) {
	if path == "" {
		return paint.ImageOp{}, false
	}
	if op, ok := a.imageCache[path]; ok {
		return op, true
	}
	f, err := os.Open(path)
	if err != nil {
		return paint.ImageOp{}, false
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return paint.ImageOp{}, false
	}
	op := paint.NewImageOp(img)
	a.imageCache[path] = op
	return op, true
}

func (a *App) openExternal(path string) {
	if path == "" {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		a.showToast("No se pudo abrir: "+err.Error(), true)
	}
}

func sanitizeFileName(name string) string {
	r := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_", " ", "_")
	clean := r.Replace(strings.TrimSpace(name))
	if clean == "" {
		return "chat"
	}
	return filepath.Clean(clean)
}
