// Package model defines UI and storage domain models for Gosapp.
//
// The backend translates WhatsApp protocol types (protobufs and whatsmeow
// events) into these models so UI views never touch protocol internals directly.
package model

import (
	"fmt"
	"strings"
	"time"
)

// ChatID is a canonical JID string: "<phone>@s.whatsapp.net", "<id>@g.us",
// "<id>@newsletter", or "<id>@lid".
type ChatID = string

// AccountID is a safe folder identifier for a linked WhatsApp account ("1", "2", ...).
type AccountID string

// IsSafe ensures an AccountID is a positive decimal integer without leading zeros,
// preventing path traversal when constructing account directories.
func (a AccountID) IsSafe() bool {
	s := string(a)
	if len(s) == 0 || s[0] == '0' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func (a AccountID) String() string { return string(a) }

// ChatKind classifies a WhatsApp conversation.
type ChatKind string

const (
	ChatKindDirect    ChatKind = "direct"
	ChatKindGroup     ChatKind = "group"
	ChatKindBroadcast ChatKind = "broadcast"
)

// ChatKindFromID infers the ChatKind from a JID string.
func ChatKindFromID(id ChatID) ChatKind {
	if idx := strings.LastIndex(id, "@"); idx >= 0 {
		switch id[idx+1:] {
		case "g.us":
			return ChatKindGroup
		case "newsletter", "broadcast":
			return ChatKindBroadcast
		}
	}
	return ChatKindDirect
}

// ChatActivity represents live typing or audio recording presence in a chat.
type ChatActivity string

const (
	ActivityNone           ChatActivity = ""
	ActivityTyping         ChatActivity = "typing"
	ActivityRecordingAudio ChatActivity = "recording"
)

// ChatFilter represents the filter chip selected in the chat list.
type ChatFilter string

const (
	FilterAll      ChatFilter = "all"
	FilterUnread   ChatFilter = "unread"
	FilterGroups   ChatFilter = "groups"
	FilterArchived ChatFilter = "archived"
)

// Delivery tracks the delivery/read status of an outgoing message.
type Delivery int

const (
	DeliveryPending   Delivery = 0
	DeliverySent      Delivery = 1
	DeliveryDelivered Delivery = 2
	DeliveryRead      Delivery = 3
	DeliveryFailed    Delivery = 4
)

// Symbol returns a short visual indicator for message delivery state.
func (d Delivery) Symbol() string {
	switch d {
	case DeliveryPending:
		return "…"
	case DeliverySent:
		return "✓"
	case DeliveryDelivered:
		return "✓✓"
	case DeliveryRead:
		return "✓✓"
	case DeliveryFailed:
		return "!"
	default:
		return ""
	}
}

// ContentKind identifies the type of message payload.
type ContentKind string

const (
	ContentText     ContentKind = "text"
	ContentImage    ContentKind = "image"
	ContentVideo    ContentKind = "video"
	ContentAudio    ContentKind = "audio"
	ContentDocument ContentKind = "document"
	ContentSticker  ContentKind = "sticker"
	ContentLocation ContentKind = "location"
	ContentContact  ContentKind = "contact"
	ContentDeleted  ContentKind = "deleted"
	ContentSystem   ContentKind = "system"
)

// Media holds metadata and local cache state for an attachment.
type Media struct {
	MIME       string `json:"mime,omitempty"`
	FileName   string `json:"file_name,omitempty"`
	SizeBytes  uint64 `json:"size_bytes,omitempty"`
	DurationS  uint32 `json:"duration_s,omitempty"`
	Width      uint32 `json:"width,omitempty"`
	Height     uint32 `json:"height,omitempty"`
	LocalPath  string `json:"local_path,omitempty"`
	IsVoice    bool   `json:"is_voice,omitempty"`
	IsAnimated bool   `json:"is_animated,omitempty"`
	DownloadErr string `json:"download_err,omitempty"`
}

// HumanSize returns a compact human-readable file size string.
func (m Media) HumanSize() string {
	b := m.SizeBytes
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	case b > 0:
		return fmt.Sprintf("%d B", b)
	default:
		return ""
	}
}

// Content is the normalized, protocol-independent payload of a Message.
type Content struct {
	Kind      ContentKind `json:"kind"`
	Text      string      `json:"text,omitempty"`
	Caption   string      `json:"caption,omitempty"`
	Media     *Media      `json:"media,omitempty"`
	Latitude  float64     `json:"lat,omitempty"`
	Longitude float64     `json:"lng,omitempty"`
	PlaceName string      `json:"place_name,omitempty"`
}

// PreviewText produces a single-line summary for the chat list or reply banner.
func (c Content) PreviewText() string {
	switch c.Kind {
	case ContentText:
		return singleLine(c.Text)
	case ContentImage:
		if c.Caption != "" {
			return "[Foto] " + singleLine(c.Caption)
		}
		return "[Foto]"
	case ContentVideo:
		if c.Caption != "" {
			return "[Video] " + singleLine(c.Caption)
		}
		return "[Video]"
	case ContentAudio:
		if c.Media != nil && c.Media.IsVoice {
			if c.Media.DurationS > 0 {
				return fmt.Sprintf("[Nota de voz %d:%02d]", c.Media.DurationS/60, c.Media.DurationS%60)
			}
			return "[Nota de voz]"
		}
		return "[Audio]"
	case ContentDocument:
		if c.Media != nil && c.Media.FileName != "" {
			return "[Archivo] " + c.Media.FileName
		}
		return "[Archivo]"
	case ContentSticker:
		return "[Sticker]"
	case ContentLocation:
		if c.PlaceName != "" {
			return "[Ubicación] " + c.PlaceName
		}
		return "[Ubicación]"
	case ContentContact:
		if c.Text != "" {
			return "[Contacto] " + singleLine(c.Text)
		}
		return "[Contacto]"
	case ContentDeleted:
		return "Mensaje eliminado"
	case ContentSystem:
		return singleLine(c.Text)
	default:
		return singleLine(c.Text)
	}
}

func singleLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

// Quote captures a replied-to message preview.
type Quote struct {
	MessageID  string `json:"message_id"`
	SenderID   string `json:"sender_id,omitempty"`
	SenderName string `json:"sender_name,omitempty"`
	Preview    string `json:"preview"`
}

// Reaction represents an emoji reaction on a message by a sender.
type Reaction struct {
	SenderID   string `json:"sender_id"`
	SenderName string `json:"sender_name,omitempty"`
	Emoji      string `json:"emoji"`
	Timestamp  int64  `json:"timestamp"`
}

// Message is a single archived or live chat message.
type Message struct {
	ID         string     `json:"id"`
	ChatID     ChatID     `json:"chat_id"`
	SenderID   string     `json:"sender_id"`
	SenderName string     `json:"sender_name"`
	FromMe     bool       `json:"from_me"`
	Timestamp  int64      `json:"timestamp"`
	Content    Content    `json:"content"`
	Quote      *Quote     `json:"quote,omitempty"`
	Reactions  []Reaction `json:"reactions,omitempty"`
	Delivery   Delivery   `json:"delivery"`
	Edited     bool       `json:"edited,omitempty"`
	Starred    bool       `json:"starred,omitempty"`
	HasRaw     bool       `json:"has_raw,omitempty"`
}

// Time returns the message's Unix timestamp as a local time.Time.
func (m Message) Time() time.Time {
	return time.Unix(m.Timestamp, 0).Local()
}

// Chat represents a conversation entry in the sidebar and archive.
type Chat struct {
	ID            ChatID       `json:"id"`
	Kind          ChatKind     `json:"kind"`
	Name          string       `json:"name"`
	Phone         string       `json:"phone,omitempty"`
	AvatarPath    string       `json:"avatar_path,omitempty"`
	LastMessage   string       `json:"last_message,omitempty"`
	LastTimestamp int64        `json:"last_timestamp"`
	LastFromMe    bool         `json:"last_from_me"`
	UnreadCount   int          `json:"unread_count"`
	Pinned        bool         `json:"pinned"`
	Archived      bool         `json:"archived"`
	Muted         bool         `json:"muted"`
	Activity      ChatActivity `json:"-"`
	ActivityBy    string       `json:"-"`
	MemberCount   int          `json:"member_count,omitempty"`
	Description   string       `json:"description,omitempty"`
}

// DisplayName returns the best human-readable title for the chat.
func (c Chat) DisplayName() string {
	if strings.TrimSpace(c.Name) != "" {
		return c.Name
	}
	if strings.TrimSpace(c.Phone) != "" {
		return c.Phone
	}
	if idx := strings.Index(c.ID, "@"); idx > 0 {
		return "+" + c.ID[:idx]
	}
	return c.ID
}

// Initials returns 1-2 uppercase characters for fallback avatar rendering.
func (c Chat) Initials() string {
	name := strings.TrimSpace(c.DisplayName())
	if name == "" {
		return "?"
	}
	parts := strings.Fields(name)
	if len(parts) >= 2 {
		r1 := []rune(parts[0])
		r2 := []rune(parts[1])
		return strings.ToUpper(string(r1[0]) + string(r2[0]))
	}
	runes := []rune(name)
	if len(runes) >= 2 {
		return strings.ToUpper(string(runes[:2]))
	}
	return strings.ToUpper(string(runes[:1]))
}

// Contact stores a synced WhatsApp contact entry.
type Contact struct {
	JID        ChatID `json:"jid"`
	Name       string `json:"name"`
	PushName   string `json:"push_name"`
	Phone      string `json:"phone"`
	AvatarPath string `json:"avatar_path,omitempty"`
}

// LinkPhase describes the phone-linking lifecycle of an account.
type LinkPhase string

const (
	LinkStarting     LinkPhase = "starting"
	LinkUnlinked     LinkPhase = "unlinked"
	LinkConnecting   LinkPhase = "connecting"
	LinkConnected    LinkPhase = "connected"
	LinkDisconnected LinkPhase = "disconnected"
	LinkLoggedOut    LinkPhase = "logged_out"
	LinkFailed       LinkPhase = "failed"
)

// LinkStatus captures the current pairing/connection state without leaking secrets in logs.
type LinkStatus struct {
	Phase        LinkPhase
	QRCode       string // raw QR payload when unlinked
	PairCode     string // 8-char phone pairing code when requested
	PairingPhone string // phone number being paired
	Reason       string // non-sensitive disconnect/error reason
	SelfJID      string
	SelfName     string
}

// LogLabel returns a safe, non-sensitive summary for desktop logging.
func (l LinkStatus) LogLabel() string {
	return string(l.Phase)
}

// AccountSummary represents a linked or pending account in the switcher roster.
type AccountSummary struct {
	ID          AccountID `json:"id"`
	Label       string    `json:"label"`
	Phone       string    `json:"phone,omitempty"`
	AvatarPath  string    `json:"avatar_path,omitempty"`
	UnreadChats int       `json:"-"`
	Connected   bool      `json:"-"`
}

// SearchHit represents a message search match across a chat or account.
type SearchHit struct {
	AccountID AccountID
	ChatID    ChatID
	ChatName  string
	Message   Message
}

// ExportFormat controls how a chat history export is written.
type ExportFormat string

const (
	ExportText ExportFormat = "txt"
	ExportZIP  ExportFormat = "zip"
)
