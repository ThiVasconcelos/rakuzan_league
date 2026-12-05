import { type CSSProperties, type ReactNode, useEffect, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Team } from '../api'
import { DiscordMark } from '../auth/DiscordMark'
import { rememberSignInPage, SIGN_IN_URL, useMe } from '../auth/useMe'
import { Icon } from '../components/Icon'
import { TeamTag } from '../components/TeamTag'
import { formatNumber } from '../format'
import { playerPath } from '../players/card'
import { Countdown } from './Countdown'
import { MvpMark } from './MvpMark'
import { type Candidate, type ErrorCode, errorOf, fetchPoll, type Poll, type PollDetail, reloadPolls, vote } from './polls'

type Load = { status: 'loading' } | { status: 'error'; code: ErrorCode } | { status: 'ready'; poll: PollDetail }

// What the last vote did: saved for whom, or why not.
type Outcome = { saved: string } | { code: ErrorCode }

interface Props {
  poll: Poll // as the strip has it: the ballot reads its candidates
  head?: ReactNode
  teams: Map<number, Team>
  timeZone: string
  close: () => void
}

// The poll's dialog body (design-manual → MVP poll): the candidates, a vote
// button on each while the poll is open, every one's votes once closed.
export function Ballot({ poll, head, teams, timeZone, close }: Props) {
  const { t, i18n } = useTranslation('mvp')
  const [me] = useMe()
  const [load, setLoad] = useState<Load>({ status: 'loading' })
  const [attempt, setAttempt] = useState(0)
  const [busy, setBusy] = useState<number | null>(null) // the candidate a vote is on its way for
  const [outcome, setOutcome] = useState<Outcome | null>(null)

  // Read again when the poll closes meanwhile: its result comes out.
  useEffect(() => {
    let live = true
    fetchPoll(poll.id).then(
      (detail) => live && setLoad({ status: 'ready', poll: detail }),
      (err: unknown) => live && setLoad({ status: 'error', code: errorOf(err).code }),
    )
    return () => {
      live = false
    }
  }, [poll.id, poll.closed, attempt])

  async function choose(candidate: Candidate) {
    if (busy !== null) return
    setBusy(candidate.playerId)
    setOutcome(null)
    try {
      setLoad({ status: 'ready', poll: await vote(poll.id, candidate.playerId) })
      setOutcome({ saved: candidate.nickname })
    } catch (err) {
      const { code } = errorOf(err)
      setOutcome({ code })
      // Closed meanwhile: show the result, here and on the strip.
      if (code === 'poll_closed') void reloadPolls()
    }
    setBusy(null)
  }

  const detail = load.status === 'ready' ? load.poll : null
  const closed = detail?.closed ?? poll.closed
  const voter = !closed && me.status === 'signedIn'
  const total = detail?.result?.votes ?? poll.result?.votes ?? 0

  return (
    <>
      <div className={load.status === 'loading' ? 'ballot__body ballot__body--loading' : 'ballot__body'}>
        <div className="ballot__head">
          {head}
          {closed ? (
            <p className="ballot__meta">
              {t('ballot.closed', { count: total, total: formatNumber(total, i18n.language) })}
            </p>
          ) : (
            <>
              <p className="ballot__meta">
                <Countdown closesAt={poll.closesAt} timeZone={timeZone} />
              </p>
              <p className="ballot__note">{t('ballot.hidden')}</p>
            </>
          )}
        </div>
        {!closed && (me.status === 'signedOut' || me.status === 'unavailable') && (
          <SignInGate available={me.status === 'signedOut'} />
        )}
        {load.status === 'loading' && <SkeletonRows />}
        {load.status === 'error' && (
          <div>
            <p className="field__error" role="alert">
              {t(`errors.${load.code}`)}
            </p>
            <div className="dialog__actions">
              <button
                className="btn btn--ghost btn--sm"
                type="button"
                onClick={() => {
                  setLoad({ status: 'loading' })
                  setAttempt((n) => n + 1)
                }}
              >
                {t('state.retry', { ns: 'translation' })}
              </button>
            </div>
          </div>
        )}
        {detail && (
          <ul className="ballot__list" aria-label={t('ballot.candidates')}>
            {(closed ? byVotes(detail.candidates) : detail.candidates).map((c, i, all) => (
              <Row
                key={c.playerId}
                candidate={c}
                team={teams.get(c.teamId)}
                poll={detail}
                teamStart={!closed && i > 0 && all[i - 1].teamId !== c.teamId}
                onVote={voter ? () => void choose(c) : undefined}
                busy={busy === c.playerId}
              />
            ))}
          </ul>
        )}
      </div>
      {voter && (
        <p className="ballot__status" role="status">
          {outcome &&
            ('saved' in outcome ? (
              <span className="panel-status">
                <Icon name="check" />
                {t('ballot.saved', { name: outcome.saved })}
              </span>
            ) : (
              <span className="panel-status panel-status--error">
                <Icon name="alert" />
                {t(`errors.${outcome.code}`)}
              </span>
            ))}
        </p>
      )}
      <div className="dialog__actions">
        <button className="btn btn--ghost" type="button" onClick={close}>
          {t('ballot.close')}
        </button>
      </div>
    </>
  )
}

