package league

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"image/png"
	"strconv"
)

// Card images (docs/league_rules.md, Card images; asked by the admins
// through the user, 2026-12-06): an admin uploads a player's image, which
// the player's card shows in place of the main champion's art
// (design-manual → Card image). The admin panel sends a 640×480 PNG; the
// server takes any PNG within the limits.

// The largest card image the server takes: bytes uploaded, pixels a side.
const (
	MaxImageBytes  = 1 << 20
	MaxImageWidth  = 1024
	MaxImageHeight = 768
)

var (
	ErrInvalidImage = errors.New("league: card image is not a PNG of at most 1 MB and 1024×768")
	ErrNoImage      = errors.New("league: player has no card image")
)

// SetPlayerImage keeps data, a PNG, as the card image of playerID, in place
// of its last one, and returns the image's version. What it keeps is data
// re-encoded: the pixels and nothing else the file carried.
func SetPlayerImage(ctx context.Context, db *sql.DB, playerID int64, data []byte) (string, error) {
	clean, err := reencodePNG(data, MaxImageBytes, MaxImageWidth, MaxImageHeight, ErrInvalidImage)
	if err != nil {
		return "", err
	}
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM players WHERE id = ?)`, playerID).Scan(&exists); err != nil {
		return "", err
	}
	if !exists {
		return "", ErrPlayerNotFound
	}
	sum := sha256.Sum256(clean)
	version := hex.EncodeToString(sum[:8])
	if _, err := db.ExecContext(ctx, `
		INSERT INTO player_images (player_id, png, version) VALUES (?, ?, ?)
		ON CONFLICT (player_id) DO UPDATE SET png = excluded.png, version = excluded.version`,
		playerID, clean, version); err != nil {
		return "", fmt.Errorf("save image of player %d: %w", playerID, err)
	}
	return version, nil
}

// RemovePlayerImage removes the card image of playerID; a player without
// one is left as it is.
func RemovePlayerImage(ctx context.Context, db *sql.DB, playerID int64) error {
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM players WHERE id = ?)`, playerID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrPlayerNotFound
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM player_images WHERE player_id = ?`, playerID); err != nil {
		return fmt.Errorf("remove image of player %d: %w", playerID, err)
	}
	return nil
}

// PlayerImage returns a player's card image and its version, or ErrNoImage.
func PlayerImage(ctx context.Context, db *sql.DB, playerID int64) (data []byte, version string, err error) {
	err = db.QueryRowContext(ctx, `SELECT png, version FROM player_images WHERE player_id = ?`, playerID).Scan(&data, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNoImage
	}
	if err != nil {
		return nil, "", fmt.Errorf("load image of player %d: %w", playerID, err)
	}
	return data, version, nil
}

// PlayerImageURL is where the API serves a player's card image at version
// (GET /api/players/{id}/image, cached for good: a new image is a new
// URL); nil without an image (an empty version).
func PlayerImageURL(playerID int64, version string) *string {
	if version == "" {
		return nil
	}
	u := "/api/players/" + strconv.FormatInt(playerID, 10) + "/image?v=" + version
	return &u
}

// PlayerImageVersions returns the version of every player's card image, by
// player id.
func PlayerImageVersions(ctx context.Context, db *sql.DB) (map[int64]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT player_id, version FROM player_images`)
	if err != nil {
		return nil, fmt.Errorf("load card image versions: %w", err)
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var (
			id      int64
			version string
		)
		if err := rows.Scan(&id, &version); err != nil {
			return nil, err
		}
		out[id] = version
	}
	return out, rows.Err()
}

// reencodePNG decodes an uploaded image — invalid unless it is a whole PNG
// within maxBytes and maxWidth × maxHeight — and encodes its pixels again.
func reencodePNG(data []byte, maxBytes, maxWidth, maxHeight int, invalid error) ([]byte, error) {
	if len(data) > maxBytes {
		return nil, invalid
	}
	// The header first: a small file must not make the decoder allocate a
	// huge image.
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxWidth || cfg.Height > maxHeight {
		return nil, invalid
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, invalid
	}
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, img); err != nil {
		return nil, fmt.Errorf("encode image: %w", err)
	}
	return out.Bytes(), nil
}

// ErrPlayerNotFound means no player has that id.
var ErrPlayerNotFound = errors.New("league: player not found")

// PlayerImageVersion returns the version of a player's card image, "" without one.
func PlayerImageVersion(ctx context.Context, db *sql.DB, playerID int64) (string, error) {
	var version string
	err := db.QueryRowContext(ctx, `SELECT version FROM player_images WHERE player_id = ?`, playerID).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return version, err
}
