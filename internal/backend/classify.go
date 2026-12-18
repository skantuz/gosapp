package backend

import (
	"fmt"
	"strings"

	"github.com/skantuz/gosapp/internal/model"
	"go.mau.fi/whatsmeow/proto/waE2E"
)

// ClassifiedMessage is the normalized result of unpacking a WhatsApp protobuf message.
type ClassifiedMessage struct {
	Content model.Content
	Quote   *model.Quote

	// Special protocol mutations handled separately by the worker:
	IsReaction     bool
	ReactionTarget string
	ReactionEmoji  string

	IsRevoke     bool
	RevokeTarget string

	IsEdit     bool
	EditTarget string
	EditText   string

	Ignore bool
}

// UnwrapMessage strips common WhatsApp wrapper envelopes (Ephemeral, ViewOnce,
// DocumentWithCaption, DeviceSentMessage) to reach the inner payload.
func UnwrapMessage(m *waE2E.Message) *waE2E.Message {
	for i := 0; i < 6 && m != nil; i++ {
		switch {
		case m.GetDeviceSentMessage().GetMessage() != nil:
			m = m.GetDeviceSentMessage().GetMessage()
		case m.GetEphemeralMessage().GetMessage() != nil:
			m = m.GetEphemeralMessage().GetMessage()
		case m.GetViewOnceMessage().GetMessage() != nil:
			m = m.GetViewOnceMessage().GetMessage()
		case m.GetViewOnceMessageV2().GetMessage() != nil:
			m = m.GetViewOnceMessageV2().GetMessage()
		case m.GetViewOnceMessageV2Extension().GetMessage() != nil:
			m = m.GetViewOnceMessageV2Extension().GetMessage()
		case m.GetDocumentWithCaptionMessage().GetMessage() != nil:
			m = m.GetDocumentWithCaptionMessage().GetMessage()
		case m.GetEditedMessage().GetMessage() != nil:
			m = m.GetEditedMessage().GetMessage()
		default:
			return m
		}
	}
	return m
}

