package league_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"testing"

	"github.com/ThiVasconcelos/rakuzan_league/internal/league"
)

// encodePNG encodes img as a PNG.
func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// filled is a w×h image of one color.
func filled(w, h int, c color.Color) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	return img
}

// noise is a w×h image of random pixels: it barely compresses.
func noise(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewPCG(1, 2))
	for i := range img.Pix {
		img.Pix[i] = byte(r.Uint32())
	}
	return img
}

// withText inserts a tEXt chunk right after a PNG's IHDR.
func withText(data []byte, text string) []byte {
	const ihdrEnd = 8 + 4 + 4 + 13 + 4 // signature, then IHDR's length, type, data and CRC
	body := append([]byte("tEXt"), text...)
	chunk := binary.BigEndian.AppendUint32(nil, uint32(len(body)-4))
	chunk = append(chunk, body...)
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE(body))
	return append(append(append([]byte{}, data[:ihdrEnd]...), chunk...), data[ihdrEnd:]...)
}

func TestSetTeamLogo(t *testing.T) {
	red := color.NRGBA{R: 200, A: 255}
	logo := encodePNG(t, filled(256, 256, red))
	paletted := image.NewPaletted(image.Rect(0, 0, 64, 64), color.Palette{color.Black, color.White})
	tests := []struct {
		name string
		data []byte
		ok   bool
	}{
		{"the panel's 256×256", logo, true},
		{"one pixel", encodePNG(t, filled(1, 1, red)), true},
		{"512×512, the largest side", encodePNG(t, filled(512, 512, red)), true},
		{"not square", encodePNG(t, filled(300, 120, red)), true},
		{"paletted", encodePNG(t, paletted), true},
		{"grayscale", encodePNG(t, image.NewGray(image.Rect(0, 0, 32, 32))), true},
		{"with a text chunk", withText(logo, "Comment\x00hello"), true},
		{"empty", nil, false},
		{"not an image", []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"), false},
		{"a JPEG", []byte{0xff, 0xd8, 0xff, 0xe0, 0, 0x10, 'J', 'F', 'I', 'F', 0}, false},
		{"the PNG signature alone", logo[:8], false},
		{"cut short", logo[:len(logo)/2], false},
		{"513 wide", encodePNG(t, filled(513, 1, red)), false},
		{"513 high", encodePNG(t, filled(1, 513, red)), false},
		{"over 512 KB", encodePNG(t, noise(512, 512)), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := seeded(t)
			version, err := league.SetTeamLogo(t.Context(), conn, gen, tt.data)
			if !tt.ok {
				if !errors.Is(err, league.ErrInvalidLogo) {
					t.Fatalf("SetTeamLogo = %q, %v; want ErrInvalidLogo", version, err)
				}
				if _, _, err := league.TeamLogo(t.Context(), conn, gen); !errors.Is(err, league.ErrNoLogo) {
					t.Errorf("a refused image was kept: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			kept, got, err := league.TeamLogo(t.Context(), conn, gen)
			if err != nil || got != version || len(version) != 16 {
				t.Fatalf("TeamLogo = version %q, %v; want %q (16 hex digits)", got, err, version)
			}
			want, err := png.Decode(bytes.NewReader(tt.data))
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(kept))
			if err != nil {
				t.Fatalf("the kept image does not decode: %v", err)
			}
			if img.Bounds() != want.Bounds() || !sameColor(img.At(0, 0), want.At(0, 0)) {
				t.Errorf("kept %v with %v at 0,0; want %v with %v", img.Bounds(), img.At(0, 0), want.Bounds(), want.At(0, 0))
			}
			if bytes.Contains(kept, []byte("tEXt")) {
				t.Error("the kept image carries the upload's text chunk")
			}
		})
	}
}

func sameColor(a, b color.Color) bool {
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func TestTeamLogoLifecycle(t *testing.T) {
	ctx := t.Context()
	conn := seeded(t)
	logoOf := func(teamID int64) string {
		t.Helper()
		s, err := league.LoadCurrentSeason(ctx, conn)
		if err != nil {
			t.Fatal(err)
		}
		for _, team := range s.Teams {
			if team.ID == teamID {
				return team.LogoVersion
			}
		}
		t.Fatalf("team %d is not in the season", teamID)
		return ""
	}

	first, err := league.SetTeamLogo(ctx, conn, gen, encodePNG(t, filled(8, 8, color.NRGBA{R: 255, A: 255})))
	if err != nil {
		t.Fatal(err)
	}
	if got := logoOf(gen); got != first {
		t.Errorf("season's GEN logo = %q, want %q", got, first)
	}
	if got := logoOf(jdg); got != "" {
		t.Errorf("JDG has logo %q, never uploaded", got)
	}

	// A new image replaces the last one, under a new version.
	second, err := league.SetTeamLogo(ctx, conn, gen, encodePNG(t, filled(8, 8, color.NRGBA{B: 255, A: 255})))
	if err != nil {
		t.Fatal(err)
	}
	if second == first || logoOf(gen) != second {
		t.Errorf("after a new upload: versions %q then %q, season has %q", first, second, logoOf(gen))
	}

	if err := league.RemoveTeamLogo(ctx, conn, gen); err != nil {
		t.Fatal(err)
	}
	if got := logoOf(gen); got != "" {
		t.Errorf("after removing: logo %q", got)
	}
	if _, _, err := league.TeamLogo(ctx, conn, gen); !errors.Is(err, league.ErrNoLogo) {
		t.Errorf("TeamLogo after removing = %v, want ErrNoLogo", err)
	}
	// Removing again leaves the team as it is.
	if err := league.RemoveTeamLogo(ctx, conn, gen); err != nil {
		t.Errorf("removing an image already gone = %v", err)
	}

	// Only the current season's teams.
	if _, err := league.SetTeamLogo(ctx, conn, 99, encodePNG(t, filled(1, 1, color.White))); !errors.Is(err, league.ErrTeamNotFound) {
		t.Errorf("SetTeamLogo on team 99 = %v, want ErrTeamNotFound", err)
	}
	if err := league.RemoveTeamLogo(ctx, conn, 99); !errors.Is(err, league.ErrTeamNotFound) {
		t.Errorf("RemoveTeamLogo on team 99 = %v, want ErrTeamNotFound", err)
	}

	// The image goes with its team when the seed replaces the season.
	if _, err := league.SetTeamLogo(ctx, conn, mdp, encodePNG(t, filled(1, 1, color.White))); err != nil {
		t.Fatal(err)
	}
	seed, err := league.ReadSeedFile(seedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := seed.Apply(ctx, conn, true); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM team_logos`).Scan(&n); err != nil || n != 0 {
		t.Errorf("%d images left after replacing the season (%v)", n, err)
	}
}
