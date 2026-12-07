import type { MouseEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { AXES, AXIS_KIND, type PlayersList, type Profile, useProfile, type View } from './api'
import { playerPath, rankLabel } from './card'
import { ErrorState } from './ErrorState'
import { MiniCard } from './MiniCard'
import { Radar, type RadarAxis, type RadarSeries } from './Radar'

// Comparing two cards (docs/players.md, Compare; the user, 2026-12-07: "um
// CTA para comparar cartinhas, no topo"): two pickers, the view (ranked or
// championship), both mini cards, one radar with both players, and the
// axes side by side. Neutral: the higher number is marked, nobody is
// called worse; the scores are each card's own, against fixed references.

export const COMPARE_PARAM = 'comparar' // "12,14": the two players' ids
export const COMPARE_VIEW_PARAM = 'visao' // "campeonato" for the league view

interface Props {
  list: PlayersList
  a: number | null
  b: number | null
  view: View
  onPick: (side: 'a' | 'b', id: number | null) => void
  onView: (view: View) => void
  onClose: () => void
  onOpen: (event: MouseEvent<HTMLAnchorElement>, to: string) => void
}

export function Compare({ list, a, b, view, onPick, onView, onClose, onOpen }: Props) {
  const { t } = useTranslation('players')
  const free = list.players.filter((p) => !p.team)
  const picker = (side: 'a' | 'b', value: number | null, other: number | null) => (
    <label className="field compare__pick">
      <span className="field__label">{t(side === 'a' ? 'compare.first' : 'compare.second')}</span>
      <select className="input" value={value ?? ''} onChange={(e) => onPick(side, e.target.value ? Number(e.target.value) : null)}>
        <option value="">{t('compare.choose')}</option>
        {list.teams.map((team) => {
          const members = list.players.filter((p) => p.team?.id === team.id)
          return members.length === 0 ? null : (
            <optgroup key={team.id} label={team.name}>
              {members.map((p) => (
                <option key={p.id} value={p.id} disabled={p.id === other}>
                  {p.nickname}
                </option>
              ))}
            </optgroup>
          )
        })}
        {free.length > 0 && (
          <optgroup label={t('tabs.freeAgents')}>
            {free.map((p) => (
              <option key={p.id} value={p.id} disabled={p.id === other}>
                {p.nickname}
              </option>
            ))}
          </optgroup>
        )}
      </select>
    </label>
  )

  return (
    <section className="compare" aria-labelledby="compare-title">
      <header className="compare__head">
        <h2 id="compare-title" className="compare__title">
          {t('compare.title')}
        </h2>
        <button className="btn btn--ghost btn--sm" type="button" onClick={onClose}>
          {t('compare.close')}
        </button>
      </header>
      <div className="compare__controls">
        {picker('a', a, b)}
        {picker('b', b, a)}
        <div className="segmented" role="group" aria-label={t('compare.viewLabel')}>
          <button type="button" className="segmented__option" aria-pressed={view === 'ranked'} onClick={() => onView('ranked')}>
            {t('compare.ranked')}
          </button>
          <button type="button" className="segmented__option" aria-pressed={view === 'league'} onClick={() => onView('league')}>
            {t('compare.league')}
          </button>
        </div>
      </div>
      {a !== null && b !== null ? (
        <Both list={list} a={a} b={b} view={view} onOpen={onOpen} />
      ) : (
        <p className="compare__hint">{t('compare.hint')}</p>
      )}
    </section>
  )
}

function Both({ list, a, b, view, onOpen }: { list: PlayersList; a: number; b: number; view: View; onOpen: Props['onOpen'] }) {
  const { t } = useTranslation(['players', 'translation'])
  const [pa, retryA] = useProfile(a)
  const [pb, retryB] = useProfile(b)
  const sa = list.players.find((p) => p.id === a)
  const sb = list.players.find((p) => p.id === b)
  if (!sa || !sb) return <p className="compare__hint">{t('compare.hint')}</p>
  if (pa.status === 'error') return <ErrorState code={pa.code} retry={retryA} />
  if (pb.status === 'error') return <ErrorState code={pb.code} retry={retryB} />
  const ready = pa.status === 'ready' && pb.status === 'ready'
  const profiles: [Profile | null, Profile | null] = [ready ? pa.value : null, ready ? pb.value : null]
  const seriesOf = (p: Profile | null) => p?.card.axes[view] ?? null
  const [xa, xb] = [seriesOf(profiles[0]), seriesOf(profiles[1])]
  // Player one takes the first series slot (circles), player two the second
  // (squares): identity by marker as well as colour (Radar).
  const series: RadarSeries[] = []
  if (xa) series.push({ view: 'ranked', name: sa.nickname, values: AXES.map((x) => xa.values[x]) })
  if (xb) series.push({ view: 'league', name: sb.nickname, values: AXES.map((x) => xb.values[x]) })
  const show = (v: number | null | undefined) => (v == null ? t('stat.missing') : String(v))
  const axes: RadarAxis[] = AXES.map((axis) => {
    const name = t(`axis.${axis}`)
    const va = xa?.values[axis]?.score
    const vb = xb?.values[axis]?.score
    return {
      name,
      readout: t('compare.readout', { axis: name, a: sa.nickname, va: show(va), b: sb.nickname, vb: show(vb) }),
      label: (
        <>
          <span className="radar__label-name">{name}</span>
          <span className="radar__label-score">
            {`${show(va)}·${show(vb)}`}
          </span>
        </>
      ),
      tip: (
        <>
          <strong>{name}</strong> {t(`axisTip.${axis}`)} {t(`kind.${AXIS_KIND[axis]}`)}
        </>
      ),
    }
  })
  const best = (x: number | null | undefined, y: number | null | undefined) => (x != null && y != null && x > y ? 'compare__best' : undefined)
  const rank = (p: Profile | null) => {
    const r = p?.ranks.solo
    return r ? rankLabel(t, r) : t('rank.unranked')
  }
  const nota = (p: Profile | null) => p?.card.overall.value ?? null
  const rows: { key: string; name: string; va: number | null | undefined; vb: number | null | undefined }[] = [
    { key: 'nota', name: t('overall.label'), va: nota(profiles[0]), vb: nota(profiles[1]) },
    { key: 'games', name: t('compare.games'), va: xa?.games ?? 0, vb: xb?.games ?? 0 },
    ...AXES.map((axis) => ({ key: axis, name: t(`axis.${axis}`), va: xa?.values[axis]?.score, vb: xb?.values[axis]?.score })),
  ]

  return (
    <>
      <ul className="compare__cards">
        <li>
          <MiniCard player={sa} to={playerPath(sa)} onOpen={onOpen} />
        </li>
        <li className="compare__vs" aria-hidden="true">
          VS
        </li>
        <li>
          <MiniCard player={sb} to={playerPath(sb)} onOpen={onOpen} />
        </li>
      </ul>
      {!ready ? (
        <div className="compare__loading skeleton" role="status">
          <span className="sr-only">{t('state.loading', { ns: 'translation' })}</span>
        </div>
      ) : (
        <div className="compare__body">
          {series.length > 0 ? (
            <Radar
              axes={axes}
              series={series}
              focus="ranked"
              even
              shown
              replay={`${a}-${b}-${view}`}
              caption={t('compare.caption', { a: sa.nickname, b: sb.nickname })}
              heading={t('radar.attribute')}
              empty={t('radar.notEnough')}
              small={t('radar.smallKey')}
            />
          ) : (
            <p className="compare__hint">{t(view === 'league' ? 'compare.noLeague' : 'compare.noRanked')}</p>
          )}
          <div className="table-scroll">
            <table className="compare__table">
              <caption className="sr-only">{t('compare.caption', { a: sa.nickname, b: sb.nickname })}</caption>
              <thead>
                <tr>
                  <th scope="col">{t('radar.attribute')}</th>
                  <th scope="col">{sa.nickname}</th>
                  <th scope="col">{sb.nickname}</th>
                </tr>
              </thead>
              <tbody>
                <tr>
                  <th scope="row">{t('compare.solo')}</th>
                  <td>{rank(profiles[0])}</td>
                  <td>{rank(profiles[1])}</td>
                </tr>
                {rows.map((r) => (
                  <tr key={r.key}>
                    <th scope="row">{r.name}</th>
                    <td className={best(r.va, r.vb)}>{show(r.va)}</td>
                    <td className={best(r.vb, r.va)}>{show(r.vb)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="compare__note">{t(view === 'league' ? 'compare.leagueNote' : 'compare.rankedNote')}</p>
        </div>
      )}
    </>
  )
}
