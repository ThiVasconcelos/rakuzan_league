import { type CSSProperties, type ReactNode, useId } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useSearchParams } from 'react-router'
import type { Series, Stage, Team } from '../api'
import { Fixture } from '../components/CalendarFixture'
import { Dialog } from '../components/Dialog'
import { TeamTag } from '../components/TeamTag'
import { formatNumber } from '../format'
import { playerPath } from '../players/card'
import { Ballot } from './Ballot'
import { Countdown } from './Countdown'
import { MvpMark } from './MvpMark'
import { type Poll, usePolls } from './polls'

// The open ballot lives in the URL (?mvp=<poll id>): a shared link opens
// it, and so does the return from Discord after signing in to vote.
const PARAM = 'mvp'

interface Context {
  teams: Map<number, Team>
  timeZone: string
}

// A played series' poll: the last row of its card (design-manual → MVP poll).
export function SeriesMvp({ series, teams, timeZone }: Context & { series: Series }) {
  const { t } = useTranslation('mvp')
  const poll = usePolls().find((p) => p.scope === 'series' && p.seriesId === series.id)
  if (!poll) return null
  const name = (id: number | null) => (id === null ? '' : (teams.get(id)?.name ?? ''))
  return (
    <PollStrip
      poll={poll}
      title={t('title.series')}
      subject={t('calendar.versus', { ns: 'translation', a: name(series.teamA), b: name(series.teamB) })}
      head={<Fixture series={series} teams={teams} timeZone={timeZone} />}
      teams={teams}
      timeZone={timeZone}
    />
  )
}

// A round's poll after its series cards; the final's block carries the
// season's. The semifinal has none: its one series' poll is the stage's.
export function StageMvp({ stage, teams, timeZone }: Context & { stage: Stage }) {
  const { t } = useTranslation('mvp')
  const scope = stage.kind === 'round' ? 'round' : stage.kind === 'final' ? 'season' : undefined
  const poll = usePolls().find((p) => p.scope === scope && (scope === 'season' || p.stageId === stage.id))
  if (!poll) return null
  return (
    <PollStrip
      poll={poll}
      title={scope === 'round' ? t('title.round', { number: stage.number }) : t('title.season')}
      teams={teams}
      timeZone={timeZone}
      order={stage.series.length}
    />
  )
}

interface StripProps extends Context {
  poll: Poll
  title: string
  subject?: string // for screen readers, when the title alone repeats down the page
  head?: ReactNode // atop the ballot: the series' fixture
  order?: number // a stage's card, rising in after its series cards
}

function PollStrip({ poll, title, subject, head, teams, timeZone, order }: StripProps) {
  const { t } = useTranslation('mvp')
  const [params, setParams] = useSearchParams()
  const labelId = useId()
  const open = params.get(PARAM) === String(poll.id)
  const show = (ballot: boolean) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        if (ballot) next.set(PARAM, String(poll.id))
        else next.delete(PARAM)
        return next
      },
      { replace: true },
    )

  const won = (poll.result?.winners.length ?? 0) > 0
  const stage = order !== undefined
  const className = ['mvp-strip', stage && 'mvp-strip--stage', won && 'mvp-strip--won'].filter(Boolean).join(' ')
  let button: [string, string] | null = null
  if (!poll.closed) button = poll.myVote ? ['btn--ghost', t('change')] : ['btn--primary', t('vote')]
  else if (won) button = ['btn--ghost', t('results')]

  return (
    <div className={className} style={stage ? ({ '--i': order } as CSSProperties) : undefined}>
      <MvpMark won={won} />
      <div className="mvp-strip__body">
        <span className="mvp-strip__label" id={labelId}>
          {title}
          {subject && <span className="sr-only"> · {subject}</span>}
        </span>
        <StripLine poll={poll} teams={teams} timeZone={timeZone} />
      </div>
      {button && (
        <button
          className={`btn ${button[0]} btn--sm`}
          type="button"
          aria-haspopup="dialog"
          aria-describedby={labelId}
          onClick={() => show(true)}
        >
          {button[1]}
        </button>
      )}
      {/* The dialog's own close event also fires when the URL closed it. */}
      <Dialog open={open} onClose={() => open && show(false)} title={title} className="ballot">
        {open && <Ballot poll={poll} head={head} teams={teams} timeZone={timeZone} close={() => show(false)} />}
      </Dialog>
    </div>
  )
}

// Open: the viewer's vote and the time left. Closed: the winners, or that
// nobody voted.
function StripLine({ poll, teams, timeZone }: Context & { poll: Poll }) {
  const { t, i18n } = useTranslation('mvp')
  if (!poll.closed) {
    const mine = poll.myVote === undefined ? undefined : nicknameOf(teams, poll.myVote)
    return (
      <span className="mvp-strip__line">
        {poll.myVote !== undefined &&
          (mine ? (
            <span>
              {t('myVote')} <strong>{mine}</strong>
            </span>
          ) : (
            <span>{t('voted')}</span>
          ))}
        <Countdown closesAt={poll.closesAt} timeZone={timeZone} />
      </span>
    )
  }
  const winners = poll.result?.winners ?? []
  if (!poll.result || winners.length === 0)
    return <span className="mvp-strip__line mvp-strip__line--muted">{t('noVotes')}</span>
  const lng = i18n.language
  const total = poll.result.votes
  return (
    <span className="mvp-strip__line">
      {winners.map((w) => {
        const team = teams.get(w.teamId)
        return (
          <Link key={w.playerId} className="mvp-winner" to={playerPath({ id: w.playerId, slug: w.slug })}>
            {team && <TeamTag team={team} />}
            <span className="mvp-winner__name">{w.nickname}</span>
          </Link>
        )
      })}
      <span className="mvp-strip__votes">
        {t(winners.length > 1 ? 'votesEach' : 'votesOf', {
          votes: formatNumber(winners[0].votes ?? 0, lng),
          total: formatNumber(total, lng),
          count: total,
        })}
      </span>
    </span>
  )
}

// The poll list names the viewer's candidate by id; the season's rosters
// name them.
function nicknameOf(teams: Map<number, Team>, playerId: number): string | undefined {
  for (const team of teams.values()) {
    const entry = team.roster.find((r) => r.playerId === playerId)
    if (entry) return entry.nickname
  }
  return undefined
}
