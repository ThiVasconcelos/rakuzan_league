import { useLayoutEffect, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import type { Season, Team } from '../api'
import { TeamTag } from '../components/TeamTag'
import { zonedParts } from '../dates'
import { formatDay } from '../format'
import { ADMIN_PATH } from '../routes'
import { stageTitle } from '../season'
import { Activity } from './Activity'
import { Admins } from './Admins'
import {
  admin,
  type AuditEntry,
  type Confirmation,
  getSeason,
  type Loadable,
  type Member,
  type TavernAccessBoard,
  type TicketBoard,
  type Queue as QueueData,
  type Roster,
  type Tournament,
  useLoad, useRefreshing,
} from './api'
import { PairingsEditor } from './PairingsEditor'
import { LoadError, PanelHead, PanelPage, Refused } from './Panel'
import { disputed, workOrder } from './model'
import { Queue } from './Queue'
import { RosterEditor } from './RosterEditor'
import { SeriesEditor, type TournamentState } from './SeriesEditor'
import { TeamsEditor } from './TeamsEditor'
import { TavernAdmin } from './TavernAdmin'
import { TestGames } from './TestGames'
import { ModeBanner } from './TournamentCodes'

// The tabs and their value in the URL (?aba=).
const TABS = {
  queue: 'fila',
  series: 'jogos',
  test: 'teste',
  teams: 'times',
  rosters: 'elencos',
  activity: 'atividade',
  tavern: 'taverna',
  admins: 'admins',
} as const
type Tab = keyof typeof TABS
const TAB_KEYS = Object.keys(TABS) as Tab[]
// Tabs kept out of the bar until their feature is on: the test game waits
// for the Tournament API approval (the user, 2026-12-06); ?aba=teste still
// opens it.
const HIDDEN_TABS: Tab[] = ['test']

// The admin panel (design-manual → Panels): the approvals queue, series,
// rosters, the activity log and the admins. Admins only.
export default function AdminPage() {
  const { t } = useTranslation('admin')
  return (
    <PanelPage>
      {(me) => (me.roles.includes('admin') ? <AdminPanel me={me.user.id} root={me.roles.includes('root')} /> : <Refused message={t('gate.notAdmin')} />)}
    </PanelPage>
  )
}

function AdminPanel({ me, root }: { me: number; root: boolean }) {
  const { t } = useTranslation('admin')
  const [params, setParams] = useSearchParams()
  const tab = TAB_KEYS.find((k) => TABS[k] === params.get('aba')) ?? 'queue'
  const [season, reloadSeason] = useLoad(getSeason)
  const [queue, reloadQueue] = useLoad(admin.queue)
  useRefreshing(reloadQueue) // the queue follows what other admins and the players do
  const [rosters, reloadRosters] = useLoad(admin.rosters, tab === 'rosters' || tab === 'activity')
  const [audit, reloadAudit] = useLoad(admin.audit, tab === 'activity')
  const [members, reloadMembers] = useLoad(admin.members, tab === 'admins')
  const [tickets, reloadTickets] = useLoad(admin.tickets, tab === 'tavern')
  const [access, reloadAccess] = useLoad(admin.tavernAccess, tab === 'tavern')
  const [tournament, reloadTournament] = useLoad(admin.tournament, tab === 'series' || tab === 'test')

  const pending =
    queue.status === 'ready'
      ? Object.values(queue.value).reduce((n, list) => n + list.length, 0) -
        queue.value.confirmations.length +
        disputed(queue.value.confirmations).length
      : null

  function select(next: Tab) {
    setParams(next === 'queue' ? {} : { aba: TABS[next] })
    if (next === 'queue') void reloadQueue()
  }

  return (
    <>
      <PanelHead role={t('admin.role')} title={t('admin.title')}>
        <div className="segmented segmented--fill" role="group" aria-label={t('admin.tabs.label')}>
          {TAB_KEYS.filter((k) => !HIDDEN_TABS.includes(k) || k === tab).map((k) => (
            <button key={k} type="button" className="segmented__option" aria-pressed={tab === k} onClick={() => select(k)}>
              {t(`admin.tabs.${k}`)}
              {k === 'queue' && pending !== null && <span className="segmented__count">{pending}</span>}
            </button>
          ))}
        </div>
      </PanelHead>
      {season.status === 'error' ? (
        <LoadError code={season.code} retry={reloadSeason} />
      ) : season.status === 'loading' ? (
        <p className="status-screen" role="status">
          {t('gate.loading')}
        </p>
      ) : (
        <AdminTab
          tab={tab}
          season={season.value}
          load={{ queue, rosters, audit, members, tournament, tickets, access }}
          reload={{
            season: reloadSeason,
            queue: reloadQueue,
            rosters: reloadRosters,
            audit: reloadAudit,
            members: reloadMembers,
            tournament: reloadTournament,
            tickets: reloadTickets,
            access: reloadAccess,
          }}
          openSeries={Number(params.get('serie')) || undefined}
          me={me}
          root={root}
        />
      )}
    </>
  )
}

type Loads = {
  queue: Loadable<QueueData>
  rosters: Loadable<Roster[]>
  audit: Loadable<AuditEntry[]>
  members: Loadable<Member[]>
  tournament: Loadable<Tournament>
  tickets: Loadable<TicketBoard>
  access: Loadable<TavernAccessBoard>
}

interface TabProps {
  tab: Tab
  season: Season
  load: Loads
  reload: Record<keyof Loads | 'season', () => Promise<void>>
  openSeries?: number
  me: number // the viewer's user id
  root: boolean // a root admin: the only ones who set the tavern's access mode
}

function AdminTab({ tab, season, load, reload, openSeries, me, root }: TabProps) {
  const { t } = useTranslation('admin')
  const teams = useMemo(() => new Map(season.teams.map((team) => [team.id, team])), [season.teams])
  const seriesLink = (id: number) => `${ADMIN_PATH}?aba=${TABS.series}&serie=${id}`

  if (tab === 'queue') {
    if (load.queue.status === 'error') return <LoadError code={load.queue.code} retry={reload.queue} />
    if (load.queue.status === 'loading') return <Loading />
    return <Queue queue={load.queue.value} season={season} teams={teams} seriesLink={seriesLink} reload={reload.queue} />
  }

  if (tab === 'series') {
    const words = load.queue.status === 'ready' ? load.queue.value.confirmations : []
    // The editors get the codes only while they are on (stub or real).
    const tournament: TournamentState | undefined =
      load.tournament.status === 'ready' && (load.tournament.value.mode === 'stub' || load.tournament.value.mode === 'real')
        ? { mode: load.tournament.value.mode, codes: load.tournament.value.codes, reload: reload.tournament }
        : undefined
    return (
      <div className="panel-stack">
        <ModeBanner tournament={load.tournament} retry={reload.tournament} />
        <SeriesBoard
          season={season}
          teams={teams}
          words={words}
          openSeries={openSeries}
          tournament={tournament}
          onSaved={async () => {
            await Promise.all([reload.season(), reload.queue()])
          }}
        />
      </div>
    )
  }

  if (tab === 'test') return <TestGames season={season} tournament={load.tournament} reloadTournament={reload.tournament} />

  if (tab === 'teams')
    return (
      <TeamsEditor
        season={season}
        onSaved={async () => {
          await Promise.all([reload.season(), reload.rosters(), reload.queue()])
        }}
      />
    )

  if (tab === 'tavern') {
    if (load.tickets.status === 'error') return <LoadError code={load.tickets.code} retry={reload.tickets} />
    if (load.access.status === 'error') return <LoadError code={load.access.code} retry={reload.access} />
    if (load.tickets.status === 'loading' || load.access.status === 'loading') return <Loading />
    return <TavernAdmin board={load.tickets.value} reload={reload.tickets} access={load.access.value} reloadAccess={reload.access} root={root} />
  }

  if (tab === 'admins') {
    if (load.members.status === 'error') return <LoadError code={load.members.code} retry={reload.members} />
    if (load.members.status === 'loading') return <Loading />
    return <Admins members={load.members.value} me={me} timeZone={season.timezone} reload={reload.members} />
  }

  if (load.rosters.status === 'error') return <LoadError code={load.rosters.code} retry={reload.rosters} />
  if (load.rosters.status === 'loading') return <Loading />
  const rosters = load.rosters.value

  if (tab === 'rosters')
    return (
      <div className="panel-stack">
        <nav className="players-jump" aria-label={t('roster.jump')}>
          {rosters.map((r) => {
            const team = teams.get(r.team.id)
            return (
              team && (
                <a key={team.id} href={`#team-${team.tag.toLowerCase()}`} className="team-link" aria-label={team.name}>
                  <TeamTag team={team} />
                </a>
              )
            )
          })}
        </nav>
        {rosters.map((r) => {
          const team = teams.get(r.team.id)
          return (
            team && (
              <RosterEditor
                key={r.team.id}
                mode="admin"
                roster={r}
                team={team}
                onSaved={async () => {
                  await Promise.all([reload.rosters(), reload.season(), reload.queue()])
                }}
              />
            )
          )
        })}
      </div>
    )

  if (load.audit.status === 'error') return <LoadError code={load.audit.code} retry={reload.audit} />
  if (load.audit.status === 'loading') return <Loading />
  return <Activity entries={load.audit.value} season={season} teams={teams} rosters={rosters} />
}

function Loading() {
  const { t } = useTranslation('admin')
  return (
    <p className="status-screen" role="status">
      {t('gate.loading')}
    </p>
  )
}

interface BoardProps {
  season: Season
  teams: Map<number, Team>
  words: Confirmation[]
  openSeries?: number
  tournament?: TournamentState
  onSaved: () => Promise<void>
}

// Every series by stage, in work order, each with its editor.
function SeriesBoard({ season, teams, words, openSeries, tournament, onSaved }: BoardProps) {
  const { t: tc, i18n } = useTranslation()
  const { t } = useTranslation('admin')
  const [today] = useState(() => zonedParts(new Date(), season.timezone).date)

  // A link from the queue opens one series: bring it into view.
  useLayoutEffect(() => {
    if (openSeries) document.getElementById(`serie-${openSeries}`)?.scrollIntoView({ block: 'center' })
  }, [openSeries])

  return (
    <div className="panel-stack">
      {workOrder(season.stages, today).map((stage) => (
        <section key={stage.id} className="panel-stage" aria-labelledby={`stage-${stage.id}`}>
          <h2 className="panel-stage__title" id={`stage-${stage.id}`}>
            {stageTitle(tc, stage)}
            <span className="panel-stage__dates">
              {t('stageDates', {
                from: formatDay(stage.startsOn, i18n.language),
                to: formatDay(stage.weekendEnds, i18n.language),
                bestOf: stage.bestOf,
              })}
            </span>
          </h2>
          {stage.kind === 'round' && <PairingsEditor season={season} stage={stage} teams={teams} onSaved={onSaved} />}
          {stage.series.map((series) => (
            // New teams start the series' editor over: its draft was about another matchup.
            <div key={`${series.id}-${series.teamA}-${series.teamB}`} id={`serie-${series.id}`}>
              <SeriesEditor
                mode="admin"
                season={season}
                stage={stage}
                series={series}
                teams={teams}
                words={words.filter((w) => w.seriesId === series.id)}
                initiallyOpen={series.id === openSeries}
                tournament={tournament}
                onSaved={onSaved}
              />
            </div>
          ))}
        </section>
      ))}
    </div>
  )
}
