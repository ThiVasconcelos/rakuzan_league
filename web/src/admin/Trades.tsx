import { type FormEvent, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Team } from '../api'
import { StatusChip } from '../join/RequestList'
import { tagStyle } from '../join/teamColor'
import { usePlayers } from '../players/api'
import { useAction } from './action'
import { type PresidentPanel, president, type Trade } from './api'
import { ActionStatus } from './Panel'

interface Props {
  panel: PresidentPanel
  teams: Map<number, Team> // the season's teams
  myTeam: Team
  onSaved: () => Promise<void>
}

// Trades between presidents (docs/league_rules.md, Panels; the user,
// 2026-12-06): offer one of your players for another team's; that team's
// president accepts or declines, and an accepted trade waits for the
// admin. Offers made to the team come first, then the team's offers and
// their outcome.
export function Trades({ panel, teams, myTeam, onSaved }: Props) {
  const { t } = useTranslation('admin')
  const received = panel.trades.filter((d) => d.to.id === myTeam.id && d.status === 'pending')
  const others = panel.trades.filter((d) => !received.includes(d))
  return (
    <section className="panel-stage" aria-labelledby="president-trades">
      <h2 className="panel-stage__title" id="president-trades">
        {t('trades.title')}
      </h2>
      <p className="text-muted">{t('trades.intro')}</p>
      {received.length > 0 && (
        <>
          <h3 className="queue-group__title">
            {t('trades.received')} <span className="chip">{received.length}</span>
          </h3>
          <ul className="request-list">
            {received.map((d) => (
              <TradeRow key={d.id} trade={d} myTeam={myTeam} onChanged={onSaved} />
            ))}
          </ul>
        </>
      )}
      <OfferForm panel={panel} teams={teams} myTeam={myTeam} onSent={onSaved} />
      {others.length > 0 && (
        <>
          <h3 className="queue-group__title">{t('trades.mine')}</h3>
          <ul className="request-list">
            {others.map((d) => (
              <TradeRow key={d.id} trade={d} myTeam={myTeam} onChanged={onSaved} />
            ))}
          </ul>
        </>
      )}
    </section>
  )
}

