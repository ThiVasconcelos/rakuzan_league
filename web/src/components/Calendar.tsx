import type { TFunction } from 'i18next'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Season, Series, Stage } from '../api'
import { stageTitle } from '../season'
import { CalendarMonths } from './CalendarMonths'
import { CalendarTimeline } from './CalendarTimeline'

export type EntryState = 'done' | 'current' | 'next' | 'later'

// One stretch of the season: a stage week, a break or the reserve day.
export interface Entry {
  key: string
  kind: 'stage' | 'break' | 'reserve'
  title: string
  stage?: Stage
  // The stage's series in time order (byTime); none for a break or the reserve day.
  series: Series[]
  startsOn: string
  endsOn: string
  state: EntryState
}

export interface CalendarModel {
  today: string
  entries: Entry[]
  // Series with an agreed time, by civil day in the season's timezone.
  agreed: Map<string, Series[]>
}

type View = 'list' | 'calendar'

const VIEWS: View[] = ['list', 'calendar']
const VIEW_KEY = 'calendarView'

function savedView(): View {
  try {
    const saved = localStorage.getItem(VIEW_KEY)
    return VIEWS.find((v) => v === saved) ?? 'list'
  } catch {
    return 'list' // storage blocked: the default view still works
  }
}

// Agreed times first, earliest first; series without one keep the pairing order.
function byTime(series: Series[]): Series[] {
  const at = (s: Series) => (s.scheduledAt ? Date.parse(s.scheduledAt) : Number.MAX_SAFE_INTEGER)
  return series.toSorted((a, b) => at(a) - at(b))
}

// An instant as a civil date (YYYY-MM-DD) in the given timezone.
function civilDate(instant: Date, timeZone: string): string {
  const parts = new Intl.DateTimeFormat('en-US', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' })
    .formatToParts(instant)
  const part = (type: Intl.DateTimeFormatPartTypes) => parts.find((p) => p.type === type)?.value
  return `${part('year')}-${part('month')}-${part('day')}`
}

function buildModel(season: Season, today: string, t: TFunction): CalendarModel {
  const spans: Omit<Entry, 'state'>[] = [
    ...season.stages.map((stage) => ({
      key: `stage-${stage.id}`,
      kind: 'stage' as const,
      title: stageTitle(t, stage),
      stage,
      series: byTime(stage.series),
      startsOn: stage.startsOn,
      endsOn: stage.weekendEnds,
    })),
    ...season.breaks.map((b) => ({
      key: `break-${b.startsOn}`,
      kind: 'break' as const,
      title: t('calendar.break'),
      series: [],
      startsOn: b.startsOn,
      endsOn: b.endsOn,
    })),
    ...(season.reserveDay
      ? [
          {
            key: 'reserve',
            kind: 'reserve' as const,
            title: t('calendar.reserveDay'),
            series: [],
            startsOn: season.reserveDay,
            endsOn: season.reserveDay,
          },
        ]
      : []),
  ].sort((a, b) => a.startsOn.localeCompare(b.startsOn))

  // Civil dates compare as strings.
  const next = spans.find((s) => s.startsOn > today)
  const state = (s: Omit<Entry, 'state'>): EntryState =>
    s.endsOn < today ? 'done' : s.startsOn <= today ? 'current' : s === next ? 'next' : 'later'

  // A day with two series lists the earlier one first, whatever their stages.
  const agreed = new Map<string, Series[]>()
  for (const series of byTime(season.stages.flatMap((s) => s.series))) {
    if (!series.scheduledAt) break // the rest have no time either
    const day = civilDate(new Date(series.scheduledAt), season.timezone)
    agreed.set(day, [...(agreed.get(day) ?? []), series])
  }

  return { today, entries: spans.map((s) => ({ ...s, state: state(s) })), agreed }
}

export function SeasonCalendar({ season }: { season: Season }) {
  const { t } = useTranslation()
  const [view, setView] = useState(savedView)
  // Read once per visit: states are relative to the day the page opened.
  const [today] = useState(() => civilDate(new Date(), season.timezone))
  const model = useMemo(() => buildModel(season, today, t), [season, today, t])
  const teams = useMemo(() => new Map(season.teams.map((team) => [team.id, team])), [season.teams])

  const choose = (next: View) => {
    setView(next)
    try {
      localStorage.setItem(VIEW_KEY, next)
    } catch {
      // Not remembered; the choice still applies to this visit.
    }
  }

  return (
    <div className="rules__calendar">
      <div className="rules__calendar-head">
        <h3 className="t-title">{t('calendar.title')}</h3>
        <div className="segmented" role="group" aria-label={t('calendar.view')}>
          <button
            type="button"
            className="segmented__option"
            aria-pressed={view === 'list'}
            onClick={() => choose('list')}
          >
            <svg className="icon" viewBox="0 0 24 24" aria-hidden="true">
              <path d="M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01" />
            </svg>
            {t('calendar.list')}
          </button>
          <button
            type="button"
            className="segmented__option"
            aria-pressed={view === 'calendar'}
            onClick={() => choose('calendar')}
          >
            <svg className="icon" viewBox="0 0 24 24" aria-hidden="true">
              <rect x="3" y="5" width="18" height="16" rx="2" />
              <path d="M3 10h18M8 3v4M16 3v4" />
            </svg>
            {t('calendar.month')}
          </button>
        </div>
      </div>
      {view === 'list' ? (
        <CalendarTimeline model={model} teams={teams} timeZone={season.timezone} />
      ) : (
        <CalendarMonths model={model} teams={teams} timeZone={season.timezone} />
      )}
    </div>
  )
}
