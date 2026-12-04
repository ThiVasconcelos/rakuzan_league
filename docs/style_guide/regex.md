# Regex

For hard rules see [CLAUDE.md](../../CLAUDE.md).

---

## 1. Regex is the last option, not the first

Before writing a pattern, check whether the standard library already
solves it. A native call is faster (Go's `regexp` is slow next to
`strings`), readable, and cannot be wrong about edge cases you did not
think of.

| Goal | Bad (regex) | Good |
|---|---|---|
| Prefix / suffix | `regexp.MustCompile("^https")` | `strings.HasPrefix(u, "https")` |
| Substring | `regexp.MustCompile("admin")` | `strings.Contains(role, "admin")` |
| Fixed replacement | `re.ReplaceAllString(s, "ok")` | `strings.ReplaceAll(s, "erro", "ok")` |
| Split on a separator | `re.Split(s, -1)` | `strings.Split(s, ",")` / `strings.Fields(s)` |
| Split once (e.g. Riot ID `Name#TAG`) | `^(.+)#(.+)$` | `strings.Cut(id, "#")` |
| Strip whitespace | `^\s+\|\s+$` | `strings.TrimSpace(s)` |
| Parse a number | `^\d+$` then `Atoi` | `strconv.Atoi(s)` / `strconv.ParseUint` |
| Parse a date | `(\d{2})/(\d{2})/(\d{4})` | `time.Parse("02/01/2006", s)` |
| Parse a URL | pattern with 5 groups | `url.Parse(u)` |
| Validate a UUID | `[0-9a-f-]{36}` | `uuid.Parse(s)` |
| Validate an IP | any pattern | `netip.ParseAddr(s)` |
| Validate an e-mail | any pattern | `mail.ParseAddress(s)` |
| Parse JSON | any pattern | `encoding/json` |
| Parse HTML/XML **structure** | any pattern | `golang.org/x/net/html` / `encoding/xml` |
| Parse CSV | any pattern | `encoding/csv` |

**Nesting is the hard line.** If the text can contain something *inside*
something of the same kind — nested tags, nested parentheses, quoted
delimiters — regex is mathematically the wrong tool. Use a parser.

Pulling one **flat token** out of a blob is not parsing, and stays fine:

```go
// Good — one flat token out of an inline JS blob. No structure walked.
var reLSD = regexp.MustCompile(`\["LSD",\[\],\{"token":"([^"]+)"\}`)

// Bad — walking nested structure
regexp.MustCompile(`<div.*?>(.*?)</div>`) // breaks on any nested <div>
```

---

## 2. Two engines — they are not the same

| | Go `regexp` (backend) | JS `RegExp` (frontend) |
|---|---|---|
| Engine | RE2, automaton | backtracking |
| Worst case | **linear**, always | **exponential** (ReDoS) |
| Lookahead / lookbehind | **no** | yes |
| Backreferences (`\1`) | **no** | yes |
| Named groups | `(?P<x>…)` or `(?<x>…)` | `(?<x>…)` |
| Verbose / free-spacing mode | **no** (`(?x)` unsupported) | no |
| `$` without `m` flag | end of text only (like `\z`) | end of text only |
| `\d`, `\w`, `\b` | ASCII only | ASCII only (Unicode with `u`/`v` + `\p{…}`) |

If a Go pattern seems to need lookaround or a backreference, that is the
signal to restructure — match a simpler shape, then check the rest in
plain code.

---

## 3. Mandatory form

Every regex that survives review must be:

1. **A raw string literal** — backticks, always. No `"\\d"`.
2. **Compiled once at package level** with `regexp.MustCompile`, named
   `reXxx` (unexported). Never compiled inside a function or a loop.
3. **Anchored with `^…$`** when validating a whole string —
   `MatchString` and `Find*` are unanchored and will accept
   `"junk 123 junk"` for `\d+`.
4. **Named groups** (`(?P<day>…)`), read with `re.SubexpIndex("day")` —
   never `m[2]`.
5. **Commented** — one line above saying what it accepts, with examples.
   Go has no verbose mode: over ~40 chars, split the pattern into
   concatenated pieces with a comment per piece.

```go
// Day range in one month: "01-04/03/2026", "1-4/3/26", "01-04/03".
var reDayRange = regexp.MustCompile(
	`^(?P<from>\d{1,2})-(?P<to>\d{1,2})` + // 01-04
		`/(?P<month>\d{1,2})` + // /03
		`(?:/(?P<year>\d{2,4}))?$`, // /2026, optional
)