// The offer: one of the team's approved players (never the president) for
// a player of another team of the season.
function OfferForm({ panel, teams, myTeam, onSent }: { panel: PresidentPanel; teams: Map<number, Team>; myTeam: Team; onSent: () => Promise<void> }) {
  const { t } = useTranslation('admin')
  const id = useId()
  const [list] = usePlayers()
  const [playerId, setPlayerId] = useState('')
  const [toTeamId, setToTeamId] = useState('')
  const [forPlayerId, setForPlayerId] = useState('')
  const [action, run] = useAction()
  const mine = panel.team.players.filter((p) => p.status === 'approved' && !p.president)
  const otherTeams = [...teams.values()].filter((team) => team.id !== myTeam.id)
  const theirs = list.status === 'ready' ? list.value.players.filter((p) => p.team?.id === Number(toTeamId) && !p.president) : []
  const ready = playerId !== '' && toTeamId !== '' && forPlayerId !== ''

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!ready) return
    const offered = mine.find((p) => p.id === Number(playerId))
    const wanted = theirs.find((p) => p.id === Number(forPlayerId))
    const sent = await run(
      'offer',
      () => president.offerTrade(Number(playerId), Number(toTeamId), Number(forPlayerId)),
      t('trades.offer.sent', { offered: offered?.nickname, wanted: wanted?.nickname }),
    )
    if (sent) {
      setPlayerId('')
      setForPlayerId('')
      await onSent()
    }
  }

  return (
    <form className="panel-form trade-offer" aria-label={t('trades.offer.title')} onSubmit={submit}>
      <h3 className="queue-group__title">{t('trades.offer.title')}</h3>
      <div className="trade-offer__fields">
        <div className="field">
          <label className="field__label" htmlFor={`${id}player`}>
            {t('trades.offer.player')}
          </label>
          <select id={`${id}player`} className="input" value={playerId} onChange={(e) => setPlayerId(e.target.value)} required>
            <option value="">{t('trades.offer.choose')}</option>
            {mine.map((p) => (
              <option key={p.id} value={p.id}>
                {p.nickname}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label className="field__label" htmlFor={`${id}team`}>
            {t('trades.offer.team')}
          </label>
          <select
            id={`${id}team`}
            className="input"
            value={toTeamId}
            onChange={(e) => {
              setToTeamId(e.target.value)
              setForPlayerId('')
            }}
            required
          >
            <option value="">{t('trades.offer.choose')}</option>
            {otherTeams.map((team) => (
              <option key={team.id} value={team.id}>
                {team.name}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label className="field__label" htmlFor={`${id}for`}>
            {t('trades.offer.forPlayer')}
          </label>
          <select id={`${id}for`} className="input" value={forPlayerId} onChange={(e) => setForPlayerId(e.target.value)} required disabled={toTeamId === ''}>
            <option value="">{t(toTeamId === '' ? 'trades.offer.teamFirst' : 'trades.offer.choose')}</option>
            {theirs.map((p) => (
              <option key={p.id} value={p.id}>
                {p.nickname}
              </option>
            ))}
          </select>
        </div>
      </div>
      <p className="field__hint" id={`${id}hint`}>
        {t('trades.offer.hint')}
      </p>
      <div className="panel-actions">
        <button className="btn btn--primary btn--sm" type="submit" aria-describedby={`${id}hint`} aria-busy={action.busy !== null} disabled={!ready || action.busy !== null}>
          {t('trades.offer.send')}
        </button>
        <ActionStatus action={action} />
      </div>
    </form>
  )
}

// One trade: the two players and teams, its status, and what this team
// may do with it — answer an offer made to it, or withdraw its own.
function TradeRow({ trade: d, myTeam, onChanged }: { trade: Trade; myTeam: Team; onChanged: () => Promise<void> }) {
  const { t } = useTranslation('admin')
  const [action, run] = useAction()
  const incoming = d.to.id === myTeam.id
  const other = incoming ? d.from : d.to
  const decide = async (key: 'accept' | 'decline' | 'cancel', write: () => Promise<void>, done: string) => {
    if (await run(key, write, done)) await onChanged()
  }
  return (
    <li className="request">
      <span className="tag" style={tagStyle(other.color)} aria-hidden="true">
        {other.tag}
      </span>
      <div className="request__body">
        <p className="request__title">
          {incoming
            ? t('trades.row.incoming', { team: d.from.name, offered: d.offered.nickname, wanted: d.wanted.nickname })
            : t('trades.row.outgoing', { team: d.to.name, offered: d.offered.nickname, wanted: d.wanted.nickname })}
        </p>
        <p className="request__meta">{d.status === 'signed' ? '' : t(`trades.status.${d.status}`)}</p>
        <ActionStatus action={action} />
      </div>
      <StatusChip status={d.status} />
      <div className="request__action panel-actions">
        {incoming && d.status === 'pending' && (
          <>
            <button
              className="btn btn--primary btn--sm"
              type="button"
              aria-busy={action.busy === 'accept'}
              disabled={action.busy !== null}
              onClick={() => decide('accept', () => president.answerTrade(d.id, true), t('trades.accepted'))}
            >
              {t('trades.accept')}
            </button>
            <button
              className="btn btn--ghost btn--sm"
              type="button"
              aria-busy={action.busy === 'decline'}
              disabled={action.busy !== null}
              onClick={() => decide('decline', () => president.answerTrade(d.id, false), t('trades.declined'))}
            >
              {t('trades.decline')}
            </button>
          </>
        )}
        {!incoming && (d.status === 'pending' || d.status === 'accepted') && (
          <button
            className="btn btn--ghost btn--sm"
            type="button"
            aria-busy={action.busy === 'cancel'}
            disabled={action.busy !== null}
            onClick={() => decide('cancel', () => president.cancelTrade(d.id), t('trades.cancelled'))}
          >
            {t('trades.cancel')}
          </button>
        )}
      </div>
    </li>
  )
}
