// Package backend implements the asynchronous channel bridge between the Gio UI
// and each account's WhatsApp protocol worker (whatsmeow or demo simulator).
//
// Architecture:
//   - The UI sends Commands over a buffered channel.
//   - The worker emits Events over a buffered channel and triggers Waker() so
//     the window repaints strictly on demand without polling loops.
package backend

import (
	"github.com/skantuz/gosapp/internal/model"
)

// Waker notifies the UI event loop that new events are ready to be drained.
type Waker func()

// Command is sent from the UI to an account backend.
type Command interface {
	isCommand()
}

// Event is sent from an account backend to the UI.
type Event interface {
	isEvent()
	Account() model.AccountID
}

// Backend is the interface shared by the live whatsmeow worker and the --demo simulator.
type Backend interface {
	AccountID() model.AccountID
	Send(cmd Command)
	Events() <-chan Event
	Shutdown()
}

// --- Commands ---

type CmdStart struct{}
type CmdRequestPairPhone struct{ Phone string }
type CmdRefreshChats struct {
	Filter model.ChatFilter
	Query  string
}
type CmdLoadMessages struct {
	ChatID   model.ChatID
	BeforeTS int64
	BeforeID string
	Limit    int
}
type CmdFetchOlderHistory struct {
	ChatID model.ChatID
}
type CmdSendText struct {
	ChatID  model.ChatID
	Text    string
	ReplyTo *model.Quote
}
type CmdSendAttachment struct {
	ChatID   model.ChatID
	FilePath string
	Caption  string
	ReplyTo  *model.Quote
}
type CmdEditMessage struct {
	ChatID    model.ChatID
	MessageID string
	NewText   string
}
type CmdReactMessage struct {
	ChatID    model.ChatID
	MessageID string
	SenderID  string
	Emoji     string // empty removes reaction
}
type CmdDeleteMessage struct {
	ChatID      model.ChatID
	MessageID   string
	SenderID    string
	ForEveryone bool
}
type CmdDownloadMedia struct {
	ChatID    model.ChatID
	MessageID string
}
type CmdMarkRead struct {
	ChatID model.ChatID
}
type CmdSendTyping struct {
	ChatID model.ChatID
	Typing bool
}
type CmdSearchMessages struct {
	ChatID model.ChatID // empty = search across all chats
	Query  string
}
type CmdExportChat struct {
	ChatID  model.ChatID
	Format  model.ExportFormat
	DstPath string
}
type CmdTogglePin struct {
	ChatID model.ChatID
	Pinned bool
}
type CmdToggleArchive struct {
	ChatID   model.ChatID
	Archived bool
}
type CmdToggleMute struct {
	ChatID model.ChatID
	Muted  bool
}
type CmdToggleStar struct {
	ChatID    model.ChatID
	MessageID string
}
type CmdStartNewChat struct {
	Phone string
	Name  string
}
type CmdLogout struct{}
type CmdUpdateSettings struct {
	SendReadReceipts bool
	ShowTyping       bool
}

func (CmdStart) isCommand()             {}
func (CmdRequestPairPhone) isCommand()  {}
func (CmdRefreshChats) isCommand()      {}
func (CmdLoadMessages) isCommand()      {}
func (CmdFetchOlderHistory) isCommand() {}
func (CmdSendText) isCommand()          {}
func (CmdSendAttachment) isCommand()    {}
func (CmdEditMessage) isCommand()       {}
func (CmdReactMessage) isCommand()      {}
func (CmdDeleteMessage) isCommand()     {}
func (CmdDownloadMedia) isCommand()     {}
func (CmdMarkRead) isCommand()          {}
func (CmdSendTyping) isCommand()        {}
func (CmdSearchMessages) isCommand()    {}
func (CmdExportChat) isCommand()        {}
func (CmdTogglePin) isCommand()         {}
func (CmdToggleArchive) isCommand()     {}
func (CmdToggleMute) isCommand()        {}
func (CmdToggleStar) isCommand()        {}
func (CmdStartNewChat) isCommand()      {}
func (CmdLogout) isCommand()            {}
func (CmdUpdateSettings) isCommand()    {}

// --- Events ---

type BaseEvent struct {
	AccountID model.AccountID
}

func (b BaseEvent) Account() model.AccountID { return b.AccountID }

type EvLinkStatus struct {
	BaseEvent
	Status model.LinkStatus
}

type EvChatsLoaded struct {
	BaseEvent
	Chats       []model.Chat
	UnreadChats int
}

type EvMessagesLoaded struct {
	BaseEvent
	ChatID  model.ChatID
	Prepend bool
	HasMore bool
	Msgs    []model.Message
}

type EvMessageUpserted struct {
	BaseEvent
	Msg model.Message
}

type EvMessageEdited struct {
	BaseEvent
	ChatID    model.ChatID
	MessageID string
	NewText   string
}

type EvMessageDeleted struct {
	BaseEvent
	ChatID      model.ChatID
	MessageID   string
	ForEveryone bool
}

type EvReactionUpdated struct {
	BaseEvent
	ChatID    model.ChatID
	MessageID string
	Reaction  model.Reaction
}

type EvDeliveryUpdated struct {
	BaseEvent
	ChatID     model.ChatID
	MessageIDs []string
	Delivery   model.Delivery
}

type EvActivityChanged struct {
	BaseEvent
	ChatID   model.ChatID
	Activity model.ChatActivity
	By       string
}

type EvMediaReady struct {
	BaseEvent
	ChatID    model.ChatID
	MessageID string
	LocalPath string
	Err       string
}

type EvSearchResults struct {
	BaseEvent
	Query string
	Hits  []model.SearchHit
}

type EvStarredLoaded struct {
	BaseEvent
	Msgs []model.Message
}

type EvExportDone struct {
	BaseEvent
	ChatID   model.ChatID
	DstPath  string
	Count    int
	Err      string
}

type EvChatOpened struct {
	BaseEvent
	Chat model.Chat
}

type EvToast struct {
	BaseEvent
	Text    string
	IsError bool
}

func (EvLinkStatus) isEvent()      {}
func (EvChatsLoaded) isEvent()     {}
func (EvMessagesLoaded) isEvent()  {}
func (EvMessageUpserted) isEvent() {}
func (EvMessageEdited) isEvent()   {}
func (EvMessageDeleted) isEvent()  {}
func (EvReactionUpdated) isEvent() {}
func (EvDeliveryUpdated) isEvent() {}
func (EvActivityChanged) isEvent() {}
func (EvMediaReady) isEvent()      {}
func (EvSearchResults) isEvent()   {}
func (EvStarredLoaded) isEvent()   {}
func (EvExportDone) isEvent()      {}
func (EvChatOpened) isEvent()      {}
func (EvToast) isEvent()           {}