func parseDayRange(s string) (from, to, month, year string, ok bool) {
	m := reDayRange.FindStringSubmatch(s)
	if m == nil {
		return "", "", "", "", false
	}
	return m[reDayRange.SubexpIndex("from")],
		m[reDayRange.SubexpIndex("to")],
		m[reDayRange.SubexpIndex("month")],
		m[reDayRange.SubexpIndex("year")],
		true
}
```

### Unicode

`\d`, `\w` and `\b` match ASCII only. Player nicks and team names have
accents (`Bulhões`): use `\p{L}` for letters and `\p{N}` for digits.

---

## 4. Performance and ReDoS

**Backend (Go):** RE2 guarantees linear time, so ReDoS cannot happen.
Cost still grows with input — cap untrusted text before matching
(`s[:min(len(s), 10_000)]`), and keep patterns unambiguous for the next
reader.

**Frontend (JS/TS):** the engine backtracks. The risk is **ambiguity**,
not length. A 120-char pattern where every character has exactly one way
to match is safe; a 12-char ambiguous one can freeze the tab.

Forbidden — a quantifier inside a quantifier over an overlapping set:

```js
/(a+)+$/        // classic
/(\w+\s*)+$/    // \w and \s* can both consume the boundary
/(.*,)*$/
/(a|aa)*$/      // branches overlap — "aaaa" splits many ways
```

Safe — alternation of **distinct** branches, or nesting with no overlap:

```js
/^https:\/\/(www\.)?op\.gg\/(summoners|multisearch)\/[\w.-]+/
/(?:\d{2,4})?$/
```

Practical defences, both sides:

- **`[^x]+` instead of `.+`** when you know the terminator. `[^"]+` inside
  `"…"` is unambiguous; `.+?` still backtracks in JS. *Lazy quantifiers
  are not a ReDoS fix* — `(a+?)+?` is exactly as catastrophic as `(a+)+`.
  Laziness changes **which** match wins, never the cost of failing.
- **Cap the input** before matching untrusted text.

---

## 5. Tests

Any regex that encodes a business rule gets a table-driven test — at
minimum 5 accepted and 5 rejected, including the near-misses that
motivated the pattern.

```go
func TestReDayRange(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"01-04/03/2026", true},
		{"1-4/3/26", true},
		{"01-04/03", true},
		{"10-15/12/2026", true},
		{"1-31/1", true},
		{"01/04/2026", false},     // single date, not a range
		{"01-04/03/2026 ", false}, // trailing space
		{"01-04/03/20261", false}, // year too long
		{"01-04", false},          // no month
		{"x01-04/03", false},      // leading junk
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			if got := reDayRange.MatchString(tt.in); got != tt.want {
				t.Errorf("MatchString(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}
```

Never a regex101 link in a comment — it rots and cannot be run in CI.
The test table *is* the documentation.

---

## 6. Review workflow

When asked to write, review, or refactor a regex:

1. Check section 1 — is there a stdlib call or a parser that does this?
   If yes, deliver that instead and say in one line why.
2. Frontend pattern? Check section 4 — ambiguous quantifier? Rewrite it
   before showing it.
3. If regex is the right answer, deliver it in the section 3 form, with
   the section 5 test table, and state in one line what it rejects.
4. Never refactor a working pattern only because it looks dense. Density
   is not a defect; ambiguity and undocumented intent are.
