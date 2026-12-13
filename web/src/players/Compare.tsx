import { type CSSProperties, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { TeamTag } from '../components/TeamTag'
import { AXES, AXIS_KIND, type Lane, LANES, type PlayersList, type PlayerSummary, type Profile, radarAxes, useProfile, type View } from './api'
import { ALL_ROLE, championIcon, playerPath, rankLabel, type Role } from './card'
import { ErrorState } from './ErrorState'
import { Radar, type RadarAxis, type RadarSeries } from './Radar'
import { RoleIcon } from './RoleIcon'

// Comparing two cards (docs/players.md, Compare; the user, 2026-12-07: "um
// CTA para comparar cartinhas, no topo", then "escolher a role que quer
// comparar ou se é overall", "escolher pela miniatura da cartinha", "um
// seletor com boa UI/UX", "filtro por logo do time"): two slots filled by
// tapping thumbnails (filtered by team or by name), the role (each one's
// main, every role together, or one lane), the view (ranked or
// championship), one radar with both players, and the numbers side by
// side. Neutral: the higher number is marked, nobody is called worse.

export const COMPARE_PARAM = 'comparar' // "12,14": the two players' ids
export const COMPARE_VIEW_PARAM = 'visao' // "campeonato" for the league view
// The role rides on the player page's own param (funcao: a lane or "geral").

type Side = 'a' | 'b'
const FREE = -1 // the team filter's "free agents"

interface Props {
  list: PlayersList
  a: number | null
  b: number | null
  view: View
  role: Role | '' // '' : each player's main role
  onPick: (side: Side, id: number | null) => void
  onView: (view: View) => void
  onRole: (role: Role | '') => void
  onClose: () => void
}

const ROLES: (Role | '')[] = ['', ALL_ROLE, ...LANES]

export function Compare({ list, a, b, view, role, onPick, onView, onRole, onClose }: Props) {
  const { t } = useTranslation(['players', 'translation'])
  // The slot the next tapped thumbnail fills; none once both are chosen.
  const [picking, setPicking] = useState<Side | null>(() => (a === null ? 'a' : b === null ? 'b' : null))
  const [search, setSearch] = useState('')
  const [team, setTeam] = useState<number | null>(null) // a team id, FREE, or every player
  // The championship role (the list's: championship games, else the
  // roster's position; the user, 2026-12-07: "filtro por role do camp").
  const [lane, setLane] = useState<Lane | null>(null)
  const chosen = { a, b }
  const other = (side: Side): Side => (side === 'a' ? 'b' : 'a')
  const sideName = (side: Side) => t(side === 'a' ? 'compare.first' : 'compare.second')
  const pick = (id: number) => {
    const side = picking ?? (a === null ? 'a' : 'b')
    if (chosen[other(side)] === id) return
    onPick(side, id)
    setSearch('')
    setPicking(chosen[other(side)] === null ? other(side) : null)
  }
  const query = search.trim().toLowerCase()
  const teams = list.teams.filter((tm) => list.players.some((p) => p.team?.id === tm.id))
  const hasFree = list.players.some((p) => !p.team)
  const shown = list.players.filter(
    (p) =>
      (team === null || (team === FREE ? !p.team : p.team?.id === team)) &&
      (lane === null || p.role?.position === lane) &&
      (!query || p.nickname.toLowerCase().includes(query) || p.riotId?.toLowerCase().includes(query)),
  )

  const slot = (side: Side) => {
    const player = list.players.find((p) => p.id === chosen[side])
    return (
      <div className="compare__slot" data-active={picking === side || undefined}>
        {player ? (
          <>
            <Thumb player={player} big />
            <span className="compare__slot-text">
              <Link className="compare__slot-name" to={playerPath(player)}>
                {player.nickname}
              </Link>
              <span className="compare__slot-team">{player.team?.name ?? t('tabs.freeAgents')}</span>
              <button className="btn btn--ghost btn--sm" type="button" aria-pressed={picking === side} onClick={() => setPicking(picking === side ? null : side)}>
                {t('compare.change')}
              </button>
            </span>
          </>
        ) : (
          <button className="compare__slot-empty" type="button" aria-pressed={picking === side} onClick={() => setPicking(side)}>
            <span className="compare__slot-plus" aria-hidden="true">
              +
            </span>
            {t('compare.chooseSide', { side: sideName(side) })}
          </button>
        )}
      </div>
    )
  }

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

      <div className="compare__slots">
        {slot('a')}
        <span className="compare__vs" aria-hidden="true">
          VS
        </span>
        {slot('b')}
      </div>

      {picking && (
        <div className="compare__picker" role="group" aria-labelledby="compare-picker-title">
          <div className="compare__picker-head">
            <p id="compare-picker-title" className="compare__picker-title">
              {t('compare.pickTitle', { side: sideName(picking) })}
            </p>
            <label className="field compare__search">
              <span className="sr-only">{t('search.label')}</span>
              <input
                className="input"
                type="search"
                value={search}
                placeholder={t('search.placeholder')}
                autoComplete="off"
                onChange={(e) => setSearch(e.target.value)}
              />
            </label>
          </div>
          <div className="compare__teams" role="group" aria-label={t('compare.teamLabel')}>
            <button type="button" className="compare__team compare__team--all" aria-pressed={team === null} onClick={() => setTeam(null)}>
              {t('compare.allTeams')}
            </button>
            {teams.map((tm) => (
              <button key={tm.id} type="button" className="compare__team" aria-pressed={team === tm.id} aria-label={tm.name} onClick={() => setTeam(team === tm.id ? null : tm.id)}>
                <TeamTag team={tm} />
              </button>
            ))}
            {hasFree && (
              <button type="button" className="compare__team compare__team--all" aria-pressed={team === FREE} onClick={() => setTeam(team === FREE ? null : FREE)}>
                {t('tabs.freeAgents')}
              </button>
            )}
          </div>
          <div className="compare__teams compare__lanes" role="group" aria-label={t('compare.laneLabel')}>
            <button type="button" className="compare__team compare__team--all" aria-pressed={lane === null} onClick={() => setLane(null)}>
              {t('compare.allLanes')}
            </button>
            {LANES.map((l) => (
              <button
                key={l}
                type="button"
                className="compare__team compare__lane"
                aria-pressed={lane === l}
                aria-label={t(`position.${l}`, { ns: 'translation' })}
                title={t(`position.${l}`, { ns: 'translation' })}
                onClick={() => setLane(lane === l ? null : l)}
              >
                <RoleIcon role={l} />
              </button>
            ))}
          </div>
          <ul className="compare__thumbs">
            {shown.map((p) => {
              const on = p.id === a ? '1' : p.id === b ? '2' : undefined
              return (
                <li key={p.id}>
                  <button
                    type="button"
                    className="compare__thumb"
                    aria-pressed={chosen[picking] === p.id}
                    disabled={chosen[other(picking)] === p.id}
                    onClick={() => pick(p.id)}
                  >
                    <Thumb player={p} />
                    <span className="compare__thumb-name">{p.nickname}</span>
                    {on && (
                      <span className="compare__thumb-badge" aria-hidden="true">
                        {on}
                      </span>
                    )}
                  </button>
                </li>
              )
            })}
          </ul>
          {shown.length === 0 && <p className="compare__hint">{t('search.empty', { query: search })}</p>}
        </div>
      )}

      <div className="compare__controls">
        <div className="compare__roles" role="group" aria-label={t('compare.roleLabel')}>
          {ROLES.map((r) => (
            <button key={r || 'main'} type="button" className="compare__role" aria-pressed={role === r} onClick={() => onRole(r)}>
              {r === '' ? (
                <span className="compare__role-star" aria-hidden="true">
                  ★
                </span>
              ) : (
                <RoleIcon role={r} />
              )}
              <span>{r === '' ? t('compare.mainRole') : t(`position.${r}`, { ns: 'translation' })}</span>
            </button>
          ))}
        </div>
        <div className="segmented" role="group" aria-label={t('compare.viewLabel')}>
          <button type="button" className="segmented__option" aria-pressed={view === 'ranked'} onClick={() => onView('ranked')}>
            {t('compare.ranked')}
          </button>
          <button type="button" className="segmented__option" aria-pressed={view === 'league'} onClick={() => onView('league')}>
            {t('compare.league')}
          </button>
        </div>
      </div>

      {a !== null && b !== null ? <Both list={list} a={a} b={b} view={view} role={role} /> : <p className="compare__hint">{t('compare.hint')}</p>}
    </section>
  )
}

