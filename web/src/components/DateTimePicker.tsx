import { type KeyboardEvent, useEffect, useId, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  addDays,
  addMonths,
  lastDayOf,
  parseTime,
  weekdayIndex,
  weekdayNames,
  weeksOf,
  zonedInstant,
  zonedParts,
} from '../dates'
import { formatDateTime, formatDay, formatFullDay, formatMonth, formatTimeZone } from '../format'
import { Basketball } from './Basketball'
import { Icon } from './Icon'

/*
 * Picks a day and a time in the season's timezone — our replacement for
 * <input type="datetime-local"> (design-manual → Date-time picker).
 *
 * Props:
 * - label       Visible label of the field.
 * - value       The picked instant as an ISO 8601 string (the API's
 *               `scheduledAt`), or null while nothing is picked.
 * - onChange    Called with the new instant (UTC ISO string) once both a
 *               day and a time are picked, and on every change after.
 * - timeZone    IANA zone the day and time are read in (season.timezone);
 *               its name shows under the field.
 * - min, max    First and last day that can be picked, "YYYY-MM-DD" in
 *               timeZone (e.g. a stage's startsOn and weekendEnds).
 *               Days outside are disabled and the keyboard stays inside.
 * - error       Message under the field; marks the field invalid.
 * - quickTimes  Shortcut times, "HH:MM"; defaults to 19:00–22:00 on the hour.
 *
 * Saturdays and Sundays are marked: games are ideally played on the weekend
 * (docs/league_rules.md, Weekly cycle). Without a pick, the panel opens on
 * the range's first Saturday — a stage week's weekend — else on today,
 * clamped to min/max.
 *
 * Keyboard: Enter or Space on the field opens it and focuses the picked
 * day (else the day above). Arrows move a day or a week,
 * Home/End to the week's ends, Page Up/Down a month; Enter or Space picks
 * the day; Esc closes and returns focus to the field.
 */

interface Props {
  label: string
  value: string | null
  onChange: (value: string) => void
  timeZone: string
  min?: string
  max?: string
  error?: string
  quickTimes?: string[]
}

interface Draft {
  date: string | null
  time: string | null
}

const QUICK_TIMES = ['19:00', '20:00', '21:00', '22:00']

const SATURDAY = 5 // weekdayIndex counts from Monday
const isWeekend = (date: string) => weekdayIndex(date) >= SATURDAY

const STEPS: Record<string, (date: string) => string> = {
  ArrowLeft: (d) => addDays(d, -1),
  ArrowRight: (d) => addDays(d, 1),
  ArrowUp: (d) => addDays(d, -7),
  ArrowDown: (d) => addDays(d, 7),
  Home: (d) => addDays(d, -weekdayIndex(d)),
  End: (d) => addDays(d, 6 - weekdayIndex(d)),
  PageUp: (d) => addMonths(d, -1),
  PageDown: (d) => addMonths(d, 1),
}

function draftOf(value: string | null, timeZone: string): Draft {
  return value ? zonedParts(new Date(value), timeZone) : { date: null, time: null }
}

