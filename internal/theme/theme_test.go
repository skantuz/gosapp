package theme

import "testing"

func TestThemesAndAvatarColors(t *testing.T) {
	for _, name := range BuiltinNames() {
		th := New(name)
		if th.Palette.Name != name {
			t.Fatalf("got palette %q, want %q", th.Palette.Name, name)
		}
		if th.Palette.Accent.A != 255 {
			t.Fatalf("palette %q has transparent accent", name)
		}
	}
	if AvatarColor("chat-a") != AvatarColor("chat-a") {
		t.Fatal("AvatarColor must be deterministic")
	}
}
