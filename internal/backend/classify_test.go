package backend

import (
	"testing"
	"time"

	"github.com/skantuz/gosapp/internal/model"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestClassifyMessageVariants(t *testing.T) {
	// Plain text
	cl := ClassifyMessage(&waE2E.Message{Conversation: proto.String("Hola")})
	if cl.Content.Kind != model.ContentText || cl.Content.Text != "Hola" {
		t.Fatalf("unexpected plain text: %+v", cl)
	}

	// Ephemeral-wrapped extended text with quote
	ephem := &waE2E.Message{
		EphemeralMessage: &waE2E.FutureProofMessage{
			Message: &waE2E.Message{
				ExtendedTextMessage: &waE2E.ExtendedTextMessage{
					Text: proto.String("Respuesta"),
					ContextInfo: &waE2E.ContextInfo{
						StanzaID:      proto.String("orig-1"),
						Participant:   proto.String("57300@s.whatsapp.net"),
						QuotedMessage: &waE2E.Message{Conversation: proto.String("Original")},
					},
				},
			},
		},
	}
	cl = ClassifyMessage(ephem)
	if cl.Content.Text != "Respuesta" || cl.Quote == nil || cl.Quote.MessageID != "orig-1" || cl.Quote.Preview != "Original" {
		t.Fatalf("unexpected wrapped quote: %+v", cl)
	}

	// Reaction
	rx := &waE2E.Message{
		ReactionMessage: &waE2E.ReactionMessage{
			Text: proto.String("🔥"),
		},
	}
	cl = ClassifyMessage(rx)
	if !cl.IsReaction || cl.ReactionEmoji != "🔥" {
		t.Fatalf("unexpected reaction: %+v", cl)
	}

	// Edit protocol message
	edit := &waE2E.Message{
		ProtocolMessage: &waE2E.ProtocolMessage{
			Type:          waE2E.ProtocolMessage_MESSAGE_EDIT.Enum(),
			EditedMessage: &waE2E.Message{Conversation: proto.String("Editado")},
		},
	}
	cl = ClassifyMessage(edit)
	if !cl.IsEdit || cl.EditText != "Editado" {
		t.Fatalf("unexpected edit: %+v", cl)
	}
}

func TestDemoBackendFlow(t *testing.T) {
	woke := make(chan struct{}, 16)
	demo := NewDemoBackend("1", false, func() {
		select {
		case woke <- struct{}{}:
		default:
		}
	})
	defer demo.Shutdown()

	demo.Send(CmdStart{})

	gotConnected := false
	gotChats := false
	deadline := time.After(3 * time.Second)
	for !(gotConnected && gotChats) {
		select {
		case ev := <-demo.Events():
			switch e := ev.(type) {
			case EvLinkStatus:
				if e.Status.Phase == model.LinkConnected {
					gotConnected = true
				}
			case EvChatsLoaded:
				if len(e.Chats) >= 3 {
					gotChats = true
				}
			}
		case <-deadline:
			t.Fatalf("timed out waiting for demo startup (connected=%v chats=%v)", gotConnected, gotChats)
		}
	}

	// Send a message and confirm upsert arrives
	demo.Send(CmdSendText{ChatID: "120363010001@g.us", Text: "Hola desde test"})
	deadline = time.After(3 * time.Second)
	for {
		select {
		case ev := <-demo.Events():
			if up, ok := ev.(EvMessageUpserted); ok && up.Msg.FromMe && up.Msg.Content.Text == "Hola desde test" {
				return
			}
		case <-deadline:
			t.Fatal("timed out waiting for sent message event")
		}
	}
}
