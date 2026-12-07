// Command server runs the Rakuzan League API, seeds a season, or collects
// ranked Riot data once.
//
//	server [serve]
//	server seed [-replace] FILE
//	server ingest
//	server backup FILE
//
// When RIOT_API is set, serve also collects Riot data at startup and then
// every INGEST_INTERVAL; each collection run also polls the tournament
// codes without a match, and with RIOT_TOURNAMENT=real serve checks the
// codes Riot's callback named every minute. Serve brings the tavern's bets
// up to date every minute, so betting windows close and fines land on
// time.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // season timezones must load on hosts without tzdata

	"github.com/ThiVasconcelos/rakuzan_league/internal/api"
	"github.com/ThiVasconcelos/rakuzan_league/internal/arena"
	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
	"github.com/ThiVasconcelos/rakuzan_league/internal/cards"
	"github.com/ThiVasconcelos/rakuzan_league/internal/config"
	"github.com/ThiVasconcelos/rakuzan_league/internal/db"
	"github.com/ThiVasconcelos/rakuzan_league/internal/ingest"
	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
	"github.com/ThiVasconcelos/rakuzan_league/internal/tournament"
)

const usage = "usage: server [serve] | server seed [-replace] FILE | server ingest | server backup FILE | server tavern-reset AMOUNT"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(context.Background(), os.Args[1:], logger); err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "serve", "seed":
	case "ingest":
		if len(args) > 0 {
			return errors.New(usage)
		}
		if cfg.RiotAPIKey == "" {
			return errors.New("ingest: RIOT_API is not set (see .env.example)")
		}
	case "backup", "tavern-reset":
		if len(args) != 1 {
			return errors.New(usage)
		}
	default:
		return errors.New(usage)
	}

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	conn, err := db.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer conn.Close()

	switch cmd {
	case "seed":
		return seed(ctx, conn, args, logger)
	case "ingest":
		client := riot.New(cfg.RiotAPIKey)
		return collector(cfg, conn, client, tournaments(cfg, conn, client, logger), logger)(ctx)
	case "backup":
		return db.Backup(ctx, conn, args[0])
	case "tavern-reset":
		// Every participant's balance set to AMOUNT (docs/tavern.md, Currency).
		amount, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil || amount < 0 {
			return errors.New(usage)
		}
		moved, err := bets.New(conn, bets.DefaultRules()).ResetBalances(ctx, amount, time.Now())
		if err != nil {
			return err
		}
		logger.Info("tavern balances reset", "amount", amount, "players_moved", moved)
		return nil
	}
	return serve(ctx, cfg, conn, logger)
}

// ingestLockSuffix names the collector lock file after the database file.
const ingestLockSuffix = ".ingest-lock"

// tournaments returns the tournament codes and test games service: codes
// in RIOT_TOURNAMENT's mode, both off without a client.
func tournaments(cfg config.Config, conn *sql.DB, client *riot.Client, logger *slog.Logger) *tournament.Service {
	if client == nil {
		return tournament.New(conn, logger, nil, nil, riot.TournamentOff, cfg.Auth.PublicURL)
	}
	return tournament.New(conn, logger, client.Tournament(cfg.Tournament == riot.TournamentStub),
		ingest.New(conn, client, logger, cfg.RankedSince), cfg.Tournament, cfg.Auth.PublicURL)
}

// collector returns one Riot ingest run that holds the collector lock. The
// app rate limits apply per key while each process counts only its own
// requests, so serve's runs and server ingest must never overlap.
func collector(cfg config.Config, conn *sql.DB, client *riot.Client, tourney *tournament.Service,
	logger *slog.Logger) func(context.Context) error {
	in := ingest.New(conn, client, logger, cfg.RankedSince)
	return func(ctx context.Context) error {
		unlock, err := db.Lock(ctx, cfg.DatabasePath+ingestLockSuffix)
		if errors.Is(err, db.ErrLocked) {
			return errors.New("ingest: another collector is running (serve or server ingest)")
		}
		if err != nil {
			return err
		}
		defer unlock()
		ingestErr := in.Run(ctx)
		// Tournament codes' games no callback reported.
		attached, pollErr := tourney.Poll(ctx)
		if attached > 0 {
			logger.Info("tournament codes polled", "attached", attached)
		}
		// Derive what the run stored for player cards, so card requests need not.
		_, syncErr := cards.Sync(ctx, conn)
		return errors.Join(ingestErr, pollErr, syncErr)
	}
}

