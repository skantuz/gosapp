package settings

import (
	"path/filepath"
	"testing"
)

func TestSettingsRoundTripAndMultiAccount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.ActiveAccount != "1" || len(s.Accounts) != 1 {
		t.Fatalf("unexpected defaults: %+v", s)
	}

	acc2 := s.AddAccount("Trabajo")
	if acc2.ID != "2" {
		t.Fatalf("expected account id 2, got %s", acc2.ID)
	}
	s.ActiveAccount = acc2.ID
	s.ThemeName = "nord"

	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ThemeName != "nord" || loaded.ActiveAccount != "2" || len(loaded.Accounts) != 2 {
		t.Fatalf("unexpected loaded settings: %+v", loaded)
	}

	if !loaded.RemoveAccount("2") {
		t.Fatal("expected account 2 to be removed")
	}
	if loaded.ActiveAccount != "1" {
		t.Fatalf("expected fallback active account 1, got %s", loaded.ActiveAccount)
	}
	if loaded.RemoveAccount("1") {
		t.Fatal("should not remove the last remaining account")
	}
}
