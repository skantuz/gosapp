// Package settings manages atomic persistence of application settings and the
// multi-account roster.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"

	"github.com/skantuz/gosapp/internal/model"
)

// Settings stores user preferences and the list of configured WhatsApp accounts.
type Settings struct {
	ThemeName       string                 `json:"theme_name"`
	ActiveAccount   model.AccountID        `json:"active_account"`
	Accounts        []model.AccountSummary `json:"accounts"`
	SendReadReceipt bool                   `json:"send_read_receipts"`
	ShowTyping      bool                   `json:"show_typing"`
	AutoDownloadMB  int                    `json:"auto_download_mb"`
	DownloadDir     string                 `json:"download_dir,omitempty"`
}

// Defaults returns Gosapp's out-of-the-box settings with one default account slot.
func Defaults() Settings {
	return Settings{
		ThemeName:       "dark",
		ActiveAccount:   model.AccountID("1"),
		Accounts:        []model.AccountSummary{{ID: "1", Label: "Cuenta principal"}},
		SendReadReceipt: true,
		ShowTyping:      true,
		AutoDownloadMB:  16,
	}
}

// Load reads settings from path, falling back to Defaults if the file does not exist.
func Load(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Defaults(), nil
		}
		return Defaults(), err
	}
	s := Defaults()
	if err := json.Unmarshal(data, &s); err != nil {
		return Defaults(), err
	}
	s.normalize()
	return s, nil
}

// Save writes settings atomically via a temporary sibling file and rename so a
// crash never leaves a half-written config file.
func Save(path string, s Settings) error {
	s.normalize()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// AddAccount allocates the next unused numeric AccountID and appends it to the roster.
func (s *Settings) AddAccount(label string) model.AccountSummary {
	maxID := 0
	for _, a := range s.Accounts {
		if n, err := strconv.Atoi(a.ID.String()); err == nil && n > maxID {
			maxID = n
		}
	}
	nextID := model.AccountID(strconv.Itoa(maxID + 1))
	if label == "" {
		label = "Cuenta " + nextID.String()
	}
	entry := model.AccountSummary{ID: nextID, Label: label}
	s.Accounts = append(s.Accounts, entry)
	return entry
}

// RemoveAccount removes an account from the roster and ensures ActiveAccount remains valid.
func (s *Settings) RemoveAccount(id model.AccountID) bool {
	if len(s.Accounts) <= 1 {
		return false
	}
	filtered := s.Accounts[:0]
	removed := false
	for _, a := range s.Accounts {
		if a.ID == id {
			removed = true
			continue
		}
		filtered = append(filtered, a)
	}
	s.Accounts = filtered
	if removed && s.ActiveAccount == id && len(s.Accounts) > 0 {
		s.ActiveAccount = s.Accounts[0].ID
	}
	return removed
}

func (s *Settings) normalize() {
	if s.ThemeName == "" {
		s.ThemeName = "dark"
	}
	if s.AutoDownloadMB <= 0 {
		s.AutoDownloadMB = 16
	}
	valid := make([]model.AccountSummary, 0, len(s.Accounts))
	seen := make(map[model.AccountID]bool)
	for _, a := range s.Accounts {
		if a.ID.IsSafe() && !seen[a.ID] {
			seen[a.ID] = true
			valid = append(valid, a)
		}
	}
	if len(valid) == 0 {
		valid = []model.AccountSummary{{ID: "1", Label: "Cuenta principal"}}
	}
	s.Accounts = valid
	if !seen[s.ActiveAccount] {
		s.ActiveAccount = s.Accounts[0].ID
	}
}
