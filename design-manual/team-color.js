// Team color rule (README.md → Team colors): the tag's text color and the
// check a team color must pass. One copy for the browser: the manual's
// checker and the app's forms both run this. A classic script that sets the
// global `teamColor`, so the manual still opens from file://; the app imports
// it for that effect (types: team-color.d.ts). The server applies the same
// rule in internal/league/color.go.
(() => {
  // Tag text on the team color, and the team color on the page.
  const MIN_TAG_TEXT = 4.5;
  const MIN_PAGE = 3;
  const LIGHT = "#ffffff";

  // WCAG 2.x relative luminance of a #rrggbb color.
  const luminance = (hex) => {
    const n = Number.parseInt(hex.slice(1), 16);
    const linear = [n >> 16, (n >> 8) & 255, n & 255].map((v) => {
      const c = v / 255;
      return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2];
  };

  // Contrast ratio of two #rrggbb colors, 1 to 21.
  const contrast = (a, b) => {
    const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
  };

  // --color-bg, read from tokens.css: both pages load it.
  const page = () => getComputedStyle(document.documentElement).getPropertyValue("--color-bg").trim();

  // Tag text is whichever of white / page background reads better on the color.
  const foreground = (color) => {
    const dark = page();
    return contrast(LIGHT, color) >= contrast(dark, color) ? LIGHT : dark;
  };

  // The check, with both ratios so a page can say which one fails.
  const check = (color) => {
    const fg = foreground(color);
    const tagText = contrast(fg, color);
    const onPage = contrast(color, page());
    return { foreground: fg, tagText, page: onPage, ok: tagText >= MIN_TAG_TEXT && onPage >= MIN_PAGE };
  };

  globalThis.teamColor = { MIN_TAG_TEXT, MIN_PAGE, contrast, foreground, check };
})();