func serve(ctx context.Context, cfg config.Config, conn *sql.DB, logger *slog.Logger) error {
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer wg.Wait() // after cancel: the database closes once the background jobs stop
	defer cancel()
	// Games stored before this start that player cards still lack: all of
	// them on a new database or after a card formula change.
	wg.Go(func() {
		if _, err := cards.Sync(ctx, conn); err != nil && ctx.Err() == nil {
			logger.Error("card sync failed", "err", err)
		}
	})
	// One client for collection and the API's Riot checks (claims, free
	// agents), so both count against the same app rate limits. nil: no key.
	var client *riot.Client
	if cfg.RiotAPIKey != "" {
		client = riot.New(cfg.RiotAPIKey)
	}
	tourney := tournaments(cfg, conn, client, logger)
	switch {
	case client == nil:
		logger.Info("riot collection off: RIOT_API is not set")
	case cfg.IngestInterval == 0:
		logger.Info("riot collection off: INGEST_INTERVAL is 0")
	default:
		logger.Info("riot collection on", "every", cfg.IngestInterval, "since", cfg.RankedSince.Format(time.DateOnly))
		collect := collector(cfg, conn, client, tourney, logger)
		wg.Go(func() { every(ctx, "ingest", collect, cfg.IngestInterval, ingest.Woken(), logger) })
	}
	logger.Info("tournament codes", "mode", tourney.Mode())
	if tourney.Mode() == riot.TournamentReal {
		// Riot's match data can lag its callback: a callback opens a watch
		// that this checks every minute.
		wg.Go(func() {
			every(ctx, "tournament watch", func(ctx context.Context) error {
				_, err := tourney.Watch(ctx)
				return err
			}, tournament.WatchInterval, nil, logger)
		})
	}
	tavern := bets.New(conn, bets.DefaultRules())
	tavern.Strength = func(ctx context.Context) (map[int64]float64, error) {
		st, err := cards.TeamStrengths(ctx, conn)
		if err != nil {
			logger.Warn("team strengths for the odds", "err", err) // the odds fall back to even
		} else {
			logger.Info("team strengths for the odds", "teams", len(st))
		}
		return st, err
	}
	wg.Go(func() {
		every(ctx, "bets sync", func(ctx context.Context) error {
			if err := tavern.Sync(ctx, time.Now()); !errors.Is(err, league.ErrNoSeason) {
				return err
			}
			return nil // nothing to bet on before a season is seeded
		}, betsSyncInterval, nil, logger)
	})

	if cfg.Auth.ClientID == "" {
		logger.Info("discord sign-in off: DISCORD_CLIENT_ID is not set")
	} else {
		logger.Info("discord sign-in on", "public_url", cfg.Auth.PublicURL, "admins", len(cfg.Auth.Admins))
	}

	var hub *arena.Hub
	var rtc *api.ArenaRTC
	if cfg.ArenaRooms > 0 {
		hub = arena.NewHub(ctx, tavern, bets.DefaultRules().Arena, cfg.ArenaRooms, logger)
		logger.Info("arena on", "rooms", cfg.ArenaRooms)
		if cfg.ArenaUDPPort != 0 {
			var err error
			if rtc, err = api.NewArenaRTC(cfg.ArenaUDPPort, cfg.ArenaPublicIP, logger); err != nil {
				return err
			}
			logger.Info("arena fast lane on", "udp", cfg.ArenaUDPPort, "public_ip", cfg.ArenaPublicIP)
		}
	}
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.New(conn, logger, cfg.Auth, client, cfg.RankedSince, tourney, hub, rtc, tavern),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	logger.Info("listening", "addr", cfg.HTTPAddr)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	return srv.Shutdown(shutdown)
}

// betsSyncInterval is how late a betting window may close or a fine land.
const betsSyncInterval = time.Minute

// every calls job now and then interval after each call returns, so runs
// never overlap, until ctx is done. A failed run is logged as "<name>
// failed"; the next one retries.
// every runs job now and then every interval, or sooner when wake signals
// (nil: never) — the collector runs ahead of its interval once an approval
// or a refresh leaves matches to fetch (ingest.Kick).
func every(ctx context.Context, name string, job func(context.Context) error, interval time.Duration, wake <-chan struct{}, logger *slog.Logger) {
	for {
		if err := job(ctx); err != nil && ctx.Err() == nil {
			logger.Error(name+" failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		case <-wake:
			logger.Info(name + " woken early")
		}
	}
}

func seed(ctx context.Context, conn *sql.DB, args []string, logger *slog.Logger) error {
	flags := flag.NewFlagSet("seed", flag.ContinueOnError)
	replace := flags.Bool("replace", false, "delete an existing season with the same slug first, results included")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return errors.New(usage)
	}
	file, err := league.ReadSeedFile(flags.Arg(0))
	if err != nil {
		return err
	}
	if err := file.Apply(ctx, conn, *replace); err != nil {
		return err
	}
	logger.Info("seeded", "season", file.Slug)
	return nil
}
