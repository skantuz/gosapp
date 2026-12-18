package model

import "testing"

func TestAccountIDSafety(t *testing.T) {
	valid := []AccountID{"1", "2", "42", "999"}
	for _, id := range valid {
		if !id.IsSafe() {
			t.Fatalf("expected %q to be safe", id)
		}
	}
	invalid := []AccountID{"", "0", "01", "../1", "1/2", "abc", "-1"}
	for _, id := range invalid {
		if id.IsSafe() {
			t.Fatalf("expected %q to be unsafe", id)
		}
	}
}

func TestChatKindFromID(t *testing.T) {
	if got := ChatKindFromID("573001234567@s.whatsapp.net"); got != ChatKindDirect {
		t.Fatalf("got %v, want direct", got)
	}
	if got := ChatKindFromID("120363025@g.us"); got != ChatKindGroup {
		t.Fatalf("got %v, want group", got)
	}
	if got := ChatKindFromID("12345@newsletter"); got != ChatKindBroadcast {
		t.Fatalf("got %v, want broadcast", got)
	}
}

func TestParseMarkup(t *testing.T) {
	spans := ParseMarkup("Hola *mundo* _bonito_ ~tachado~ `codigo` https://github.com/skantuz/gosapp.")
	want := []TextSpan{
		{Text: "Hola ", Style: StylePlain},
		{Text: "mundo", Style: StyleBold},
		{Text: " ", Style: StylePlain},
		{Text: "bonito", Style: StyleItalic},
		{Text: " ", Style: StylePlain},
		{Text: "tachado", Style: StyleStrike},
		{Text: " ", Style: StylePlain},
		{Text: "codigo", Style: StyleCode},
		{Text: " ", Style: StylePlain},
		{Text: "https://github.com/skantuz/gosapp", Style: StyleLink},
		{Text: ".", Style: StylePlain},
	}
	if len(spans) != len(want) {
		t.Fatalf("got %d spans (%+v), want %d (%+v)", len(spans), spans, len(want), want)
	}
	for i := range want {
		if spans[i] != want[i] {
			t.Fatalf("span[%d] = %+v, want %+v", i, spans[i], want[i])
		}
	}
}

func TestParseMarkupCodeBlock(t *testing.T) {
	spans := ParseMarkup("Mira ```go test ./...``` listo")
	if len(spans) != 3 || spans[1].Style != StyleCodeBlock || spans[1].Text != "go test ./..." {
		t.Fatalf("unexpected spans: %+v", spans)
	}
}
