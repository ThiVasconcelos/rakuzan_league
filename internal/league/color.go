package league

import (
	"fmt"
	"math"
	"strconv"
)

// Team color rule — design-manual/README.md, "Team colors".
const (
	// pageBackground mirrors --color-bg in design-manual/tokens.css.
	pageBackground = "#0c0c0e"
	lightText      = "#ffffff"

	minTagTextContrast = 4.5
	minPageContrast    = 3.0
)

// TagTextColor is the text color for a team tag: white or the page
// background, whichever contrasts more with the team color.
func TagTextColor(teamColor string) (string, error) {
	c, err := luminance(teamColor)
	if err != nil {
		return "", err
	}
	light, _ := luminance(lightText)
	dark, _ := luminance(pageBackground)
	if contrast(light, c) >= contrast(dark, c) {
		return lightText, nil
	}
	return pageBackground, nil
}

// ValidateTeamColor rejects a color whose tag text would be unreadable or
// that disappears against the page.
func ValidateTeamColor(teamColor string) error {
	text, err := TagTextColor(teamColor)
	if err != nil {
		return err
	}
	c, _ := luminance(teamColor)
	t, _ := luminance(text)
	bg, _ := luminance(pageBackground)
	if r := contrast(t, c); r < minTagTextContrast {
		return fmt.Errorf("team color %s: tag text contrast %.2f below %.1f", teamColor, r, minTagTextContrast)
	}
	if r := contrast(c, bg); r < minPageContrast {
		return fmt.Errorf("team color %s: page contrast %.2f below %.1f", teamColor, r, minPageContrast)
	}
	return nil
}

// luminance is the WCAG 2.x relative luminance of a #rrggbb color.
func luminance(hex string) (float64, error) {
	if len(hex) != 7 || hex[0] != '#' {
		return 0, fmt.Errorf("color %q: want #rrggbb", hex)
	}
	n, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return 0, fmt.Errorf("color %q: want #rrggbb", hex)
	}
	channel := func(v uint64) float64 {
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(n>>16) + 0.7152*channel(n>>8&0xff) + 0.0722*channel(n&0xff), nil
}

func contrast(a, b float64) float64 {
	return (max(a, b) + 0.05) / (min(a, b) + 0.05)
}
