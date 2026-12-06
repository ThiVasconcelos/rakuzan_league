import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Icon, type IconName } from '../components/Icon'
import { PLAYERS_PATH } from '../routes'
import { type Requests, type Status, useWhen } from './api'
import { tagStyle } from './teamColor'

// Request statuses on chips (design-manual → Chip): icon + label.
const STATUS_CHIP: Record<Status, { variant: string; icon: IconName }> = {
  pending: { variant: 'chip--accent', icon: 'hourglass' },
  approved: { variant: 'chip--success', icon: 'check' },
  signed: { variant: 'chip--success', icon: 'flag' },
  rejected: { variant: 'chip--warning', icon: 'alert' },
  cancelled: { variant: '', icon: 'cross' },
  accepted: { variant: 'chip--accent', icon: 'hourglass' }, // a trade the other president accepted: the admin decides
  declined: { variant: 'chip--warning', icon: 'cross' },
}

export function StatusChip({ status }: { status: Status }) {
  const { t } = useTranslation('join')
  const { variant, icon } = STATUS_CHIP[status]
  return (
    <span className={`chip ${variant}`}>
      <Icon name={icon} />
      {t(`status.${status}`)}
    </span>
  )
}

interface Row {
  key: string
  tag: { text: string; color?: string }
  title: string
  status: Status
  meta: string
  link?: { to: string; label: string }
}

// "Meus pedidos": every request of the user, newest kind first, with its
// status. Nothing at all before the first one. linked is the user's player:
// an approved request about another one was unlinked by an admin since.
export function RequestList({ requests, linked }: { requests: Requests; linked: number | null }) {
  const { t } = useTranslation('join')
  const when = useWhen(requests.timezone)
  const meta = (r: { createdAt: string; decidedAt: string | null }) =>
    r.decidedAt ? t('requests.decided', { date: when(r.decidedAt) }) : t('requests.sent', { date: when(r.createdAt) })
  // An approved claim or free agent has a player, and their card, while the
  // user stays linked to it.
  const page = (playerId: number) =>
    playerId === linked ? { to: `${PLAYERS_PATH}/${playerId}`, label: t('requests.page') } : undefined

  const rows: Row[] = [
    ...requests.claims.map((c) => ({
      key: `claim-${c.id}`,
      tag: c.team ? { text: c.team.tag, color: c.team.color } : { text: t('requests.freeAgentTag') },
      title: t('requests.claim', { nickname: c.player.nickname }),
      status: c.status,
      meta:
        c.status === 'approved' && c.method
          ? `${meta(c)} · ${t(`requests.method.${c.method}`)}`
          : meta(c),
      link: c.status === 'approved' ? page(c.player.id) : undefined,
    })),
    ...(requests.freeAgent
      ? [
          {
            key: 'free-agent',
            tag: { text: t('requests.freeAgentTag') },
            title: t('requests.freeAgent', { nickname: requests.freeAgent.player.nickname }),
            status: requests.freeAgent.status,
            meta: meta(requests.freeAgent),
            link:
              requests.freeAgent.status === 'approved' || requests.freeAgent.status === 'signed'
                ? page(requests.freeAgent.player.id)
                : undefined,
          },
        ]
      : []),
    ...requests.teamApplications.map((a) => ({
      key: `team-${a.id}`,
      tag: { text: a.tag, color: a.color },
      title: t('requests.team', { name: a.name }),
      status: a.status,
      meta: meta(a),
    })),
  ]
  if (rows.length === 0) return null

  return (
    <section className="join-requests" aria-labelledby="join-requests-title">
      <h2 className="join-flow__title" id="join-requests-title">
        {t('requests.title')}
      </h2>
      <ul className="request-list">
        {rows.map((row) => (
          <li key={row.key} className="request">
            <span className="tag" style={row.tag.color ? tagStyle(row.tag.color) : undefined} aria-hidden="true">
              {row.tag.text}
            </span>
            <div className="request__body">
              <p className="request__title">{row.title}</p>
              <p className="request__meta">{row.meta}</p>
            </div>
            <StatusChip status={row.status} />
            {row.link && (
              <Link className="btn btn--ghost btn--sm request__action" to={row.link.to}>
                {row.link.label}
              </Link>
            )}
          </li>
        ))}
      </ul>
    </section>
  )
}
