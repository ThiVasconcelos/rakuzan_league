import { useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { formatNumber } from '../format'
import type { ByLength, Form, FormBlock, Headline, Unit, View } from './api'
import { formatValue, statKey } from './card'
import { InfoTip } from './InfoTip'
import { RefBar, SampleGlyph } from './RefBar'

// A headline tile or a recent form block is a "Mais detalhes" stat computed
// the same way (docs/players.md, Per-role views), so it reads that stat's
// words; laningLead is the details' aheadAfterLaning. The form's win rate
// has its own label.
const WIN_RATE = 'winRate'
const metricKey = (key: string) => statKey(key === 'laningLead' ? 'aheadAfterLaning' : key)

// A value in its unit: "8,3/min", "52%".
function useValueText() {
  const { t, i18n } = useTranslation('players')
  return (value: number, unit: Unit, options?: Intl.NumberFormatOptions) =>
    t(`unit.${unit}`, { value: formatValue(value, unit, i18n.language, options) })
}

// A tile earns its badge (docs/players.md, Stats views — badges) when the
// value stands this far past the position's typical value: 15% above, or
// 15% below for a stat where lower is better (deaths per minute). Never
// on a small sample.
const BADGE_ABOVE = 1.15
const BADGE_BELOW = 0.85
const LOWER_IS_BETTER = ['deathsPerMin']

function earnsBadge(tile: Headline): boolean {
  if (tile.value === null || tile.reference === null || tile.reference <= 0 || tile.small) return false
  const ratio = tile.value / tile.reference
  return LOWER_IS_BETTER.includes(tile.key) ? ratio <= BADGE_BELOW : ratio >= BADGE_ABOVE
}

// Four numbers chosen by the role (design-manual → Role views, Headline
// tiles), each beside the position's reference with its n.
export function HeadlineTiles({ tiles, view }: { tiles: Headline[]; view: View }) {
  const known = tiles.filter((tile) => metricKey(tile.key) !== undefined)
  return (
    <dl className="headline-tiles">
      {known.map((tile) => (
        <Tile key={tile.key} tile={tile} view={view} />
      ))}
    </dl>
  )
}

function Tile({ tile, view }: { tile: Headline; view: View }) {
  const { t } = useTranslation('players')
  const box = useRef<HTMLDivElement>(null)
  const text = useValueText()
  const key = metricKey(tile.key)
  if (!key) return null
  const label = t(`stat.detail.${key}.label`)
  const reference = tile.reference === null ? null : text(tile.reference, tile.unit)
  const agg = tile.agg === 'mean' && view === 'league' ? t('agg.leagueMean') : t(`agg.${tile.agg}`)
  return (
    <div className="headline-tile" ref={box}>
      <dt className="headline-tile__label">
        {label}
        <InfoTip label={label} avoid={box}>
          {t(`stat.detail.${key}.tip`)} {agg} {t('agg.games', { count: tile.games })}{' '}
          {reference !== null && t(`reference.${view}`, { value: reference })}
        </InfoTip>
      </dt>
      <dd className="headline-tile__value" data-missing={tile.value === null || undefined}>
        {tile.value === null ? t('stat.missing') : text(tile.value, tile.unit)}
        {tile.value !== null && tile.small && <SampleGlyph games={tile.games} />}
      </dd>
      {tile.value !== null && tile.reference !== null && (
        <dd>
          <RefBar value={tile.value} reference={tile.reference} />
        </dd>
      )}
      <dd className="headline-tile__ref">
        {tile.value === null
          ? t('tile.notEnough', { count: tile.games })
          : reference !== null
            ? t(`tile.reference.${view}`, { value: reference, count: tile.games })
            : t('tile.games', { count: tile.games })}
      </dd>
      {tile.value !== null && reference !== null && earnsBadge(tile) && (
        <dd className="headline-tile__badge">
          <span
            className="chip chip--gold"
            title={t('badge.tile.tip', { name: t(`badge.tile.${tile.key}`, { defaultValue: label }), value: text(tile.value, tile.unit), reference })}
          >
            {t(`badge.tile.${tile.key}`, { defaultValue: label })}
          </span>
        </dd>
      )}
    </div>
  )
}

// Recent form (design-manual → Role views): the last games at the role
// against the season there, a neutral arrow and the difference in words —
// never a verdict.
// busy: the numbers are the last role's while the chosen one loads.
export function RecentForm({ form, position, busy }: { form: Form; position: string; busy: boolean }) {
  const { t } = useTranslation('players')
  const blocks = form.blocks.filter((b) => b.key === WIN_RATE || metricKey(b.key) !== undefined)
  if (blocks.length === 0) return null
  return (
    <section className="player-details__block" aria-labelledby="details-form" aria-busy={busy || undefined}>
      <h2 className="player-details__title" id="details-form">
        {t('form.title')}
      </h2>
      <p className="player-details__note">{t('form.caption', { recent: form.recent, count: form.games, position })}</p>
      <dl className="form-blocks">
        {blocks.map((b) => (
          <FormItem key={b.key} block={b} />
        ))}
      </dl>
    </section>
  )
}

function FormItem({ block }: { block: FormBlock }) {
  const { t, i18n } = useTranslation('players')
  const text = useValueText()
  const key = metricKey(block.key)
  const label = block.key === WIN_RATE ? t('form.winRate') : key && t(`stat.detail.${key}.label`)
  if (!label) return null
  const { recent, season, unit } = block
  const delta = recent !== null && season !== null ? recent - season : null
  // A share's difference is in percentage points; the rest in the unit.
  const deltaText =
    delta === null
      ? null
      : unit === 'percent'
        ? t('form.points', { value: formatNumber(delta, i18n.language, { maximumFractionDigits: 1, signDisplay: 'exceptZero' }) })
        : text(delta, unit, { signDisplay: 'exceptZero' })
  const flat = deltaText !== null && !/[1-9]/.test(deltaText)
  return (
    <div className="form-block">
      <dt>{label}</dt>
      <dd className="form-block__recent">{recent === null ? t('stat.missing') : text(recent, unit)}</dd>
      <dd className="form-block__season">{t('form.season', { value: season === null ? t('stat.missing') : text(season, unit) })}</dd>
      {delta !== null && deltaText !== null && (
        <dd className="form-block__delta">
          <span aria-hidden="true">{flat ? '→' : delta > 0 ? '↑' : '↓'}</span>
          {flat ? t('form.same') : t('form.delta', { value: deltaText })}
        </dd>
      )}
    </div>
  )
}

// Performance by game length (design-manual → Role views): ranked only, the
// role's games in four length buckets with the win rate and the role's
// first tile over each — plain numbers, no verdict. The table scrolls
// inside itself on phones.
export function LengthTable({ byLength, games, position, busy }: { byLength: ByLength; games: number; position: string; busy: boolean }) {
  const { t, i18n } = useTranslation('players')
  const text = useValueText()
  const key = metricKey(byLength.tile.key)
  const label = key ? t(`stat.detail.${key}.label`) : byLength.tile.key
  const bucket = (b: ByLength['buckets'][number]) =>
    b.to === null ? t('byLength.from', { from: b.from }) : b.from === 0 ? t('byLength.under', { to: b.to }) : t('byLength.between', { from: b.from, to: b.to })
  return (
    <section className="player-details__block" aria-labelledby="details-length" aria-busy={busy || undefined}>
      <h2 className="player-details__title" id="details-length">
        {t('byLength.title')}
      </h2>
      <p className="player-details__note">{t('byLength.caption', { count: games, position })}</p>
      <div className="table-scroll" role="region" aria-label={t('byLength.title')} tabIndex={0}>
        <table className="table length-table">
          <caption className="sr-only">{t('byLength.title')}</caption>
          <thead>
            <tr>
              <th scope="col">{t('byLength.length')}</th>
              <th scope="col">{t('byLength.games')}</th>
              <th scope="col">{t('form.winRate')}</th>
              <th scope="col">{label}</th>
            </tr>
          </thead>
          <tbody>
            {byLength.buckets.map((b) => (
              <tr key={b.from}>
                <th scope="row">{bucket(b)}</th>
                <td>{formatNumber(b.games, i18n.language)}</td>
                <td>{b.winRate === null ? t('stat.missing') : text(b.winRate, 'percent')}</td>
                <td>{b.value === null ? t('stat.missing') : text(b.value, byLength.tile.unit)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  )
}
