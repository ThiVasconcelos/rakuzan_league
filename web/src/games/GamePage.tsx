import { type CSSProperties, useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useParams, useSearchParams } from 'react-router'
import { type Series, type Stage, type Team, useSeason } from '../api'
import { hideOnError } from '../art'
import { Footer } from '../components/Footer'
import { Icon } from '../components/Icon'
import { Nav } from '../components/Nav'
import { SeriesCard } from '../components/SeriesCard'
import { TeamTag } from '../components/TeamTag'
import { formatDateTime, formatNumber } from '../format'
import { LANES, type Lane } from '../players/api'
import { championIcon, formatValue } from '../players/card'
import { PLAYERS_PATH } from '../routes'
import { stageTitle, teamStyle } from '../season'
import { fetchSeriesGames, type GameLine, type GamesCode, gamesErrorOf, type SeriesGame, type Standout } from './api'
import { SeriesPreview } from './Preview'
import './games.css'

// The championship game page (docs/players.md, Stats views; design-manual
// → Game page): the series as its card (teams, score, status, the MVP
// poll), one tab per game in the URL (?jogo=), then the game lane by
// lane — the two players of each lane side by side with their line and
// the end-of-game differences between them — and the team totals. A
// value a typed scoreboard lacks reads "not recorded", never 0.

// forId: the series the answer is about; another id in the URL loads again.
type GamesState =
  | { status: 'loading' }
  | { status: 'error'; code: GamesCode; forId: number }
  | { status: 'ready'; games: SeriesGame[]; standoutsHidden: 'poll_open' | null; forId: number }

const GAME_PARAM = 'jogo'
const compact = { notation: 'compact', maximumFractionDigits: 1 } as const

export default function GamePage() {
  const { t } = useTranslation('games')
  const { seriesId = '' } = useParams()
  const id = Number(seriesId)
  const valid = Number.isInteger(id) && id > 0
  const [seasonState, retrySeason] = useSeason()
  const [answer, setAnswer] = useState<GamesState>({ status: 'loading' })
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    if (!valid) return
    let gone = false
    fetchSeriesGames(id).then(
      ({ games, standoutsHidden }) => !gone && setAnswer({ status: 'ready', games, standoutsHidden, forId: id }),
      (err: unknown) => !gone && setAnswer({ status: 'error', code: gamesErrorOf(err).code, forId: id }),
    )
    return () => {
      gone = true
    }
  }, [id, valid, attempt])

  const retry = () => {
    setAnswer({ status: 'loading' })
    setAttempt((n) => n + 1)
    if (seasonState.status === 'error') retrySeason()
  }

  // What the page shows for this id: an answer about another one is loading.
  const state: GamesState = !valid
    ? { status: 'error', code: 'series_not_found', forId: id }
    : answer.status !== 'loading' && answer.forId !== id
      ? { status: 'loading' }
      : answer

  let body
  if (seasonState.status === 'loading' || state.status === 'loading') {
    body = (
      <p className="game-page__empty" role="status">
        {t('page.loading')}
      </p>
    )
  } else if (seasonState.status === 'error' || (state.status === 'error' && state.code !== 'series_not_found' && state.code !== 'invalid_series_id')) {
    body = (
      <div className="game-page__empty" role="alert">
        <p>{t('page.error')}</p>
        <button type="button" className="btn btn--ghost btn--sm" onClick={retry}>
          {t('page.retry')}
        </button>
      </div>
    )
  } else {
    const found = findSeries(seasonState.season.stages, id)
    if (!found || state.status !== 'ready') {
      body = <p className="game-page__empty">{t('page.notFound')}</p>
    } else {
      const teams = new Map(seasonState.season.teams.map((team) => [team.id, team]))
      body = (
        <SeriesGames
          stage={found.stage}
          series={found.series}
          teams={teams}
          timeZone={seasonState.season.timezone}
          games={state.games}
          standoutsHidden={state.standoutsHidden}
        />
      )
    }
  }

  return (
    <>
      <Nav />
      <main className="container game-page">
        <div className="game-page__bar">
          <Link className="btn btn--ghost btn--sm" to="/#schedule">
            <Icon name="chevron-left" />
            {t('page.back')}
          </Link>
        </div>
        {body}
      </main>
      <Footer />
    </>
  )
}

