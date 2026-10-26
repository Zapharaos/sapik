// Package backup copies the database and the uploaded files every night,
// keeping the most recent copies.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.uber.org/zap"
)

// dirLayout names a backup directory after its time ("2026-10-25_2125").
const dirLayout = "2006-01-02_1504"

// Config sets where and when backups are made.
type Config struct {
	// Dir holds one directory per backup.
	Dir string
	// UploadsDir is copied along with the database.
	UploadsDir string
	// At is the local time of the nightly backup ("03:30").
	At string
	// Keep is the number of backups kept (older ones are removed).
	Keep int
}

// Run makes a backup: a consistent copy of the database (VACUUM INTO) and of
// the uploaded files, then removes the oldest backups beyond Keep.
func Run(ctx context.Context, db *sql.DB, cfg Config) (string, error) {
	dir := filepath.Join(cfg.Dir, time.Now().Format(dirLayout))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dbFile := filepath.Join(dir, "sapik.db")
	_ = os.Remove(dbFile) // VACUUM INTO refuses an existing file.
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, dbFile); err != nil {
		return "", fmt.Errorf("copy database: %w", err)
	}
	if cfg.UploadsDir != "" {
		if err := copyDir(cfg.UploadsDir, filepath.Join(dir, "uploads")); err != nil {
			return "", fmt.Errorf("copy uploads: %w", err)
		}
	}
	if err := prune(cfg.Dir, cfg.Keep); err != nil {
		zap.L().Warn("Failed to remove old backups", zap.Error(err))
	}
	return dir, nil
}

// copyDir copies the files of a directory (uploads are never modified, so a
// hard link is enough when the file system allows it).
func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		from, to := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		if err := os.Link(from, to); err == nil || errors.Is(err, os.ErrExist) {
			continue
		}
		if err := copyFile(from, to); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// prune removes the oldest backups beyond keep.
func prune(dir string, keep int) error {
	if keep <= 0 {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	names := []string{}
	for _, e := range entries {
		if _, err := time.Parse(dirLayout, e.Name()); e.IsDir() && err == nil {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for len(names) > keep {
		if err := os.RemoveAll(filepath.Join(dir, names[0])); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}

// next returns the next time of day at "HH:MM" after now.
func next(at string, now time.Time) (time.Time, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(at))
	if err != nil {
		return time.Time{}, fmt.Errorf("backup time must use the HH:MM format: %w", err)
	}
	run := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
	if !run.After(now) {
		run = run.AddDate(0, 0, 1)
	}
	return run, nil
}

// Schedule makes a backup every day at cfg.At until ctx is done, then calls
// after (to tidy up other things nightly, e.g. expired sessions).
func Schedule(ctx context.Context, db *sql.DB, cfg Config, after func(context.Context)) error {
	if _, err := next(cfg.At, time.Now()); err != nil {
		return err
	}
	go func() {
		for {
			run, _ := next(cfg.At, time.Now())
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Until(run)):
			}
			if dir, err := Run(ctx, db, cfg); err != nil {
				zap.L().Error("Nightly backup failed", zap.Error(err))
			} else {
				zap.L().Info("Nightly backup done", zap.String("dir", dir))
			}
			if after != nil {
				after(ctx)
			}
		}
	}()
	return nil
}
