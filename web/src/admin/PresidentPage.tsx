import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Season } from '../api'
import { TeamTag } from '../components/TeamTag'
import { zonedParts } from '../dates'
import { StatusChip } from '../join/RequestList'
import type { PlayerSummary } from '../players/api'
import { PLAYERS_PATH } from '../routes'
import { getSeason, type PresidentPanel, president, type Signing, useLoad, useRefreshing } from './api'
import { workOrder } from './model'
import { useAction } from './action'
import { ActionStatus, LoadError, PanelHead, PanelPage, Refused } from './Panel'
import { RosterEditor } from './RosterEditor'
import { SeriesEditor } from './SeriesEditor'
import { Trades } from './Trades'

// The president panel (design-manual → Panels): a team's president
// confirms the team's series, keeps its roster and signs free agents.
export default function PresidentPage() {
  return <PanelPage>{() => <PresidentGate />}</PanelPage>
}

// Who presides a team shows from the API: anyone else is told who the page
// is for.
function PresidentGate() {
  const { t } = useTranslation('admin')
  const [panel, reloadPanel] = useLoad(president.panel)
  useRefreshing(reloadPanel) // the other presidents' words and offers arrive without a reload
  const [season, reloadSeason] = useLoad(getSeason)

  if (panel.status === 'error')
    return panel.code === 'not_president' ? (
      <Refused message={t('gate.notPresident')} />
    ) : (
      <LoadError code={panel.code} retry={reloadPanel} />
    )
  if (season.status === 'error') return <LoadError code={season.code} retry={reloadSeason} />
  if (panel.status === 'loading' || season.status === 'loading')
    return (
      <p className="status-screen" role="status">
        {t('gate.loading')}
      </p>
    )
  return (
    <PresidentPanelView
      panel={panel.value}
      season={season.value}
      onSaved={async () => {
        await Promise.all([reloadPanel(), reloadSeason()])
      }}
    />
  )
}

interface ViewProps {
  panel: PresidentPanel
  season: Season
  onSaved: () => Promise<void>
}

function PresidentPanelView({ panel, season, onSaved }: ViewProps) {
  const { t } = useTranslation('admin')
  const teams = useMemo(() => new Map(season.teams.map((team) => [team.id, team])), [season.teams])
  const [today] = useState(() => zonedParts(new Date(), season.timezone).date)
  const team = teams.get(panel.team.team.id)
  if (!team) return <Refused message={t('gate.notPresident')} />
  const stages = workOrder(season.stages, today)
    .map((stage) => ({ stage, series: stage.series.filter((s) => s.teamA === team.id || s.teamB === team.id) }))
    .filter(({ series }) => series.length > 0)
  // The series to work on opens: the first without a result, in work order.
  const next = stages.flatMap(({ series }) => series).find((s) => s.scoreA === null)?.id

  return (
    <>
      <PanelHead role={t('president.role')} title={t('president.title')}>
        <p className="panel-head__team">
          <TeamTag team={team} />
          {team.name}
        </p>
      </PanelHead>
      <div className="panel-stack">
        <section className="panel-stage" aria-labelledby="president-series">
          <h2 className="panel-stage__title" id="president-series">
            {t('president.series')}
          </h2>
          <p className="text-muted">{t('president.seriesHint')}</p>
          {stages.map(({ stage, series }) =>
            series.map((s) => (
              <SeriesEditor
                key={s.id}
                mode="president"
                season={season}
                stage={stage}
                series={s}
                teams={teams}
                words={panel.confirmations.filter((w) => w.seriesId === s.id)}
                myTeam={team.id}
                initiallyOpen={s.id === next}
                onSaved={onSaved}
              />
            )),
          )}
        </section>
        <RosterEditor mode="president" roster={panel.team} team={team} releases={panel.releases} onSaved={onSaved} />
        <FreeAgents panel={panel} onSaved={onSaved} />
        <Trades panel={panel} teams={teams} myTeam={team} onSaved={onSaved} />
      </div>
    </>
  )
}