function findSeries(stages: Stage[], id: number): { stage: Stage; series: Series } | undefined {
  for (const stage of stages) {
    const series = stage.series.find((s) => s.id === id)
    if (series) return { stage, series }
  }
  return undefined
}

interface GamesProps {
  stage: Stage
  series: Series
  teams: Map<number, Team>
  timeZone: string
  games: SeriesGame[]
  standoutsHidden: 'poll_open' | null
}

function SeriesGames({ stage, series, teams, timeZone, games, standoutsHidden }: GamesProps) {
  const { t } = useTranslation('games')
  const { t: tc } = useTranslation()
  const [params, setParams] = useSearchParams()
  const teamA = series.teamA === null ? undefined : teams.get(series.teamA)
  const teamB = series.teamB === null ? undefined : teams.get(series.teamB)
  // An undecided playoff side reads as its slot.
  const name = (team: Team | undefined, slot: Series['slotA']) => team?.name ?? (slot ? tc(`slot.${slot}`) : '')
  const wanted = Number(params.get(GAME_PARAM))
  const game = games.find((g) => g.number === wanted) ?? games[0]
  const pick = (number: number) => {
    const next = new URLSearchParams(params)
    next.set(GAME_PARAM, String(number))
    setParams(next)
  }

  return (
    <>
      <header className="game-page__head">
        <p className="game-page__stage">{stageTitle(tc, stage)}</p>
        <h1 className="game-page__title">{t('page.title', { a: name(teamA, series.slotA), b: name(teamB, series.slotB) })}</h1>
        <SeriesCard series={series} bestOf={stage.bestOf} timeZone={timeZone} teams={teams} order={0} />
      </header>
      <SeriesPreview teamA={teamA} teamB={teamB} />
      {games.length === 0 ? (
        <p className="game-page__empty">{t('page.noGames')}</p>
      ) : (
        <>
          <div className="segmented" role="group" aria-label={t('tabs.label')}>
            {games.map((g) => (
              <button key={g.number} type="button" className="segmented__option" aria-pressed={g === game} onClick={() => pick(g.number)}>
                {t('tabs.game', { number: g.number })}
              </button>
            ))}
          </div>
          {game && <GameView game={game} teams={teams} timeZone={timeZone} standoutsHidden={standoutsHidden} />}
        </>
      )}
    </>
  )
}

interface GameViewProps {
  game: SeriesGame
  teams: Map<number, Team>
  timeZone: string
  standoutsHidden: 'poll_open' | null
}

