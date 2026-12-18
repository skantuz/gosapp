package paths

import (
	"path/filepath"
	"testing"

	"github.com/skantuz/gosapp/internal/model"
)

func TestAccountIsolation(t *testing.T) {
	root := t.TempDir()
	dirs := Under(root)

	acc1, err := dirs.Account("1")
	if err != nil {
		t.Fatal(err)
	}
	acc2, err := dirs.Account("2")
	if err != nil {
		t.Fatal(err)
	}
	if acc1.ArchiveDB() == acc2.ArchiveDB() {
		t.Fatal("accounts must not share archive.db")
	}
	if acc1.SessionDB() == acc2.SessionDB() {
		t.Fatal("accounts must not share session.db")
	}
	if err := acc1.Ensure(); err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(acc1.ArchiveDB()) != acc1.StateDir {
		t.Fatalf("unexpected archive path %s", acc1.ArchiveDB())
	}

	if _, err := dirs.Account(model.AccountID("../escape")); err == nil {
		t.Fatal("expected path traversal account id to be rejected")
	}
}
