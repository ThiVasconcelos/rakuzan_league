package db

import (
	"path/filepath"
	"testing"
)

func TestBackup(t *testing.T) {
	dir := t.TempDir()
	conn, err := Open(t.Context(), filepath.Join(dir, "league.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var want int
	if err := conn.QueryRowContext(t.Context(), `SELECT count(*) FROM schema_migrations`).Scan(&want); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, "backup.db")
	if err := Backup(t.Context(), conn, path); err != nil {
		t.Fatal(err)
	}
	copied, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	var got int
	if err := copied.QueryRowContext(t.Context(), `SELECT count(*) FROM schema_migrations`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want || want == 0 {
		t.Errorf("backup has %d migrations, want %d", got, want)
	}

	// An existing file is never overwritten.
	if err := Backup(t.Context(), conn, path); err == nil {
		t.Error("Backup() over an existing file succeeded, want an error")
	}
}