function GameView({ game, teams, timeZone, standoutsHidden }: GameViewProps) {
  const { t, i18n } = useTranslation(['games', 'players', 'translation'])
  const lng = i18n.language
  const blue = teams.get(game.blueTeamId)
  const redId = game.players.find((p) => p.teamId !== game.blueTeamId)?.teamId
  const red = redId === undefined ? undefined : teams.get(redId)
  const winner = teams.get(game.winnerTeamId)
  const maxDamage = Math.max(1, ...game.players.map((p) => p.damage))
  const line = (teamId: number | undefined, lane: Lane) => game.players.find((p) => p.teamId === teamId && p.position === lane)
  // The standout of a line's side, when it is that line.
  const standoutOf = (l: GameLine | undefined): { kind: 'win' | 'loss'; standout: Standout } | undefined => {
    if (!l || !game.standouts) return undefined
    if (game.standouts.win?.playerId === l.playerId) return { kind: 'win', standout: game.standouts.win }
    if (game.standouts.loss?.playerId === l.playerId) return { kind: 'loss', standout: game.standouts.loss }
    return undefined
  }
  const named = (id: number | undefined) => game.players.find((p) => p.playerId === id)?.nickname ?? ''

  return (
    <section className="game-page__game" aria-label={t('tabs.game', { number: game.number })}>
      <p className="game-page__note">
        {formatDateTime(game.playedAt, lng, timeZone)}
        {' · '}
        {t('meta.duration', { duration: formatValue(game.duration, 'seconds', lng) })}
        {winner && ` · ${t('meta.winner', { team: winner.name })}`}
        {' · '}
        {t(`meta.source.${game.source}`)}
      </p>
      {game.standouts ? (
        <p className="game-page__note">
          {[
            game.standouts.win && t('standout.line.win', { player: named(game.standouts.win.playerId) }),
            game.standouts.loss && t('standout.line.loss', { player: named(game.standouts.loss.playerId) }),
          ]
            .filter(Boolean)
            .join(' · ')}
        </p>
      ) : (
        standoutsHidden === 'poll_open' && <p className="game-page__note">{t('standout.hidden')}</p>
      )}
      <div className="lane-sides">
        <SideHead side="blue" team={blue} won={game.winnerTeamId === blue?.id} />
        <SideHead side="red" team={red} won={red !== undefined && game.winnerTeamId === red.id} />
      </div>
      <div className="lanes">
        {LANES.map((lane) => {
          const a = line(blue?.id, lane)
          const b = line(red?.id, lane)
          return (
            <div key={lane} className="lane">
              <span className="lane__name">{t(`position.${lane}`, { ns: 'translation' })}</span>
              <LineCell side="blue" team={blue} line={a} against={b} maxDamage={maxDamage} standout={standoutOf(a)} />
              <LineCell side="red" team={red} line={b} against={a} maxDamage={maxDamage} standout={standoutOf(b)} />
            </div>
          )
        })}
      </div>
      <p className="game-page__note">{t('lane.note')}</p>
      <div className="lane-sides">
        <Totals side="blue" team={blue} lines={game.players.filter((p) => p.teamId === blue?.id)} />
        <Totals side="red" team={red} lines={game.players.filter((p) => p.teamId === red?.id)} />
      </div>
    </section>
  )
}

function SideHead({ side, team, won }: { side: 'blue' | 'red'; team?: Team; won: boolean }) {
  const { t } = useTranslation(['games', 'players'])
  return (
    <div className={`lane-side lane-side--${side}`} style={team && (teamStyle(team) as CSSProperties)}>
      {team && <TeamTag team={team} />}
      <span className="lane-side__name">{t('side.of', { side: t(`side.${side}`), team: team?.name ?? '' })}</span>
      <span className={won ? 'chip chip--success' : 'chip'}>
        <Icon name={won ? 'check' : 'cross'} />
        {t(won ? 'games.win' : 'games.loss', { ns: 'players' })}
      </span>
    </div>
  )
}

interface CellProps {
  side: 'blue' | 'red'
  team?: Team
  line?: GameLine
  against?: GameLine // the lane opponent, for the differences
  maxDamage: number
  standout?: { kind: 'win' | 'loss'; standout: Standout } // when this line is its side's standout
}

