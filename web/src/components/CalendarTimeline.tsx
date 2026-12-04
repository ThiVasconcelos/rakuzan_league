import { Fragment, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import type { Team } from '../api'
import { formatDay } from '../format'
import { Basketball } from './Basketball'
import type { CalendarModel, Entry, EntryState } from './Calendar'
import { Fixture } from './CalendarFixture'

const DAY_MS = 86_400_000

// Chip mapping: design-manual/README.md → Chip. Later items carry no chip.
const STATE_CHIP: Record<Exclude<EntryState, 'later'>, string> = {
  done: 'chip',
  current: 'chip chip--gold',
  next: 'chip chip--accent',
}

// "Current" by span: a stage lasts a week, a break spans weeks, the reserve day is one day.
const CURRENT_LABEL = {
  stage: 'calendar.state.current',
  break: 'calendar.state.now',
  reserve: 'calendar.today',
} as const

interface Props {
  model: CalendarModel
  teams: Map<number, Team>
  timeZone: string
}

// The list view: the season as a timeline (design-manual → Timeline).
export function CalendarTimeline({ model, teams, timeZone }: Props) {
  const { entries, today } = model
  // When no item holds today, a "today" mark sits before the first one still ahead.
  const ahead = entries.findIndex((e) => e.state !== 'done')
  const todayAt = entries.some((e) => e.state === 'current') ? null : ahead === -1 ? entries.length : ahead

  return (
    <ol className="timeline">
      {entries.map((entry, i) => (
        <Fragment key={entry.key}>
          {i === todayAt && <TodayItem today={today} />}
          <EntryItem entry={entry} today={today} resume={entries[i + 1]?.startsOn} teams={teams} timeZone={timeZone} />
        </Fragment>
      ))}
      {todayAt === entries.length && <TodayItem today={today} />}
    </ol>
  )
}

interface EntryProps {
  entry: Entry
  today: string
  resume?: string // first day after a break
  teams: Map<number, Team>
  timeZone: string
}

function EntryItem({ entry, today, resume, teams, timeZone }: EntryProps) {
  const { t, i18n } = useTranslation()
  const day = (date: string) => formatDay(date, i18n.language)
  const range = (from: string, to: string) => t('calendar.range', { from: day(from), to: day(to) })
  const { stage, state } = entry

  const meta = [
    stage && state !== 'done' && t('series.bestOf', { count: stage.bestOf }),
    state === 'next' &&
      t('calendar.startsIn', {
        when: new Intl.RelativeTimeFormat(i18n.language, { numeric: 'auto' }).format(
          (Date.parse(entry.startsOn) - Date.parse(today)) / DAY_MS,
          'day',
        ),
      }),
  ]
    .filter(Boolean)
    .join(' · ')

  let body: ReactNode
  if (state === 'done') {
    body = (
      <p className="timeline__when">
        {entry.startsOn === entry.endsOn ? day(entry.startsOn) : range(entry.startsOn, entry.endsOn)}
      </p>
    )
  } else if (stage) {
    body = (
      <>
        <dl className="timeline__phases">
          <Phase label={t('calendar.agree')} from={stage.startsOn} to={stage.schedulingEnds} today={today}>
            <svg className="icon" viewBox="0 0 24 24" aria-hidden="true">
              <circle cx="12" cy="12" r="9" />
              <path d="M12 7v5l3 2" />
            </svg>
          </Phase>
          <Phase label={t('rules.weekend.title')} from={stage.weekendStarts} to={stage.weekendEnds} today={today}>
            <Basketball />
          </Phase>
        </dl>
        {(state === 'current' || state === 'next') && (
          <ul className="timeline__fixtures">
            {entry.series.map((series) => (
              <li key={series.id}>
                <Fixture series={series} teams={teams} timeZone={timeZone} />
              </li>
            ))}
          </ul>
        )}
      </>
    )
  } else if (entry.kind === 'break') {
    body = (
      <>
        <p className="timeline__when">{range(entry.startsOn, entry.endsOn)}</p>
        {resume && <p className="timeline__meta">{t('calendar.resume', { day: day(resume) })}</p>}
      </>
    )
  } else {
    body = (
      <>
        <p className="timeline__when">{day(entry.startsOn)}</p>
        <p className="timeline__meta">{t('calendar.reserveNote')}</p>
      </>
    )
  }

  return (
    <li className={`timeline__item timeline__item--${state}`}>
      <Marker entry={entry} />
      <div className="timeline__card">
        <div className="timeline__head">
          <h4 className="timeline__title">{entry.title}</h4>
          {state !== 'later' && (
            <span className={STATE_CHIP[state]}>
              {state === 'current' ? t(CURRENT_LABEL[entry.kind]) : t(`calendar.state.${state}`)}
            </span>
          )}
          {meta && <p className="timeline__meta">{meta}</p>}
        </div>
        <div className="timeline__body">{body}</div>
      </div>
    </li>
  )
}

interface PhaseProps {
  label: string
  from: string
  to: string
  today: string
  children: ReactNode // the icon
}

function Phase({ label, from, to, today, children }: PhaseProps) {
  const { t, i18n } = useTranslation()
  const day = (date: string) => formatDay(date, i18n.language)
  return (
    <div className="timeline__phase">
      <dt>
        {children}
        {label}
      </dt>
      <dd>
        {t('calendar.range', { from: day(from), to: day(to) })}
        {from <= today && today <= to && <span className="chip chip--gold">{t('calendar.today')}</span>}
      </dd>
    </div>
  )
}

// Shape by state for stages (ball = this week), by kind for breaks and the reserve day.
function Marker({ entry }: { entry: Entry }) {
  if (entry.state === 'done') {
    return (
      <span className="timeline__marker timeline__marker--done" aria-hidden="true">
        <svg className="icon" viewBox="0 0 24 24">
          <path d="m5 12 5 5 9-10" />
        </svg>
      </span>
    )
  }
  if (entry.kind === 'stage' && entry.state === 'current') {
    return (
      <span className="timeline__marker" aria-hidden="true">
        <Basketball size="lg" />
      </span>
    )
  }
  const variant = entry.kind === 'stage' ? entry.state : entry.kind
  return <span className={`timeline__marker timeline__marker--${variant}`} aria-hidden="true" />
}

function TodayItem({ today }: { today: string }) {
  const { t, i18n } = useTranslation()
  return (
    <li className="timeline__item timeline__item--today">
      <span className="timeline__marker" aria-hidden="true" />
      <p className="timeline__today">{t('calendar.todayIs', { day: formatDay(today, i18n.language) })}</p>
    </li>
  )
}