export function DateTimePicker({ label, value, onChange, timeZone, min, max, error, quickTimes = QUICK_TIMES }: Props) {
  const { t, i18n } = useTranslation()
  const lng = i18n.language
  const id = useId()
  const ids = {
    label: `${id}label`,
    value: `${id}value`,
    zone: `${id}zone`,
    error: `${id}error`,
    panel: `${id}panel`,
    month: `${id}month`,
    times: `${id}times`,
    other: `${id}other`,
    otherError: `${id}other-error`,
  }
  const inRange = (date: string) => (!min || date >= min) && (!max || date <= max)
  const clamp = (date: string) => (min && date < min ? min : max && date > max ? max : date)

  const [today] = useState(() => zonedParts(new Date(), timeZone).date)
  // The day the panel opens on: the pick, else the range's first Saturday,
  // else today.
  const opening = (picked: string | null) => {
    if (picked) return clamp(picked)
    const saturday = min && addDays(min, (SATURDAY - weekdayIndex(min) + 7) % 7)
    return saturday && inRange(saturday) ? saturday : clamp(today)
  }
  const [draft, setDraft] = useState(() => draftOf(value, timeZone))
  // A new value from the parent replaces the draft.
  const [synced, setSynced] = useState(value)
  if (value !== synced) {
    setSynced(value)
    setDraft(draftOf(value, timeZone))
  }
  const [open, setOpen] = useState(false)
  const [focusDay, setFocusDay] = useState(() => opening(draft.date))
  const [typed, setTyped] = useState<string | null>(null) // the free time field while edited
  const [badTime, setBadTime] = useState(false)
  const weekdays = useMemo(() => weekdayNames(lng), [lng])

  const grid = useRef<HTMLTableElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const focusGrid = useRef(false) // set on open and by grid keys: focus follows the day
  useEffect(() => {
    if (!focusGrid.current) return
    focusGrid.current = false
    grid.current?.querySelector<HTMLElement>('[tabindex="0"]')?.focus()
  })

  const commit = (next: Draft) => {
    setDraft(next)
    if (!next.date || !next.time) return
    const iso = zonedInstant(next.date, next.time, timeZone).toISOString()
    setSynced(iso)
    onChange(iso)
  }
  const openPanel = () => {
    setFocusDay(opening(draft.date))
    focusGrid.current = true
    setOpen(true)
  }
  const close = () => {
    setOpen(false)
    trigger.current?.focus()
  }
  const pickDay = (date: string) => {
    if (!inRange(date)) return
    setFocusDay(date)
    commit({ ...draft, date })
  }
  const pickTime = (time: string) => {
    setTyped(null)
    setBadTime(false)
    commit({ ...draft, time })
  }
  const commitTyped = () => {
    if (typed === null) return
    const time = parseTime(typed)
    if (time) pickTime(time)
    else if (typed.trim() === '') setTyped(null) // emptied: the picked time stays
    else setBadTime(true)
  }
  const onGridKey = (event: KeyboardEvent) => {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault()
      pickDay(focusDay)
    } else if (STEPS[event.key]) {
      event.preventDefault()
      focusGrid.current = true
      setFocusDay(clamp(STEPS[event.key](focusDay)))
    }
  }

  const month = focusDay.slice(0, 7)
  const summary =
    draft.date && draft.time
      ? formatDateTime(zonedInstant(draft.date, draft.time, timeZone).toISOString(), lng, timeZone)
      : draft.date
        ? t('picker.pickTime', { day: formatDay(draft.date, lng) })
        : draft.time
          ? t('picker.pickDay', { time: draft.time })
          : t('picker.empty')

  return (
    <div
      className="field dtp"
      onKeyDown={(event) => {
        if (event.key !== 'Escape' || !open) return
        event.preventDefault() // also keeps an enclosing <dialog> open
        close()
      }}
    >
      <span className="field__label" id={ids.label}>
        {label}
      </span>
      <button
        ref={trigger}
        type="button"
        className="input dtp__trigger"
        aria-expanded={open}
        aria-controls={ids.panel}
        aria-labelledby={`${ids.label} ${ids.value}`}
        aria-describedby={error ? `${ids.zone} ${ids.error}` : ids.zone}
        aria-invalid={error ? true : undefined}
        onClick={() => (open ? close() : openPanel())}
      >
        <Icon name="calendar" />
        <span id={ids.value} className={draft.date && draft.time ? undefined : 'text-muted'}>
          {summary}
        </span>
      </button>
      <span className="field__hint" id={ids.zone}>
        {t('picker.timeZone', { zone: formatTimeZone(timeZone, lng) })}
      </span>
      {error && (
        <span className="field__error" id={ids.error}>
          {error}
        </span>
      )}
      {open && (
        <div className="cal dtp__panel" id={ids.panel} role="group" aria-labelledby={ids.label}>
          <div className="dtp__head">
            <button
              type="button"
              className="btn btn--ghost btn--sm dtp__nav"
              aria-label={t('picker.prevMonth')}
              disabled={!!min && min >= `${month}-01`}
              onClick={() => setFocusDay(clamp(addMonths(focusDay, -1)))}
            >
              <Icon name="chevron-left" />
            </button>
            <span className="cal__title" id={ids.month} aria-live="polite">
              {formatMonth(month, lng)} <span className="cal__year">{month.slice(0, 4)}</span>
            </span>
            <button
              type="button"
              className="btn btn--ghost btn--sm dtp__nav"
              aria-label={t('picker.nextMonth')}
              disabled={!!max && max <= lastDayOf(month)}
              onClick={() => setFocusDay(clamp(addMonths(focusDay, 1)))}
            >
              <Icon name="chevron-right" />
            </button>
          </div>
          <table ref={grid} className="cal__grid" role="grid" aria-labelledby={ids.month} onKeyDown={onGridKey}>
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
            <tbody>
              {weeksOf(month).map((week) => (
                <tr key={week.find(Boolean)}>
                  {week.map((date, i) =>
                    date ? (
                      <td
                        key={date}
                        className={['cal__day', date === today && 'cal__day--today', isWeekend(date) && 'cal__day--weekend']
                          .filter(Boolean)
                          .join(' ')}
                        tabIndex={date === focusDay ? 0 : -1}
                        aria-selected={date === draft.date}
                        aria-disabled={inRange(date) ? undefined : true}
                        aria-current={date === today ? 'date' : undefined}
                        // A disabled day never takes focus: the keys act on the day that has it.
                        onMouseDown={inRange(date) ? undefined : (event) => event.preventDefault()}
                        onClick={() => pickDay(date)}
                      >
                        <div className="cal__cell">
                          <span className="cal__num" aria-hidden="true">
                            {Number(date.slice(8))}
                          </span>
                          {isWeekend(date) && <Basketball size="sm" />}
                          <span className="sr-only">
                            {formatFullDay(date, lng)}
                            {date === today && `, ${t('calendar.today')}`}
                            {isWeekend(date) && `, ${t('picker.weekendDay')}`}
                          </span>
                        </div>
                      </td>
                    ) : (
                      <td key={i} />
                    ),
                  )}
                </tr>
              ))}
            </tbody>
          </table>
          <p className="dtp__legend">
            <Basketball size="sm" />
            {t('picker.weekend')}
          </p>
          <div className="dtp__times">
            <span className="field__label" id={ids.times}>
              {t('picker.time')}
            </span>
            <div className="segmented" role="group" aria-labelledby={ids.times}>
              {quickTimes.map((time) => (
                <button
                  key={time}
                  type="button"
                  className="segmented__option"
                  aria-pressed={draft.time === time}
                  onClick={() => pickTime(time)}
                >
                  {time}
                </button>
              ))}
            </div>
            <div className="field">
              <label className="field__label" htmlFor={ids.other}>
                {t('picker.otherTime')}
              </label>
              <input
                id={ids.other}
                className="input"
                inputMode="numeric"
                autoComplete="off"
                placeholder={t('picker.timePlaceholder')}
                value={typed ?? draft.time ?? ''}
                aria-invalid={badTime || undefined}
                aria-describedby={badTime ? ids.otherError : undefined}
                onChange={(event) => {
                  setTyped(event.target.value)
                  setBadTime(false)
                }}
                onBlur={commitTyped}
                onKeyDown={(event) => {
                  if (event.key !== 'Enter') return
                  event.preventDefault() // never submits the enclosing form
                  commitTyped()
                }}
              />
              {badTime && (
                <span className="field__error" id={ids.otherError}>
                  {t('picker.invalidTime')}
                </span>
              )}
            </div>
          </div>
          <button type="button" className="btn btn--primary btn--sm dtp__done" onClick={close}>
            {t('picker.done')}
          </button>
        </div>
      )}
    </div>
  )
}
