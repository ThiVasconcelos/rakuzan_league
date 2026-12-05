package db

import (
	"context"
	"database/sql"
	"fmt"
)

// Backup writes a consistent copy of the database to path, which must not
// exist yet. Safe while the server runs: VACUUM INTO reads one snapshot, and
// WAL mode lets writers go on beside it.
func Backup(ctx context.Context, conn *sql.DB, path string) error {
	if _, err := conn.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("backup to %s: %w", path, err)
	}
	return nil
}
