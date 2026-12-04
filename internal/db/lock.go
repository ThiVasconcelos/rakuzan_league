package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// ErrLocked means another holder has the lock.
var ErrLocked = errors.New("locked by another process")

// Lock takes the lock file at path, creating it if needed, or fails with
// ErrLocked while another holder has it. The lock is the exclusive SQLite
// lock of an open transaction, so the OS drops it if the process dies.
// unlock releases it.
func Lock(ctx context.Context, path string) (unlock func(), err error) {
	conn, err := sql.Open("sqlite", "file:"+path+"?_txlock=exclusive&_pragma=busy_timeout(0)")
	if err != nil {
		return nil, fmt.Errorf("open lock %s: %w", path, err)
	}
	conn.SetMaxOpenConns(1)
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		conn.Close()
		if se := (*sqlite.Error)(nil); errors.As(err, &se) && se.Code() == sqlite3.SQLITE_BUSY {
			return nil, ErrLocked
		}
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return func() {
		tx.Rollback()
		conn.Close()
	}, nil
}
