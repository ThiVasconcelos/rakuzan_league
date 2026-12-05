// Civil dates ("YYYY-MM-DD"), months ("YYYY-MM") and times ("HH:MM"): the
// math the month calendar and the date-time picker share. A civil date
// parses as UTC midnight, so adding days never crosses a DST shift.

export const DAY_MS = 86_400_000

// Any Monday: weekday names are read from the week that starts on it.
const A_MONDAY = Date.UTC(2024, 0, 1)

export const isoDay = (ms: number) => new Date(ms).toISOString().slice(0, 10)

export function addDays(date: string, days: number): string {
  return isoDay(Date.parse(date) + days * DAY_MS)
}

// Same day number in another month, clamped to that month's length.
export function addMonths(date: string, months: number): string {
  const [year, month, day] = date.split('-').map(Number)
  const length = new Date(Date.UTC(year, month + months, 0)).getUTCDate()
  return isoDay(Date.UTC(year, month - 1 + months, Math.min(day, length)))
}

// 0 for Monday … 6 for Sunday.
export function weekdayIndex(date: string): number {
  return (new Date(Date.parse(date)).getUTCDay() + 6) % 7
}

export function lastDayOf(month: string): string {
  return addDays(addMonths(`${month}-01`, 1), -1)
}

// Weeks of a month, Monday first; null pads the days of other months.
export function weeksOf(month: string): (string | null)[][] {
  const first = Date.parse(`${month}-01`)
  const lead = weekdayIndex(`${month}-01`)
  const length = Number(lastDayOf(month).slice(8))
  const cells: (string | null)[] = [
    ...Array<null>(lead).fill(null),
    ...Array.from({ length }, (_, i) => isoDay(first + i * DAY_MS)),
  ]
  while (cells.length % 7) cells.push(null)
  return Array.from({ length: cells.length / 7 }, (_, w) => cells.slice(w * 7, w * 7 + 7))
}

// Weekday names from Monday, in the locale: short to show, long for screen readers.
export function weekdayNames(lng: string): { short: string; long: string }[] {
  return Array.from({ length: 7 }, (_, i) => {
    const date = new Date(A_MONDAY + i * DAY_MS)
    const name = (weekday: 'short' | 'long') => new Intl.DateTimeFormat(lng, { weekday, timeZone: 'UTC' }).format(date)
    return { short: name('short'), long: name('long') }
  })
}

// An instant's civil date and time in a timezone.
export function zonedParts(instant: Date, timeZone: string): { date: string; time: string } {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(instant)
  const part = (type: Intl.DateTimeFormatPartTypes) => parts.find((p) => p.type === type)?.value
  return { date: `${part('year')}-${part('month')}-${part('day')}`, time: `${part('hour')}:${part('minute')}` }
}

// The instant a civil date and time name in a timezone (zonedParts' inverse).
export function zonedInstant(date: string, time: string, timeZone: string): Date {
  const wall = Date.parse(`${date}T${time}:00Z`) // the wall clock read as if it were UTC
  const offset = (ms: number) => {
    const p = zonedParts(new Date(ms), timeZone)
    return Date.parse(`${p.date}T${p.time}:00Z`) - ms
  }
  // The offset at a first guess, then at the result: settles a DST edge.
  return new Date(wall - offset(wall - offset(wall)))
}

// A typed time: "21:30", "9:05", or digits only ("2130", "905") for phone
// keypads without a colon.
const reTime = /^(?<hour>[01]?\d|2[0-3]):?(?<minute>[0-5]\d)$/

// "HH:MM", or null when the text is not a time of day.
export function parseTime(text: string): string | null {
  const groups = reTime.exec(text.trim())?.groups
  return groups ? `${groups.hour.padStart(2, '0')}:${groups.minute}` : null
}
