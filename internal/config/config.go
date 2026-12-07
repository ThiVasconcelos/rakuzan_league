// Package config reads the server configuration from the environment.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ThiVasconcelos/rakuzan_league/internal/auth"
	"github.com/ThiVasconcelos/rakuzan_league/internal/riot"
)

type Config struct {
	HTTPAddr       string
	DatabasePath   string
	RiotAPIKey     string              // empty: no Riot data collection; never log it
	RankedSince    time.Time           // ranked games are collected from this instant on
	IngestInterval time.Duration       // between serve's Riot collection passes; 0: none
	Tournament     riot.TournamentMode // tournament codes; off without RiotAPIKey too
	Auth           auth.Config         // Discord sign-in; off without a client ID
	ArenaRooms     int                 // Gnar Fu rooms at once; 0 turns the arena off
	ArenaUDPPort   int                 // the match's WebRTC lane listens here; 0: WebSocket only
	ArenaPublicIP  string              // the address the lane is reached at behind NAT; empty: the interfaces' own
}

// Load reads .env when present — without overriding variables already set —
// and builds the config. Every variable is documented in .env.example.
func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return Config{}, err
	}
	since := getenv("RANKED_SINCE", "2026-01-01")
	rankedSince, err := time.ParseInLocation(time.DateOnly, since, loc)
	if err != nil {
		return Config{}, fmt.Errorf("RANKED_SINCE %q: want YYYY-MM-DD", since)
	}
	interval, err := time.ParseDuration(getenv("INGEST_INTERVAL", "6h"))
	if err != nil {
		return Config{}, fmt.Errorf("INGEST_INTERVAL: %w", err)
	}
	if interval < 0 {
		return Config{}, fmt.Errorf("INGEST_INTERVAL %v: must not be negative", interval)
	}
	tournament, err := riot.ParseTournamentMode(os.Getenv("RIOT_TOURNAMENT"))
	if err != nil {
		return Config{}, fmt.Errorf("RIOT_TOURNAMENT: %w", err)
	}
	signIn, err := loadAuth()
	if err != nil {
		return Config{}, err
	}
	rooms, err := strconv.Atoi(getenv("ARENA_ROOMS", "10"))
	if err != nil || rooms < 0 {
		return Config{}, fmt.Errorf("ARENA_ROOMS %q: want a whole number", getenv("ARENA_ROOMS", "10"))
	}
	udpPort, err := strconv.Atoi(getenv("ARENA_UDP_PORT", "0"))
	if err != nil || udpPort < 0 || udpPort > 65535 {
		return Config{}, fmt.Errorf("ARENA_UDP_PORT %q: want a port number, 0 for none", getenv("ARENA_UDP_PORT", "0"))
	}
	return Config{
		HTTPAddr:       getenv("HTTP_ADDR", "127.0.0.1:8080"),
		DatabasePath:   getenv("DATABASE_PATH", "data/league.db"),
		RiotAPIKey:     os.Getenv("RIOT_API"),
		RankedSince:    rankedSince,
		IngestInterval: interval,
		Tournament:     tournament,
		Auth:           signIn,
		ArenaRooms:     rooms,
		ArenaUDPPort:   udpPort,
		ArenaPublicIP:  os.Getenv("ARENA_PUBLIC_IP"),
	}, nil
}

func loadAuth() (auth.Config, error) {
	cfg := auth.Config{
		ClientID:     os.Getenv("DISCORD_CLIENT_ID"),
		ClientSecret: os.Getenv("DISCORD_CLIENT_SECRET"),
		PublicURL:    strings.TrimSuffix(getenv("PUBLIC_URL", "http://localhost:5173"), "/"),
	}
	if cfg.ClientID != "" && cfg.ClientSecret == "" {
		return auth.Config{}, errors.New("DISCORD_CLIENT_SECRET is required with DISCORD_CLIENT_ID")
	}
	u, err := url.Parse(cfg.PublicURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" ||
		u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return auth.Config{}, fmt.Errorf("PUBLIC_URL %q: want an origin like https://rakuzanleague.site", cfg.PublicURL)
	}
	// Lowercase, as browsers send it in Origin; "https://" then makes cookies Secure.
	cfg.PublicURL = u.Scheme + "://" + strings.ToLower(u.Host)
	for id := range strings.SplitSeq(os.Getenv("ADMIN_DISCORD_IDS"), ",") {
		if id = strings.TrimSpace(id); id == "" {
			continue
		}
		if _, err := strconv.ParseUint(id, 10, 64); err != nil {
			return auth.Config{}, fmt.Errorf("ADMIN_DISCORD_IDS: %q is not a Discord user ID", id)
		}
		cfg.Admins = append(cfg.Admins, id)
	}
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// loadDotEnv sets KEY=VALUE lines from path. Blank lines and # comments are skipped.
func loadDotEnv(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	n := 0
	for line := range strings.Lines(string(data)) {
		n++
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			// The line itself is not echoed: it may hold a secret.
			return fmt.Errorf("%s:%d: expected KEY=VALUE", path, n)
		}
		key = strings.TrimSpace(key)
		if _, set := os.LookupEnv(key); !set {
			os.Setenv(key, strings.TrimSpace(value))
		}
	}
	return nil
}
