package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/database"
)

func TestRunCopiesAndPrunes(t *testing.T) {
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "sapik.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	uploads := filepath.Join(root, "uploads")
	if err := os.MkdirAll(uploads, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploads, "picture"), []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}

	backups := filepath.Join(root, "backups")
	for _, old := range []string{"2026-01-01_0330", "2026-01-02_0330", "not-a-backup"} {
		if err := os.MkdirAll(filepath.Join(backups, old), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	dir, err := Run(context.Background(), db, Config{Dir: backups, UploadsDir: uploads, Keep: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sapik.db")); err != nil {
		t.Fatal("database not copied:", err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "uploads", "picture")); err != nil || string(data) != "jpeg" {
		t.Fatal("uploads not copied:", err)
	}
	entries, _ := os.ReadDir(backups)
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if len(names) != 3 || names[0] != "2026-01-02_0330" || names[2] != "not-a-backup" {
		t.Fatalf("unexpected backups after pruning: %v", names)
	}
}

func TestNext(t *testing.T) {
	now := time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC)
	if got, _ := next("03:30", now); !got.Equal(time.Date(2026, 10, 26, 3, 30, 0, 0, time.UTC)) {
		t.Fatalf("next 03:30 = %v", got)
	}
	if got, _ := next("18:00", now); !got.Equal(time.Date(2026, 10, 25, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("next 18:00 = %v", got)
	}
	if _, err := next("3h", now); err == nil {
		t.Fatal("a bad time is refused")
	}
}
