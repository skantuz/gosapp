// Package paths resolves OS-native data, config, and cache directories with
// strict per-account isolation.
package paths

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/skantuz/gosapp/internal/model"
)

// AppDirs holds the root directories for Gosapp.
type AppDirs struct {
	ConfigDir string
	StateDir  string
	CacheDir  string
}

// AccountDirs holds the isolated directories for a single WhatsApp account.
type AccountDirs struct {
	AccountID  model.AccountID
	StateDir   string
	CacheDir   string
	MediaDir   string
	AvatarsDir string
}

// Default resolves XDG / OS standard directories for gosapp.
// If overrideRoot is non-empty, all directories live under that root.
func Default(overrideRoot string) (AppDirs, error) {
	if overrideRoot != "" {
		abs, err := filepath.Abs(overrideRoot)
		if err != nil {
			return AppDirs{}, err
		}
		return Under(abs), nil
	}

	cfgBase, err := os.UserConfigDir()
	if err != nil {
		return AppDirs{}, err
	}
	cacheBase, err := os.UserCacheDir()
	if err != nil {
		return AppDirs{}, err
	}

	stateBase := os.Getenv("XDG_STATE_HOME")
	if stateBase == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return AppDirs{}, err
		}
		stateBase = filepath.Join(home, ".local", "state")
	}

	return AppDirs{
		ConfigDir: filepath.Join(cfgBase, "gosapp"),
		StateDir:  filepath.Join(stateBase, "gosapp"),
		CacheDir:  filepath.Join(cacheBase, "gosapp"),
	}, nil
}

// Under constructs a self-contained AppDirs tree under root (used in tests and portable mode).
func Under(root string) AppDirs {
	return AppDirs{
		ConfigDir: filepath.Join(root, "config"),
		StateDir:  filepath.Join(root, "state"),
		CacheDir:  filepath.Join(root, "cache"),
	}
}

// SettingsFile returns the path to the global settings JSON file.
func (d AppDirs) SettingsFile() string {
	return filepath.Join(d.ConfigDir, "settings.json")
}

// ExportsDir returns the default directory for exported chat histories.
func (d AppDirs) ExportsDir() string {
	return filepath.Join(d.StateDir, "exports")
}

// Account returns the isolated directory layout for a specific account ID.
func (d AppDirs) Account(id model.AccountID) (AccountDirs, error) {
	if !id.IsSafe() {
		return AccountDirs{}, fmt.Errorf("unsafe account id %q", id)
	}
	stateDir := filepath.Join(d.StateDir, "accounts", id.String())
	cacheDir := filepath.Join(d.CacheDir, "accounts", id.String())
	return AccountDirs{
		AccountID:  id,
		StateDir:   stateDir,
		CacheDir:   cacheDir,
		MediaDir:   filepath.Join(cacheDir, "media"),
		AvatarsDir: filepath.Join(cacheDir, "avatars"),
	}, nil
}

// EnsureBase creates the top-level config, state, and cache directories.
func (d AppDirs) EnsureBase() error {
	for _, dir := range []string{d.ConfigDir, d.StateDir, d.CacheDir, d.ExportsDir()} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// Ensure creates all per-account directories with owner-only permissions.
func (a AccountDirs) Ensure() error {
	for _, dir := range []string{a.StateDir, a.CacheDir, a.MediaDir, a.AvatarsDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// SessionDB returns the SQLite database path for whatsmeow device credentials.
func (a AccountDirs) SessionDB() string {
	return filepath.Join(a.StateDir, "session.db")
}

// ArchiveDB returns the SQLite database path for the local message archive.
func (a AccountDirs) ArchiveDB() string {
	return filepath.Join(a.StateDir, "archive.db")
}

// Remove deletes all state and cache files belonging to this account.
func (a AccountDirs) Remove() error {
	if err := os.RemoveAll(a.StateDir); err != nil {
		return err
	}
	return os.RemoveAll(a.CacheDir)
}
