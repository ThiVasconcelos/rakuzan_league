package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
)

func TestRunRejectsBeforeOpeningTheDatabase(t *testing.T) {
	t.Setenv("RIOT_API", "")
	t.Setenv("RANKED_SINCE", "")
	t.Setenv("INGEST_INTERVAL", "")
	dbPath := filepath.Join(t.TempDir(), "league.db")
	t.Setenv("DATABASE_PATH", dbPath)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"ingest"}, "RIOT_API is not set"},
		{[]string{"ingest", "now"}, usage},
		{[]string{"refresh"}, usage},
	} {
		err := run(t.Context(), tc.args, slog.New(slog.DiscardHandler))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("run(%q) = %v, want an error containing %q", tc.args, err, tc.want)
		}
	}
	if _, err := os.Stat(dbPath); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("database created: %v", err)
	}
}

func TestIngestFailsWhileAnotherCollectorRuns(t *testing.T) {
	t.Setenv("RIOT_API", "test-key") // never sent: the run stops at the lock
	t.Setenv("RANKED_SINCE", "")
	t.Setenv("INGEST_INTERVAL", "")
	dbPath := filepath.Join(t.TempDir(), "league.db")
	t.Setenv("DATABASE_PATH", dbPath)
	unlock, err := db.Lock(t.Context(), dbPath+ingestLockSuffix)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()

	err = run(t.Context(), []string{"ingest"}, slog.New(slog.DiscardHandler))
	if err == nil || !strings.Contains(err.Error(), "another collector is running") {
		t.Errorf("run(ingest) = %v, want another collector is running", err)
	}
}

func TestEvery(t *testing.T) {
	// Each run takes 1 h and the interval is 6 h, so runs start at 0 and 7 h.
	for _, tc := range []struct {
		name     string
		cancelAt time.Duration
	}{
		{"cancel while waiting", 10 * time.Hour},
		{"cancel during a run", 7*time.Hour + 30*time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				time.AfterFunc(tc.cancelAt, cancel)
				begin := time.Now()
				var starts []time.Duration
				collect := func(ctx context.Context) error {
					starts = append(starts, time.Since(begin))
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-time.After(time.Hour):
					}
					if len(starts) == 1 {
						return errors.New("riot unavailable")
					}
					return nil
				}
				var log bytes.Buffer
				every(ctx, "ingest", collect, 6*time.Hour, nil, slog.New(slog.NewTextHandler(&log, nil)))

				if want := []time.Duration{0, 7 * time.Hour}; !slices.Equal(starts, want) {
					t.Errorf("runs started at %v, want %v", starts, want)
				}
				if got := time.Since(begin); got != tc.cancelAt {
					t.Errorf("returned after %v, want %v", got, tc.cancelAt)
				}
				// The failed first run is logged; a run cut short by cancel is not.
				if n := strings.Count(log.String(), "ingest failed"); n != 1 {
					t.Errorf("logged %d failures, want 1:\n%s", n, log.String())
				}
			})
		})
	}
}