// The free agent board with a Sign button each, then the team's signings.
function FreeAgents({ panel, onSaved }: { panel: PresidentPanel; onSaved: () => Promise<void> }) {
  const { t } = useTranslation('admin')
  const [board, reloadBoard] = useLoad(president.freeAgents)
  const pendingFor = new Set(panel.signings.filter((g) => g.status === 'pending').map((g) => g.player.id))
  const reload = async () => {
    await Promise.all([onSaved(), reloadBoard()])
  }

  return (
    <section className="panel-stage" aria-labelledby="president-free-agents">
      <h2 className="panel-stage__title" id="president-free-agents">
        {t('signings.title')}
      </h2>
      <p className="text-muted">{t(panel.competitionRunning ? 'signings.whileRunning' : 'signings.final')}</p>
      {board.status === 'error' ? (
        <LoadError code={board.code} retry={reloadBoard} />
      ) : board.status === 'loading' ? (
        <p role="status">{t('gate.loading')}</p>
      ) : board.value.length === 0 ? (
        <p className="text-muted">{t('signings.empty')}</p>
      ) : (
        <ul className="request-list">
          {board.value.map((p) => (
            <FreeAgentRow key={p.id} player={p} pending={pendingFor.has(p.id)} onSigned={reload} />
          ))}
        </ul>
      )}
      {panel.signings.length > 0 && (
        <>
          <h3 className="queue-group__title">{t('signings.mine')}</h3>
          <ul className="request-list">
            {panel.signings.map((g) => (
              <SigningRow key={g.id} signing={g} onCancelled={reload} />
            ))}
          </ul>
        </>
      )}
    </section>
  )
}

function FreeAgentRow({ player: p, pending, onSigned }: { player: PlayerSummary; pending: boolean; onSigned: () => Promise<void> }) {
  const { t } = useTranslation('admin')
  const [action, run] = useAction()
  return (
    <li className="request">
      <span className="tag" aria-hidden="true">
        {p.nickname.slice(0, 2).toUpperCase()}
      </span>
      <div className="request__body">
        <Link className="request__title member__name" to={`${PLAYERS_PATH}/${p.id}-${p.slug}`}>
          {p.nickname}
        </Link>
        <p className="request__meta">{p.riotId ?? t('roster.noRiotId')}</p>
        <ActionStatus action={action} />
      </div>
      <button
        className="btn btn--primary btn--sm request__action"
        type="button"
        disabled={pending || action.busy !== null}
        aria-busy={action.busy !== null}
        onClick={async () => {
          if (await run('sign', () => president.sign(p.id), (g: Signing) => t(`signings.done.${g.status === 'pending' ? 'pending' : 'final'}`, { nickname: p.nickname })))
            await onSigned()
        }}
      >
        {t(pending ? 'signings.waiting' : 'signings.sign')}
      </button>
    </li>
  )
}

function SigningRow({ signing: g, onCancelled }: { signing: Signing; onCancelled: () => Promise<void> }) {
  const { t } = useTranslation('admin')
  const [action, run] = useAction()
  return (
    <li className="request">
      <span className="tag" aria-hidden="true">
        {g.player.nickname.slice(0, 2).toUpperCase()}
      </span>
      <div className="request__body">
        <p className="request__title">{g.player.nickname}</p>
        <p className="request__meta">{g.player.riotId ?? t('roster.noRiotId')}</p>
        <ActionStatus action={action} />
      </div>
      <StatusChip status={g.status} />
      {g.status === 'pending' && (
        <button
          className="btn btn--ghost btn--sm request__action"
          type="button"
          aria-busy={action.busy !== null}
          disabled={action.busy !== null}
          onClick={async () => {
            if (await run('cancel', () => president.cancelSigning(g.id), t('signings.cancelled'))) await onCancelled()
          }}
        >
          {t('signings.cancel')}
        </button>
      )}
    </li>
  )
}
