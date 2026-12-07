import { useTranslation } from 'react-i18next'
import type { Season, Team } from '../api'
import { formatDateTime, formatNumber } from '../format'
import { stageTitle } from '../season'
import type { AuditEntry, Roster } from './api'
import { findSeries } from './model'

// Every action the API audits (internal/api/admin.go, president.go).
const ACTIONS = [
  'series.schedule',
  'series.result',
  'series.clear',
  'series.confirm_schedule',
  'series.confirm_result',
  'series.pairings', // league/pairings.go
  'series.add',
  'series.remove',
  'series.game.scoreboard', // leaguegames.go
  'series.game.match',
  'series.game.delete',
  'roster.add',
  'roster.remove',
  'roster.positions',
  'roster.president',
  'proposal.create',
  'proposal.withdraw',
  'proposal.approve',
  'proposal.reject',
  'player.edit',
  'player.refresh',
  'player.link', // accounts.go
  'player.unlink',
  'player.image.upload', // playerimages.go
  'player.image.remove',
  'player.grade.set', // playergrades.go
  'player.grade.remove',
  'player.krakens',
  'player.approve',
  'player.reject',
  'claim.approve',
  'claim.reject',
  'team_application.approve',
  'team_application.reject',
  'signing.create',
  'signing.cancel',
  'signing.approve',
  'signing.reject',
  'release.request', // trades.go
  'release.cancel',
  'release.approve',
  'release.reject',
  'trade.offer',
  'trade.accept',
  'trade.decline',
  'trade.cancel',
  'trade.approve',
  'trade.reject',
  'riot_id.request',
  'riot_id.approve',
  'riot_id.reject',
  'admin.grant',
  'admin.revoke',
  'team.logo.upload', // teamlogos.go
  'team.logo.remove',
  'tournament.code', // tournament.go
  'test_game.create',
  'test_game.delete',
  'test_game.match',
  'test_game.code',
  'team.create', // league/teams.go
  'team.edit',
  'team.remove',
  'team.withdraw',
  'roster.release',
  'tavern.tickets', // admin.go: the tavern
  'tavern.access',
  'tavern.guest',
] as const

const isAction = (action: string): action is (typeof ACTIONS)[number] => ACTIONS.some((a) => a === action)

interface Props {
  entries: AuditEntry[]
  season: Season
  teams: Map<number, Team>
  rosters: Roster[] // names the players entries point at
}

// The latest panel writes, newest first (design-manual → Panels, Activity).
export function Activity({ entries, season, teams, rosters }: Props) {
  const { t, i18n } = useTranslation('admin')
  const { t: tc } = useTranslation()
  const lng = i18n.language
  const when = (iso: string) => formatDateTime(iso, lng, season.timezone)
  const nicknames = new Map(rosters.flatMap((r) => r.players.map((p) => [p.id, p.nickname] as const)))

  // What an entry acted on: a series by its stage and teams, a team, a
  // player by nickname; others by their number.
  function subject(entry: AuditEntry): string {
    const [kind, raw] = entry.subject.split(':')
    const id = Number(raw)
    if (kind === 'series') {
      const found = findSeries(season, id)
      if (!found) return t('audit.subject.series', { id })
      const tag = (team: number | null) => (team === null ? '?' : (teams.get(team)?.tag ?? '?'))
      return `${stageTitle(tc, found.stage)} · ${tag(found.series.teamA)} × ${tag(found.series.teamB)}`
    }
    if (kind === 'team') return teams.get(id)?.name ?? t('audit.subject.team', { id })
    if (kind === 'player') return nicknames.get(id) ?? t('audit.subject.player', { id })
    if (kind === 'user') return typeof entry.detail?.name === 'string' ? entry.detail.name : t('audit.subject.user', { id })
    if (kind === 'test_game') return typeof entry.detail?.name === 'string' ? entry.detail.name : t('audit.subject.test_game', { id })
    return t('audit.subject.other', { id })
  }

  // The values written, in a few words, where they say something.
  function detail(entry: AuditEntry): string | null {
    const d = entry.detail ?? {}
    const n = (x: unknown) => formatNumber(Number(x), lng)
    const tag = (x: unknown) => teams.get(Number(x))?.tag ?? '?'
    // A pairings change: the matchup it had; a removed series: its own.
    if (typeof d.previousA === 'number') return t('audit.was', { a: tag(d.previousA), b: tag(d.previousB) })
    if (entry.action === 'series.remove') return `${tag(d.teamA)} × ${tag(d.teamB)}`
    // A series game with its match ID or the code made for it.
    if (typeof d.game === 'number') {
      const value = typeof d.matchId === 'string' ? d.matchId : typeof d.code === 'string' ? d.code : null
      return value === null ? n(d.game) : `${n(d.game)} · ${value}`
    }
    if (typeof d.matchId === 'string') return d.matchId
    if (typeof d.code === 'string') return d.code
    if (typeof d.forfeit === 'number') return t('score.noShow', { team: teams.get(d.forfeit)?.tag ?? '?' })
    if (d.doubleWalkover === true) return t('score.bothNoShow')
    if (d.scoreA !== undefined && d.scoreB !== undefined) return `${n(d.scoreA)}–${n(d.scoreB)}`
    if ('scheduledAt' in d) return typeof d.scheduledAt === 'string' ? when(d.scheduledAt) : t('audit.noTime')
    if (typeof d.grade === 'number') return n(d.grade)
    if (typeof d.amount === 'number' && entry.action === 'player.krakens')
      return `${d.amount > 0 ? '+' : ''}${n(d.amount)}${typeof d.reason === 'string' && d.reason ? ` · ${d.reason}` : ''}`
    if (typeof d.nickname === 'string') return d.nickname
    // A team created, edited or removed: its tag and name.
    if (typeof d.tag === 'string' && typeof d.name === 'string') return `${d.tag} · ${d.name}`
    if (typeof d.riotId === 'string') return d.riotId
    if (typeof d.playerId === 'number' || typeof d.player === 'number')
      return nicknames.get(Number(d.playerId ?? d.player)) ?? null
    return null
  }

  if (entries.length === 0) return <p className="text-muted">{t('audit.empty')}</p>

  return (
    <ol className="audit">
      {entries.map((e) => {
        const values = detail(e)
        return (
          <li key={e.id} className="audit__entry">
            <time className="audit__time" dateTime={e.createdAt}>
              {when(e.createdAt)}
            </time>
            <span className="audit__what">
              <span className="audit__who">{e.user.name}</span> {isAction(e.action) ? t(`audit.action.${e.action}`) : e.action}
              {values && <> {values}</>} · {subject(e)}
            </span>
          </li>
        )
      })}
    </ol>
  )
}