// One player's line of a lane: champion, nickname (a link to the player
// page), the numbers, then the differences against the lane opponent.
function LineCell({ side, team, line, against, maxDamage, standout }: CellProps) {
  const { t, i18n } = useTranslation(['games', 'players'])
  const lng = i18n.language
  if (!line) return <p className={`lane__side lane__side--${side} lane__side--missing`}>{t('lane.missing')}</p>
  const pct = (v: number | null) => (v === null ? t('lane.notRecorded') : formatValue(v, 'percent', lng))
  const diff = (v: number, options?: Intl.NumberFormatOptions) => formatNumber(v, lng, { signDisplay: 'always', ...options })
  const stat = (label: string, long: string, value: string) => (
    <span className="lane__stat">
      <abbr className="lane__label" title={long}>
        {label}
      </abbr>
      <span>{value}</span>
    </span>
  )
  return (
    <div className={`lane__side lane__side--${side}`} style={team && (teamStyle(team) as CSSProperties)}>
      <span className="lane__who">
        <span className="champ-row__icon" aria-hidden="true">
          <span>{line.champion.name.slice(0, 2)}</span>
          <img src={championIcon(line.champion.id)} alt="" loading="lazy" onError={hideOnError} />
        </span>
        <span className="lane__names">
          <span className="lane__champion">{line.champion.name}</span>
          <Link className="text-link lane__player" to={`${PLAYERS_PATH}/${line.playerId}`}>
            {line.nickname}
          </Link>
        </span>
        {line.standIn && (
          <span className="chip lane__standout" title={t('standIn.tip')}>
            {t('standIn.label')}
          </span>
        )}
        {standout && (
          <span className="chip chip--gold lane__standout" title={t('standout.tip', { score: formatNumber(standout.standout.score, lng, { maximumFractionDigits: 2 }) })}>
            {t(`standout.${standout.kind}`)}
          </span>
        )}
      </span>
      <span className="lane__stats">
        {stat(t('games.kda', { ns: 'players' }), t('games.kdaLong', { ns: 'players' }), t('games.kdaValue', { ns: 'players', kills: line.kills, deaths: line.deaths, assists: line.assists }))}
        {stat(t('games.kp', { ns: 'players' }), t('games.kpLong', { ns: 'players' }), pct(line.killParticipation))}
        <span className="lane__stat" title={t('lane.damageOf', { value: formatNumber(line.damage, lng), share: pct(line.damageShare) })}>
          <abbr className="lane__label" title={t('games.damage', { ns: 'players' })}>
            {t('games.damage', { ns: 'players' })}
          </abbr>
          <span className="lane__bar" aria-hidden="true" style={{ '--share': `${Math.round((line.damage / maxDamage) * 100)}%` } as CSSProperties} />
          <span>{formatNumber(line.damage, lng, compact)}</span>
        </span>
        {stat(t('games.cs', { ns: 'players' }), t('games.cs', { ns: 'players' }), formatNumber(line.cs, lng))}
        {stat(t('games.gold', { ns: 'players' }), t('games.gold', { ns: 'players' }), formatNumber(line.gold, lng, compact))}
        {stat(t('games.vision', { ns: 'players' }), t('games.vision', { ns: 'players' }), formatNumber(line.visionScore, lng))}
      </span>
      {against && (
        <span className="lane__diff">
          {t('lane.diff.gold', { value: diff(line.gold - against.gold, compact) })}
          {' · '}
          {t('lane.diff.cs', { value: diff(line.cs - against.cs) })}
          {' · '}
          {t('lane.diff.damage', { value: diff(line.damage - against.damage, compact) })}
        </span>
      )}
    </div>
  )
}

function Totals({ side, team, lines }: { side: 'blue' | 'red'; team?: Team; lines: GameLine[] }) {
  const { t, i18n } = useTranslation('games')
  const lng = i18n.language
  const sum = (pick: (l: GameLine) => number) => lines.reduce((acc, l) => acc + pick(l), 0)
  const items: [string, string][] = [
    [t('totals.kills'), formatNumber(sum((l) => l.kills), lng)],
    [t('totals.deaths'), formatNumber(sum((l) => l.deaths), lng)],
    [t('totals.assists'), formatNumber(sum((l) => l.assists), lng)],
    [t('totals.gold'), formatNumber(sum((l) => l.gold), lng, compact)],
    [t('totals.damage'), formatNumber(sum((l) => l.damage), lng, compact)],
    [t('totals.vision'), formatNumber(sum((l) => l.visionScore), lng)],
  ]
  return (
    <div className={`lane-totals lane-totals--${side}`}>
      <p className="lane-totals__team">
        {team && <TeamTag team={team} />}
        {t('totals.of', { team: team?.name ?? '' })}
      </p>
      <dl className="lane-totals__list">
        {items.map(([label, value]) => (
          <div key={label} className="lane-totals__item">
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
    </div>
  )
}