// Most voted first; a tie keeps the ballot's team order.
const byVotes = (candidates: Candidate[]) => candidates.toSorted((a, b) => (b.votes ?? 0) - (a.votes ?? 0))

interface RowProps {
  candidate: Candidate
  team?: Team
  poll: PollDetail
  teamStart: boolean // the first of its team after another team's
  onVote?: () => void // open and signed in
  busy: boolean
}

function Row({ candidate: c, team, poll, teamStart, onVote, busy }: RowProps) {
  const { t, i18n } = useTranslation('mvp')
  const mine = poll.myVote === c.playerId
  const winner = poll.result?.winners.some((w) => w.playerId === c.playerId) ?? false
  const className = [
    'ballot-row',
    teamStart && 'ballot-row--team',
    !poll.closed && mine && 'ballot-row--chosen',
    winner && 'ballot-row--winner',
  ]
    .filter(Boolean)
    .join(' ')
  const position = c.position && t(`position.${c.position}`, { ns: 'translation' })
  const votes = c.votes ?? 0
  const total = poll.result?.votes ?? 0

  return (
    <li className={className}>
      {team && <TeamTag team={team} />}
      <span className="ballot-row__who">
        <Link className="ballot-row__name" to={playerPath({ id: c.playerId, slug: c.slug })}>
          {c.nickname}
        </Link>
        <span className="ballot-row__meta">
          {[position, team?.name].filter(Boolean).join(' · ')}
          {poll.closed && mine && (
            <span className="ballot-row__mine">
              <Icon name="check" />
              {t('ballot.yourVote')}
            </span>
          )}
        </span>
      </span>
      {onVote && (
        <button
          className="btn btn--ghost btn--sm ballot-row__action ballot-row__vote"
          type="button"
          aria-pressed={mine}
          aria-busy={busy}
          aria-label={t(mine ? 'ballot.yourVoteFor' : 'ballot.voteFor', { name: c.nickname })}
          onClick={mine ? undefined : onVote}
        >
          {mine && <Icon name="check" />}
          {t(mine ? 'ballot.yourVote' : 'ballot.vote')}
        </button>
      )}
      {poll.closed && (
        <>
          <span className="ballot-row__votes ballot-row__action">
            {winner && <MvpMark won />}
            {winner && <span className="sr-only">{`${t('ballot.winner')} `}</span>}
            {t('ballot.votes', { count: votes, votes: formatNumber(votes, i18n.language) })}
          </span>
          {votes > 0 && (
            <span className="ballot-row__bar" style={{ '--share': votes / total } as CSSProperties} aria-hidden="true" />
          )}
        </>
      )}
    </li>
  )
}

// Signed out (or sign-in down), before the candidates: why, and the way in.
function SignInGate({ available }: { available: boolean }) {
  const { t } = useTranslation('mvp')
  const titleId = useId()
  return (
    <section className="ballot__gate" aria-labelledby={titleId}>
      <h3 className="ballot__gate-title" id={titleId}>
        {t('gate.title')}
      </h3>
      <p>{t(available ? 'gate.body' : 'gate.unavailable')}</p>
      {available && (
        <a className="btn btn--primary" href={SIGN_IN_URL} onClick={rememberSignInPage}>
          <DiscordMark />
          {t('signIn', { ns: 'auth' })}
        </a>
      )}
    </section>
  )
}

// The ballot's shape while its candidates load.
function SkeletonRows() {
  const { t } = useTranslation()
  return (
    <div aria-busy="true">
      {[0, 1, 2, 3].map((i) => (
        <div key={i} className="ballot-row" aria-hidden="true">
          <span className="skeleton skeleton--tag" />
          <span className="ballot-row__who">
            <span className="skeleton skeleton--name" />
          </span>
          <span className="skeleton skeleton--chip ballot-row__action" />
        </div>
      ))}
      <span className="sr-only" role="status">
        {t('state.loading')}
      </span>
    </div>
  )
}
