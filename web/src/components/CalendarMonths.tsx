import {
  Fragment,
  type PointerEvent as ReactPointerEvent,
  type ReactNode,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { useTranslation } from 'react-i18next'
import type { Team } from '../api'
import { DAY_MS, isoDay, weekdayNames, weeksOf } from '../dates'
import { formatDay, formatMonth } from '../format'
import { Basketball } from './Basketball'
import type { CalendarModel, Entry } from './Calendar'
import { Fixture } from './CalendarFixture'

type Phase = 'agree' | 'weekend' | 'break' | 'reserve'

interface Day {
  entry: Entry
  phase: Phase
}

// What happens on every civil day the season covers.
function classify(entries: Entry[]): Map<string, Day> {
  const days = new Map<string, Day>()
  for (const entry of entries) {
    for (let ms = Date.parse(entry.startsOn); ms <= Date.parse(entry.endsOn); ms += DAY_MS) {
      const date = isoDay(ms)
      const { stage } = entry
      if (!stage) days.set(date, { entry, phase: entry.kind === 'break' ? 'break' : 'reserve' })
      else if (date <= stage.schedulingEnds) days.set(date, { entry, phase: 'agree' })
      else if (date >= stage.weekendStarts) days.set(date, { entry, phase: 'weekend' })
    }
  }
  return days
}

// "YYYY-MM" of every month from the first entry to the last.
function monthsOf(entries: Entry[]): string[] {
  if (entries.length === 0) return []
  const last = entries.reduce((end, e) => (e.endsOn > end ? e.endsOn : end), entries[0].endsOn)
  const months: string[] = []
  for (const d = new Date(`${entries[0].startsOn.slice(0, 7)}-01`); isoDay(d.getTime()) <= last; d.setUTCMonth(d.getUTCMonth() + 1)) {
    months.push(isoDay(d.getTime()).slice(0, 7))
  }
  return months
}

// Tint class (design-manual → Month calendar): stage kind, plus weekend; or break / reserve.
function dayClass({ entry, phase }: Day): string {
  if (!entry.stage) return `cal__day--${phase}`
  return `cal__day--${entry.stage.kind}${phase === 'weekend' ? ' cal__day--weekend' : ''}`
}

interface Props {
  model: CalendarModel
  teams: Map<number, Team>
  timeZone: string
}

interface Tip {
  month: string
  date: string
  day: HTMLElement // the day's button
  x: number // day center, from the month's left edge
  y: number // day bottom, from the month's top edge
  width: number // month width
}

// The calendar view: one month grid per month of the season.
export function CalendarMonths({ model, teams, timeZone }: Props) {
  const { i18n } = useTranslation()
  const lng = i18n.language
  const days = useMemo(() => classify(model.entries), [model.entries])
  // One tooltip for the whole calendar: another day, in any month, replaces it.
  const [tip, setTip] = useState<Tip | null>(null)
  const open = tip !== null
  const weekdays = useMemo(() => weekdayNames(lng), [lng])

  // Escape closes it from anywhere: after a hover, focus is not on the day.
  // Touch has no pointer leave: a tap anywhere but a day or the tooltip closes it.
  useEffect(() => {
    if (!open) return
    const onKey = (event: KeyboardEvent) => event.key === 'Escape' && setTip(null)
    const onTap = (event: PointerEvent) => {
      if (!(event.target instanceof Element && event.target.closest('button.cal__cell, .cal__tooltip'))) setTip(null)
    }
    document.addEventListener('keydown', onKey)
    document.addEventListener('pointerdown', onTap)
    return () => {
      document.removeEventListener('keydown', onKey)
      document.removeEventListener('pointerdown', onTap)
    }
  }, [open])

  return (
    <>
      <Legend entries={model.entries} />
      <div className="cal-months">
        {monthsOf(model.entries).map((month) => (
          <Month
            key={month}
            month={month}
            days={days}
            weekdays={weekdays}
            model={model}
            teams={teams}
            timeZone={timeZone}
            tip={tip?.month === month ? tip : null}
            setTip={setTip}
          />
        ))}
      </div>
    </>
  )
}

interface MonthProps extends Props {
  month: string
  days: Map<string, Day>
  weekdays: { short: string; long: string }[]
  tip: Tip | null // only when it belongs to this month
  setTip: (tip: Tip | null) => void
}

function Month({ month, days, weekdays, model, teams, timeZone, tip, setTip }: MonthProps) {
  const { t, i18n } = useTranslation()
  const boxRef = useRef<HTMLDivElement>(null)
  const tipRef = useRef<HTMLDivElement>(null)
  const { agreed, today } = model

  const phaseLabel: Record<Phase, string> = {
    agree: t('calendar.agree'),
    weekend: t('rules.weekend.title'),
    break: t('calendar.break'),
    reserve: t('calendar.reserveDay'),
  }

  const show = (date: string, day: HTMLElement) => {
    const box = boxRef.current?.getBoundingClientRect()
    if (!box) return
    const cell = day.getBoundingClientRect()
    setTip({ month, date, day, x: cell.left + cell.width / 2 - box.left, y: cell.bottom - box.top, width: box.width })
  }

  // WCAG 1.4.13: the tooltip stays while the mouse is on its day or on itself,
  // or while its day has focus; it closes once none of them holds it.
  const leave = (event: ReactPointerEvent) => {
    const to = event.relatedTarget
    if (event.pointerType !== 'mouse' || !tip || tip.day === document.activeElement) return
    if (!(to instanceof Node && (tip.day.contains(to) || tipRef.current?.contains(to)))) setTip(null)
  }
  const blur = (day: HTMLElement) => {
    if (tip?.day === day && !day.matches(':hover') && !tipRef.current?.matches(':hover')) setTip(null)
  }

  // Centered on the day, clamped inside the month so it never pushes the page.
  useLayoutEffect(() => {
    const el = tipRef.current
    if (!el || !tip) return
    const half = el.offsetWidth / 2
    el.style.left = `${Math.min(Math.max(tip.x, half), tip.width - half)}px`
  }, [tip])

  return (
    <div className="cal" ref={boxRef}>
      <table className="cal__grid">
        <caption className="cal__title">
          {formatMonth(month, i18n.language)} <span className="cal__year">{month.slice(0, 4)}</span>
        </caption>
        <thead>
          <tr>
            {weekdays.map((w) => (
              <th key={w.long} scope="col" className="cal__weekday">
                <span aria-hidden="true">{w.short}</span>
                <span className="sr-only">{w.long}</span>
              </th>
            ))}
          </tr>
        </thead>
        {weeksOf(month).map((week) => {
          // Each week is labelled with what it holds: "Round 3", "Break"…
          const held = [...new Set(week.flatMap((date) => (date && days.get(date)?.entry) || []))]
          return (
            <tbody key={week.find(Boolean)}>
              {held.length > 0 && (
                <tr className={held[0].stage ? `cal__band cal__band--${held[0].stage.kind}` : 'cal__band'}>
                  <th colSpan={7} scope="rowgroup">
                    {held.map((e) => e.title).join(' · ')}
                  </th>
                </tr>
              )}
              <tr>
                {week.map((date, i) => {
                  if (!date) return <td key={i} />
                  const day = days.get(date)
                  const games = agreed.get(date) ?? []
                  const isToday = date === today
                  const label = [day && phaseLabel[day.phase], isToday && t('calendar.today')].filter(Boolean).join(', ')
                  const content: ReactNode = (
                    <>
                      <span className="cal__num">{Number(date.slice(8))}</span>
                      <span className="cal__mark" aria-hidden="true">
                        {games.length > 0 ? (
                          <>
                            <span className="ball-ring">
                              <Basketball size="sm" />
                            </span>
                            {games.length > 1 && games.length}
                          </>
                        ) : (
                          day?.phase === 'weekend' && <Basketball />
                        )}
                      </span>
                      {label && <span className="sr-only">{label}</span>}
                    </>
                  )
                  const className = ['cal__day', day && dayClass(day), isToday && 'cal__day--today']
                    .filter(Boolean)
                    .join(' ')
                  return (
                    <td key={date} className={className} aria-current={isToday ? 'date' : undefined}>
                      {games.length > 0 ? (
                        <button
                          type="button"
                          className="cal__cell"
                          onPointerEnter={(e) => e.pointerType === 'mouse' && show(date, e.currentTarget)}
                          onPointerLeave={leave}
                          onFocus={(e) => show(date, e.currentTarget)}
                          onBlur={(e) => blur(e.currentTarget)}
                          onClick={(e) => show(date, e.currentTarget)}
                        >
                          {content}
                          <span className="sr-only">
                            {t('calendar.agreed')}:{' '}
                            {games.map((series, n) => (
                              <Fragment key={series.id}>
                                {n > 0 && '; '}
                                <Fixture series={series} teams={teams} timeZone={timeZone} timeOnly />
                              </Fragment>
                            ))}
                          </span>
                        </button>
                      ) : (
                        <div className="cal__cell">{content}</div>
                      )}
                    </td>
                  )
                })}
              </tr>
            </tbody>
          )
        })}
      </table>
      {tip && (
        <div ref={tipRef} className="cal__tooltip" style={{ top: tip.y }} aria-hidden="true" onPointerLeave={leave}>
          <span className="text-muted">{formatDay(tip.date, i18n.language)}</span>
          {(agreed.get(tip.date) ?? []).map((series) => (
            <Fixture key={series.id} series={series} teams={teams} timeZone={timeZone} timeOnly />
          ))}
        </div>
      )}
    </div>
  )
}

// Every marker by shape and label, never color alone. Keys reuse the day classes.
function Legend({ entries }: { entries: Entry[] }) {
  const { t } = useTranslation()
  const kinds = new Set(entries.map((e) => e.stage?.kind ?? e.kind))
  const item = (label: string, keyClass: string, marker?: ReactNode) => (
    <li className="legend__item">
      <span className={`legend__key ${keyClass}`.trim()} aria-hidden="true">
        {marker}
      </span>
      {label}
    </li>
  )

  // Day markers first; then the playoff tints (round weeks share the first key's tint).
  return (
    <ul className="legend cal-legend" aria-label={t('calendar.legend')}>
      {item(t('calendar.agree'), 'cal__day--round')}
      {item(t('rules.weekend.title'), 'cal__day--round cal__day--weekend', <Basketball />)}
      {item(
        t('calendar.agreed'),
        '',
        <span className="ball-ring">
          <Basketball size="sm" />
        </span>,
      )}
      {kinds.has('break') && item(t('calendar.break'), 'cal__day--break')}
      {kinds.has('reserve') && item(t('calendar.reserveDay'), 'cal__day--reserve')}
      {item(t('calendar.today'), 'cal__day--today')}
      {kinds.has('semifinal') && item(t('stage.semifinal'), 'cal__day--semifinal')}
      {kinds.has('final') && item(t('stage.final'), 'cal__day--final')}
    </ul>
  )
}
