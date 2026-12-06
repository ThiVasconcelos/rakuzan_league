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

// Team images (docs/league_rules.md, Team images): an admin uploads a
// team's image, which the tags show (design-manual → Team logo). The admin
// panel sends a 256×256 PNG; the server takes any PNG within the limits.

// The largest team image the server takes: bytes uploaded, pixels a side.
const (
	MaxLogoBytes = 512 << 10
	MaxLogoSide  = 512
)

var (
	ErrInvalidLogo = errors.New("league: team image is not a PNG of at most 512 KB and 512×512")
	ErrNoLogo      = errors.New("league: team has no image")
)

// SetTeamLogo keeps data, a PNG, as the image of teamID, a team of the
// current season, in place of its last one, and returns the image's version.
// What it keeps is data re-encoded: the pixels and nothing else the file
// carried.
func SetTeamLogo(ctx context.Context, db *sql.DB, teamID int64, data []byte) (string, error) {
	clean, err := reencodeLogo(data)
	if err != nil {
		return "", err
	}
	if _, err := SeasonTeam(ctx, db, teamID); err != nil {
		return "", err
	}
	sum := sha256.Sum256(clean)
	version := hex.EncodeToString(sum[:8])
	if _, err := db.ExecContext(ctx, `
		INSERT INTO team_logos (team_id, png, version) VALUES (?, ?, ?)
		ON CONFLICT (team_id) DO UPDATE SET png = excluded.png, version = excluded.version`,
		teamID, clean, version); err != nil {
		return "", fmt.Errorf("save image of team %d: %w", teamID, err)
	}
	return version, nil
}

// RemoveTeamLogo removes the image of teamID, a team of the current season;
// a team without one is left as it is.
func RemoveTeamLogo(ctx context.Context, db *sql.DB, teamID int64) error {
	if _, err := SeasonTeam(ctx, db, teamID); err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM team_logos WHERE team_id = ?`, teamID); err != nil {
		return fmt.Errorf("remove image of team %d: %w", teamID, err)
	}
	return nil
}

// TeamLogo returns a team's image and its version, or ErrNoLogo.
func TeamLogo(ctx context.Context, db *sql.DB, teamID int64) (data []byte, version string, err error) {
	err = db.QueryRowContext(ctx, `SELECT png, version FROM team_logos WHERE team_id = ?`, teamID).Scan(&data, &version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNoLogo
	}
	if err != nil {
		return nil, "", fmt.Errorf("load image of team %d: %w", teamID, err)
	}
	return data, version, nil
}

// TeamLogoURL is where the API serves a team's image at version (GET
// /api/teams/{id}/logo, cached for good: a new image is a new URL); nil
// without an image (an empty version).
func TeamLogoURL(teamID int64, version string) *string {
	if version == "" {
		return nil
	}
	u := "/api/teams/" + strconv.FormatInt(teamID, 10) + "/logo?v=" + version
	return &u
}

// reencodeLogo decodes an uploaded image — ErrInvalidLogo unless it is a
// whole PNG within the limits — and encodes its pixels again.
func reencodeLogo(data []byte) ([]byte, error) {
	if len(data) > MaxLogoBytes {
		return nil, ErrInvalidLogo
	}
	// The header first: a small file must not make the decoder allocate a
	// huge image.
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxLogoSide || cfg.Height > MaxLogoSide {
		return nil, ErrInvalidLogo
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrInvalidLogo
	}
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, img); err != nil {
		return nil, fmt.Errorf("encode team image: %w", err)
	}
	return out.Bytes(), nil
}