// A player's thumbnail, ringed in the team's colour: the card image an
// admin uploaded, else the main champion's icon, else the initials (the
// user, 2026-12-07: "a imagem que os admins colocaram; se não tiver,
// o main"). A photo that fails to load falls back to the champion.
function Thumb({ player, big }: { player: PlayerSummary; big?: boolean }) {
  const [broken, setBroken] = useState(false)
  const champion = player.mainChampion ?? player.role?.champion
  const photo = player.imageUrl && !broken ? player.imageUrl : null
  return (
    <span
      className={big ? 'compare__face compare__face--big' : 'compare__face'}
      style={{ '--team': player.team?.color ?? 'var(--color-text-muted)' } as CSSProperties}
      aria-hidden="true"
    >
      {photo ? (
        <img className="compare__face-photo" src={photo} alt="" loading="lazy" onError={() => setBroken(true)} />
      ) : champion ? (
        <img src={championIcon(champion.id)} alt="" loading="lazy" />
      ) : (
        <span>{player.nickname.slice(0, 2).toUpperCase()}</span>
      )}
    </span>
  )
}

function Both({ list, a, b, view, role }: { list: PlayersList; a: number; b: number; view: View; role: Role | '' }) {
  const { t } = useTranslation(['players', 'translation'])
  const [pa, retryA] = useProfile(a, role)
  const [pb, retryB] = useProfile(b, role)
  const sa = list.players.find((p) => p.id === a)
  const sb = list.players.find((p) => p.id === b)
  if (!sa || !sb) return <p className="compare__hint">{t('compare.hint')}</p>
  if (pa.status === 'error') return <ErrorState code={pa.code} retry={retryA} />
  if (pb.status === 'error') return <ErrorState code={pb.code} retry={retryB} />
  if (pa.status !== 'ready' || pb.status !== 'ready')
    return (
      <div className="compare__loading skeleton" role="status">
        <span className="sr-only">{t('state.loading', { ns: 'translation' })}</span>
      </div>
    )
  const profiles: [Profile, Profile] = [pa.value, pb.value]
  const [xa, xb] = [profiles[0].card.axes[view], profiles[1].card.axes[view]]
  // Player one takes the first series slot (circles), player two the second
  // (squares): identity by marker as well as colour (Radar).
  // On the championship view, the Riot-only axes leave while neither has them (RIOT_ONLY_AXES).
  const shown = view === 'league' ? radarAxes([xa, xb]) : [...AXES]
  const series: RadarSeries[] = []
  if (xa) series.push({ view: 'ranked', name: sa.nickname, values: shown.map((x) => xa.values[x]) })
  if (xb) series.push({ view: 'league', name: sb.nickname, values: shown.map((x) => xb.values[x]) })
  const show = (v: number | null | undefined) => (v == null ? t('stat.missing') : String(v))
  const axes: RadarAxis[] = shown.map((axis) => {
    const name = t(`axis.${axis}`)
    const va = xa?.values[axis]?.score
    const vb = xb?.values[axis]?.score
    return {
      name,
      readout: t('compare.readout', { axis: name, a: sa.nickname, va: show(va), b: sb.nickname, vb: show(vb) }),
      label: (
        <>
          <span className="radar__label-name">{name}</span>
          <span className="radar__label-score">{`${show(va)}·${show(vb)}`}</span>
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
  const rank = (p: Profile) => (p.ranks.solo ? rankLabel(t, p.ranks.solo) : t('rank.unranked'))
  // Where each series was measured: the role the API answered at.
  const where = (x: typeof xa) => (x ? t(`position.${x.position ?? 'all'}`, { ns: 'translation' }) : t('stat.missing'))
  const rows: { key: string; name: string; va: number | null | undefined; vb: number | null | undefined }[] = [
    { key: 'nota', name: t('overall.label'), va: profiles[0].card.overall.value, vb: profiles[1].card.overall.value },
    { key: 'games', name: t('compare.games'), va: xa?.games ?? 0, vb: xb?.games ?? 0 },
    ...shown.map((axis) => ({ key: axis, name: t(`axis.${axis}`), va: xa?.values[axis]?.score, vb: xb?.values[axis]?.score })),
  ]
  const roleNote =
    role === '' ? t('compare.mainNote') : role === ALL_ROLE ? t('compare.allNote') : t('compare.laneNote', { role: t(`position.${role}`, { ns: 'translation' }) })

  return (
    <div className="compare__body">
      {series.length > 0 ? (
        <Radar
          axes={axes}
          series={series}
          focus="ranked"
          even
          shown
          replay={`${a}-${b}-${view}-${role}`}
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
              <th scope="row">{t('compare.role')}</th>
              <td>{where(xa)}</td>
              <td>{where(xb)}</td>
            </tr>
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
      <p className="compare__note">
        {roleNote} {t(view === 'league' ? 'compare.leagueNote' : 'compare.rankedNote')}
      </p>
    </div>
  )
}
