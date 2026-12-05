// Types of team-color.js, for the app: `import '…/design-manual/team-color.js'`
// once, then read the global.

export interface TeamColorCheck {
  foreground: string // the tag's text color, #rrggbb
  tagText: number // contrast of the tag text on the color
  page: number // contrast of the color on the page background
  ok: boolean // both meet their minimum
}

declare global {
  var teamColor: {
    MIN_TAG_TEXT: number
    MIN_PAGE: number
    contrast(a: string, b: string): number
    foreground(color: string): string
    check(color: string): TeamColorCheck
  }
}
