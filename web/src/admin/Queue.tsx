import { type ReactNode, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { formatNumber } from '../format'
import { Link } from 'react-router'
import type { Season, Team } from '../api'
import { Icon } from '../components/Icon'
import { type TeamRef, useWhen } from '../join/api'
import { tagStyle } from '../join/teamColor'
import { stageTitle } from '../season'
import { admin, codeOf, type ErrorCode, type Queue as QueueData, type Verb } from './api'
import { disputed, findSeries } from './model'

interface Props {
  queue: QueueData
  season: Season
  teams: Map<number, Team>
  seriesLink: (seriesId: number) => string // the series editor with the series open
  reload: () => Promise<void>
}

// Everything waiting for an admin, one group per kind (design-manual →
// Panels, Queue).
export function Queue({ queue, season, teams, seriesLink, reload }: Props) {
  const { t, i18n } = useTranslation('admin')
  const [last, setLast] = useState<string | null>(null) // the latest decision, said once the item left
  const { t: tc } = useTranslation()
  const when = useWhen(season.timezone)
  const sent = (iso: string) => t('queue.sent', { date: when(iso) })
  const disputes = disputed(queue.confirmations)
  const groups: { key: string; title: string; items: Item[] }[] = [
    {
      key: 'claims',
      title: t('queue.claims'),
      items: queue.claims.map((c) => ({
        key: `claim-${c.id}`,
        team: c.team,
        initials: c.player.nickname,
        title: t('queue.claim', { user: c.user.name, nickname: c.player.nickname }),
        meta: [
          c.requestedRiotId ? t('queue.requestedRiotId', { riotId: c.requestedRiotId }) : (c.player.riotId ?? t('queue.noRiotId')),
          c.team?.name,
          c.proven ? t('queue.proven') : null,
          sent(c.createdAt),
        ],
        decide: (verb) => admin.decide('claims', c.id, verb),
      })),
    },
    {
      key: 'freeAgents',
      title: t('queue.freeAgents'),
      items: queue.freeAgents.map((f) => ({
        key: `free-agent-${f.player.id}`,
        initials: f.player.nickname,
        title: f.user
          ? t('queue.freeAgent', { user: f.user.name, nickname: f.player.nickname })
          : t('queue.freeAgentNoUser', { nickname: f.player.nickname }),
        meta: [f.player.riotId ?? t('queue.noRiotId'), f.proven ? t('queue.proven') : null, sent(f.createdAt)],
        decide: (verb) => admin.decide('free-agents', f.player.id, verb),
      })),
    },
    {
      key: 'teamApplications',
      title: t('queue.teamApplications'),
      items: queue.teamApplications.map((a) => ({
        key: `application-${a.id}`,
        team: a,
        title: t('queue.teamApplication', { user: a.user.name, name: a.name, tag: a.tag }),
        meta: [t('queue.players', { count: a.players.length }), sent(a.createdAt)],
        more: (
          <details className="request__more">
            <summary>{t('queue.seePlayers', { count: a.players.length })}</summary>
            <ul>
              {a.players.map((p) => (
                <li key={p.riotId}>
                  {p.nickname} · {p.riotId} · {tc(`position.${p.position}`)}
                </li>
              ))}
            </ul>
            <p>{t('queue.teamApplicationNote')}</p>
          </details>
        ),
        decide: (verb) => admin.decide('team-applications', a.id, verb),
      })),
    },
    {
      key: 'signings',
      title: t('queue.signings'),
      items: queue.signings.map((g) => ({
        key: `signing-${g.id}`,
        team: g.team,
        title: t('queue.signing', { team: g.team.name, nickname: g.player.nickname }),
        meta: [g.user && t('queue.by', { name: g.user.name }), sent(g.createdAt)],
        decide: (verb) => admin.decide('signings', g.id, verb),
      })),
    },
    {
      key: 'releases',
      title: t('queue.releases'),
      items: queue.releases.map((l) => ({
        key: `release-${l.id}`,
        team: l.team,
        title: t('queue.release', { team: l.team.name, nickname: l.player.nickname }),
        meta: [l.user && t('queue.by', { name: l.user.name }), sent(l.createdAt)],
        decide: (verb) => admin.decide('releases', l.id, verb),
      })),
    },
    {
      key: 'trades',
      title: t('queue.trades'),
      items: queue.trades.map((d) => ({
        key: `trade-${d.id}`,
        team: d.from,
        title:
          t('queue.trade', { from: d.from.name, offered: d.offered.nickname, to: d.to.name, wanted: d.wanted.nickname }) +
          (d.krakens > 0 ? ` ${t('trades.row.krakens', { n: formatNumber(d.krakens, i18n.language) })}` : ''),
        meta: [d.user && t('queue.by', { name: d.user.name }), t('queue.tradeAccepted'), sent(d.createdAt)],
        decide: (verb) => admin.decide('trades', d.id, verb),
      })),
    },
    {
      key: 'proposals',
      title: t('queue.proposals'),
      items: queue.proposals.map((p) => ({
        key: `proposal-${p.team.id}-${p.id}`,
        team: p.team,
        title: t('queue.proposal', { team: p.team.name, nickname: p.nickname }),
        meta: [
          p.riotId ?? t('queue.noRiotId'),
          p.position ? tc(`position.${p.position}`) : undefined,
          p.proposedBy && t('queue.by', { name: p.proposedBy.name }),
          p.proposedAt ? sent(p.proposedAt) : undefined,
        ],
        decide: (verb) => admin.decideProposal(p.team.id, p.id, verb),
      })),
    },
    {
      key: 'riotIds',
      title: t('queue.riotIds'),
      items: queue.riotIds.map((r) => ({
        key: `riot-id-${r.id}`,
        team: r.team,
        title: t('queue.riotId', { nickname: r.player.nickname, riotId: r.riotId }),
        meta: [
          r.player.riotId ? t('queue.riotIdNow', { riotId: r.player.riotId }) : t('queue.noRiotId'),
          r.user && t('queue.by', { name: r.user.name }),
          sent(r.createdAt),
        ],
        decide: (verb) => admin.decide('riot-ids', r.id, verb),
      })),
    },
  ]
  const total = groups.reduce((n, g) => n + g.items.length, 0) + disputes.length

  // The live region stays mounted so the decision is read out; the notice
  // shows it until the next one.
  const lastLine = (
    <>
      <p className="sr-only" role="status">
        {last}
      </p>
      {last && (
        <p className="notice notice--success panel-notice" aria-hidden="true">
          {last}
        </p>
      )}
    </>
  )
  if (total === 0)
    return (
      <div className="panel-stack">
        {lastLine}
        <p className="text-muted">{t('queue.empty')}</p>
      </div>
    )

  return (
    <div className="panel-stack">
      {lastLine}
      {disputes.length > 0 && (
        <section className="queue-group" aria-labelledby="queue-disputes">
          <h2 className="queue-group__title" id="queue-disputes">
            {t('queue.disputes')} <span className="chip">{disputes.length}</span>
          </h2>
          <ul className="request-list">
            {disputes.map(({ seriesId, kind }) => {
              const found = findSeries(season, seriesId)
              const a = found?.series.teamA == null ? undefined : teams.get(found.series.teamA)
              const b = found?.series.teamB == null ? undefined : teams.get(found.series.teamB)
              return (
                <li key={`${seriesId}-${kind}`} className="request">
                  <span className="tag" aria-hidden="true">
                    <Icon name="alert" />
                  </span>
                  <div className="request__body">
                    <p className="request__title">
                      {t(`queue.dispute.${kind}`, { a: a?.tag ?? '', b: b?.tag ?? '' })}
                    </p>
                    <p className="request__meta">{found && stageTitle(tc, found.stage)}</p>
                  </div>
                  <Link className="btn btn--primary btn--sm request__action" to={seriesLink(seriesId)}>
                    {t('queue.settle')}
                  </Link>
                </li>
              )
            })}
          </ul>
        </section>
      )}
      {groups
        .filter((g) => g.items.length > 0)
        .map((g) => (
          <section key={g.key} className="queue-group" aria-labelledby={`queue-${g.key}`}>
            <h2 className="queue-group__title" id={`queue-${g.key}`}>
              {g.title} <span className="chip">{g.items.length}</span>
            </h2>
            <ul className="request-list">
              {g.items.map(({ key, ...item }) => (
                <QueueItem
                  key={key}
                  {...item}
                  onDone={async (verb) => {
                    setLast(t(verb === 'approve' ? 'decided.approvedLine' : 'decided.rejectedLine', { what: item.title }))
                    await reload()
                  }}
                />
              ))}
            </ul>
          </section>
        ))}
    </div>
  )
}

interface Item {
  key: string
  team?: Pick<TeamRef, 'tag' | 'color'> | null
  initials?: string // shown without a team
  title: string
  meta: (string | null | undefined)[]
  more?: ReactNode
  decide: (verb: Verb) => Promise<void>
}

// One request with Approve and Reject. Deciding is optimistic: the outcome
// shows at once and the buttons come back if the server refuses; once
// through, onDone reloads the queue and the item leaves.
function QueueItem({ team, initials, title, meta, more, decide, onDone }: Omit<Item, 'key'> & { onDone: (verb: Verb) => Promise<void> }) {
  const { t } = useTranslation('admin')
  const [state, setState] = useState<{ verb: Verb; error?: ErrorCode } | null>(null)

  async function act(verb: Verb) {
    setState({ verb })
    try {
      await decide(verb)
    } catch (err) {
      setState({ verb, error: codeOf(err) })
      return
    }
    await onDone(verb)
  }

  const settled = state !== null && state.error === undefined
  return (
    <li className="request">
      <span className="tag" style={team ? tagStyle(team.color) : undefined} aria-hidden="true">
        {team ? team.tag : (initials ?? '').slice(0, 2).toUpperCase()}
      </span>
      <div className="request__body">
        <p className="request__title">{title}</p>
        <p className="request__meta">{meta.filter(Boolean).join(' · ')}</p>
        {more}
        {state?.error && (
          <p className="panel-status panel-status--error" role="alert">
            <Icon name="alert" />
            {t(`errors.${state.error}`)}
          </p>
        )}
      </div>
      {settled ? (
        <span className={state.verb === 'approve' ? 'chip chip--success' : 'chip chip--warning'} role="status">
          <Icon name={state.verb === 'approve' ? 'check' : 'cross'} />
          {t(state.verb === 'approve' ? 'decided.approved' : 'decided.rejected')}
        </span>
      ) : (
        <div className="request__action panel-actions">
          <button className="btn btn--primary btn--sm" type="button" onClick={() => act('approve')}>
            {t('decide.approve')}
          </button>
          <button className="btn btn--danger btn--sm" type="button" onClick={() => act('reject')}>
            {t('decide.reject')}
          </button>
        </div>
      )}
    </li>
  )
}
