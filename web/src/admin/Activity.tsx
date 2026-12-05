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
  'player.unlink', // accounts.go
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
  'riot_id.request',
  'riot_id.approve',
  'riot_id.reject',
  'admin.grant',
  'admin.revoke',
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
    return t('audit.subject.other', { id })
  }

  // The values written, in a few words, where they say something.
  function detail(entry: AuditEntry): string | null {
    const d = entry.detail ?? {}
    const n = (x: unknown) => formatNumber(Number(x), lng)
    if (typeof d.game === 'number') return typeof d.matchId === 'string' ? `${n(d.game)} · ${d.matchId}` : n(d.game)
    if (typeof d.forfeit === 'number') return t('score.noShow', { team: teams.get(d.forfeit)?.tag ?? '?' })
    if (d.doubleWalkover === true) return t('score.bothNoShow')
    if (d.scoreA !== undefined && d.scoreB !== undefined) return `${n(d.scoreA)}–${n(d.scoreB)}`
    if ('scheduledAt' in d) return typeof d.scheduledAt === 'string' ? when(d.scheduledAt) : t('audit.noTime')
    if (typeof d.nickname === 'string') return d.nickname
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