// ClassifyMessage translates a WhatsApp protobuf message into Gosapp's domain Content.
func ClassifyMessage(raw *waE2E.Message) ClassifiedMessage {
	if raw == nil {
		return ClassifiedMessage{Ignore: true}
	}
	m := UnwrapMessage(raw)
	if m == nil {
		return ClassifiedMessage{Ignore: true}
	}

	// 1. Protocol messages: revokes & edits
	if pm := m.GetProtocolMessage(); pm != nil {
		switch pm.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			return ClassifiedMessage{
				IsRevoke:     true,
				RevokeTarget: pm.GetKey().GetID(),
			}
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			edited := UnwrapMessage(pm.GetEditedMessage())
			newText := extractPlainText(edited)
			return ClassifiedMessage{
				IsEdit:     true,
				EditTarget: pm.GetKey().GetID(),
				EditText:   newText,
			}
		default:
			return ClassifiedMessage{Ignore: true}
		}
	}

	// 2. Reactions
	if rx := m.GetReactionMessage(); rx != nil {
		return ClassifiedMessage{
			IsReaction:     true,
			ReactionTarget: rx.GetKey().GetID(),
			ReactionEmoji:  rx.GetText(),
		}
	}

	// 3. Plain text
	if txt := m.GetConversation(); txt != "" {
		return ClassifiedMessage{
			Content: model.Content{Kind: model.ContentText, Text: txt},
		}
	}

	// 4. Extended text (replies, links, mentions)
	if ext := m.GetExtendedTextMessage(); ext != nil {
		return ClassifiedMessage{
			Content: model.Content{Kind: model.ContentText, Text: ext.GetText()},
			Quote:   extractQuote(ext.GetContextInfo()),
		}
	}

	// 5. Image
	if img := m.GetImageMessage(); img != nil {
		return ClassifiedMessage{
			Content: model.Content{
				Kind:    model.ContentImage,
				Caption: img.GetCaption(),
				Media: &model.Media{
					MIME:      img.GetMimetype(),
					SizeBytes: img.GetFileLength(),
					Width:     img.GetWidth(),
					Height:    img.GetHeight(),
				},
			},
			Quote: extractQuote(img.GetContextInfo()),
		}
	}

	// 6. Video / PTV
	if vid := m.GetVideoMessage(); vid != nil {
		return ClassifiedMessage{
			Content: model.Content{
				Kind:    model.ContentVideo,
				Caption: vid.GetCaption(),
				Media: &model.Media{
					MIME:       vid.GetMimetype(),
					SizeBytes:  vid.GetFileLength(),
					DurationS:  vid.GetSeconds(),
					Width:      vid.GetWidth(),
					Height:     vid.GetHeight(),
					IsAnimated: vid.GetGifPlayback(),
				},
			},
			Quote: extractQuote(vid.GetContextInfo()),
		}
	}

	// 7. Audio / Voice message
	if aud := m.GetAudioMessage(); aud != nil {
		return ClassifiedMessage{
			Content: model.Content{
				Kind: model.ContentAudio,
				Media: &model.Media{
					MIME:      aud.GetMimetype(),
					SizeBytes: aud.GetFileLength(),
					DurationS: aud.GetSeconds(),
					IsVoice:   aud.GetPTT(),
				},
			},
			Quote: extractQuote(aud.GetContextInfo()),
		}
	}

	// 8. Document
	if doc := m.GetDocumentMessage(); doc != nil {
		fname := doc.GetFileName()
		if fname == "" {
			fname = doc.GetTitle()
		}
		return ClassifiedMessage{
			Content: model.Content{
				Kind:    model.ContentDocument,
				Caption: doc.GetCaption(),
				Media: &model.Media{
					MIME:      doc.GetMimetype(),
					FileName:  fname,
					SizeBytes: doc.GetFileLength(),
				},
			},
			Quote: extractQuote(doc.GetContextInfo()),
		}
	}

	// 9. Sticker
	if stk := m.GetStickerMessage(); stk != nil {
		return ClassifiedMessage{
			Content: model.Content{
				Kind: model.ContentSticker,
				Media: &model.Media{
					MIME:       stk.GetMimetype(),
					SizeBytes:  stk.GetFileLength(),
					Width:      stk.GetWidth(),
					Height:     stk.GetHeight(),
					IsAnimated: stk.GetIsAnimated(),
				},
			},
			Quote: extractQuote(stk.GetContextInfo()),
		}
	}

	// 10. Location
	if loc := m.GetLocationMessage(); loc != nil {
		name := strings.TrimSpace(loc.GetName())
		if name == "" {
			name = strings.TrimSpace(loc.GetAddress())
		}
		return ClassifiedMessage{
			Content: model.Content{
				Kind:      model.ContentLocation,
				Latitude:  loc.GetDegreesLatitude(),
				Longitude: loc.GetDegreesLongitude(),
				PlaceName: name,
				Text:      fmt.Sprintf("%.5f, %.5f", loc.GetDegreesLatitude(), loc.GetDegreesLongitude()),
			},
			Quote: extractQuote(loc.GetContextInfo()),
		}
	}

	// 11. Contact
	if ct := m.GetContactMessage(); ct != nil {
		return ClassifiedMessage{
			Content: model.Content{
				Kind: model.ContentContact,
				Text: ct.GetDisplayName(),
			},
			Quote: extractQuote(ct.GetContextInfo()),
		}
	}

	// Ignore non-user-facing protocol bookkeeping (senderKeyDistribution, etc.)
	if m.GetSenderKeyDistributionMessage() != nil || m.GetMessageContextInfo() != nil {
		return ClassifiedMessage{Ignore: true}
	}

	return ClassifiedMessage{
		Content: model.Content{Kind: model.ContentSystem, Text: "[Mensaje no soportado]"},
	}
}

func extractPlainText(m *waE2E.Message) string {
	if m == nil {
		return ""
	}
	if s := m.GetConversation(); s != "" {
		return s
	}
	if ext := m.GetExtendedTextMessage(); ext != nil {
		return ext.GetText()
	}
	if img := m.GetImageMessage(); img != nil {
		return img.GetCaption()
	}
	if vid := m.GetVideoMessage(); vid != nil {
		return vid.GetCaption()
	}
	if doc := m.GetDocumentMessage(); doc != nil {
		return doc.GetCaption()
	}
	return ""
}

func extractQuote(ci *waE2E.ContextInfo) *model.Quote {
	if ci == nil || ci.GetStanzaID() == "" {
		return nil
	}
	preview := ""
	if qm := ci.GetQuotedMessage(); qm != nil {
		cl := ClassifyMessage(qm)
		if !cl.Ignore {
			preview = cl.Content.PreviewText()
		}
	}
	return &model.Quote{
		MessageID: ci.GetStanzaID(),
		SenderID:  ci.GetParticipant(),
		Preview:   preview,
	}
}
