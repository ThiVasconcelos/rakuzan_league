// Compares pt-BR and en locale files of every namespace: keys that exist on
// one side only, and {{vars}} that differ for the same key. Exits 1 on any
// difference. Run from the repo root: node .claude/skills/i18n/scripts/check-parity.mjs
import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const dir = join(process.cwd(), 'web', 'src', 'locales')
const files = readdirSync(dir).filter((f) => f.endsWith('.json'))
const namespaces = new Map()
for (const f of files) {
  const m = f.match(/^(?:(.+)\.)?(pt-BR|en)\.json$/)
  if (!m) continue
  const ns = m[1] ?? 'translation'
  if (!namespaces.has(ns)) namespaces.set(ns, {})
  namespaces.get(ns)[m[2]] = JSON.parse(readFileSync(join(dir, f), 'utf8'))
}

const flatten = (obj, prefix = '', out = new Map()) => {
  for (const [k, v] of Object.entries(obj)) {
    const key = prefix ? `${prefix}.${k}` : k
    if (v && typeof v === 'object') flatten(v, key, out)
    else out.set(key, String(v))
  }
  return out
}
const vars = (s) => [...s.matchAll(/\{\{\s*([\w.]+)\s*\}\}/g)].map((m) => m[1]).sort().join(',')

let problems = 0
for (const [ns, langs] of [...namespaces].sort()) {
  if (!langs['pt-BR'] || !langs.en) {
    console.log(`${ns}: missing ${langs['pt-BR'] ? 'en' : 'pt-BR'} file`)
    problems++
    continue
  }
  const a = flatten(langs['pt-BR'])
  const b = flatten(langs.en)
  let before = problems
  for (const k of a.keys()) if (!b.has(k)) (problems++, console.log(`${ns}: en lacks ${k}`))
  for (const k of b.keys()) if (!a.has(k)) (problems++, console.log(`${ns}: pt-BR lacks ${k}`))
  for (const [k, v] of a) if (b.has(k) && vars(v) !== vars(b.get(k))) (problems++, console.log(`${ns}: vars differ at ${k}: {${vars(v)}} vs {${vars(b.get(k))}}`))
  if (problems === before) console.log(`${ns}: ${a.size} keys, parity ok`)
}
process.exit(problems ? 1 : 0)
