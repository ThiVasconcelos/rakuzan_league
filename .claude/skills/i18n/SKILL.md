---
name: i18n
description: Add or change UI strings with pt-BR/en parity across the i18next namespaces, plurals, typed keys, and verify parity with the bundled script. Use when adding user-facing text or mapping a new API error code.
---

# Locale keys

Files: `web/src/locales/pt-BR.json` + `en.json` (default namespace) and
`<ns>.pt-BR.json` + `<ns>.en.json` for `admin`, `auth`, `join`, `mvp`,
`players`, `tavern`. pt-BR is the source: keys are typed against it, so a
missing en key fails `tsc`, but a missing pt-BR key would not — the script
below catches both.

## Steps

1. Pick the namespace of the area; nest keys by component
   (`roster.refresh.button`). Shared words (`cancel`, `state.retry`) live
   once in the default namespace — search before adding.
2. Write pt-BR first, then en with the same key and the same `{{vars}}`.
   Plurals: `_one` / `_other` and `_zero` in pt-BR (CLDR says 0 is "one").
   Proper nouns (team names, nicks, "Nota Rakuzan", "Golden Krakens") are
   data or stay as-is in both.
3. API error codes map to `errors.<code>` sentences in the area namespace;
   never show a raw code.
4. Run the parity check:

       node .claude/skills/i18n/scripts/check-parity.mjs

   It lists keys missing on either side and `{{vars}}` that differ, per
   namespace, and exits non-zero on any difference.
5. `npx tsc -b` (typed keys) and the area's e2e, which asserts pt-BR text as
   the user sees it.

## Style

- pt-BR: informal but clear, no slang in system messages; en: plain.
- The tooltips of card numbers are written from docs/riot_data.md so a
  formula change updates its tip in the same commit.
