// Dates read day/month in both locales: the league is Brazilian.
const INTL_LOCALE: Record<string, string> = { 'pt-BR': 'pt-BR', en: 'en-GB' }

function intlLocale(lng: string): string {
  return INTL_LOCALE[lng] ?? 'pt-BR'
}

// A civil date (YYYY-MM-DD) as "Mon 07/12", with no timezone shift.
export function formatDay(date: string, lng: string): string {
  const [year, month, day] = date.split('-').map(Number)
  return new Intl.DateTimeFormat(intlLocale(lng), {
    weekday: 'short',
    day: '2-digit',
    month: '2-digit',
    timeZone: 'UTC',
  }).format(new Date(Date.UTC(year, month - 1, day)))
}

// A month ("YYYY-MM") by name: "janeiro", "January".
export function formatMonth(month: string, lng: string): string {
  return new Intl.DateTimeFormat(intlLocale(lng), { month: 'long', timeZone: 'UTC' }).format(new Date(Date.parse(`${month}-01`)))
}

// A civil date in full, for screen readers: "quarta-feira, 13 de janeiro de 2027".
export function formatFullDay(date: string, lng: string): string {
  return new Intl.DateTimeFormat(intlLocale(lng), { dateStyle: 'full', timeZone: 'UTC' }).format(new Date(Date.parse(date)))
}

// An instant in the season's timezone, e.g. "Wed 13/01 21:00".
export function formatDateTime(iso: string, lng: string, timeZone: string): string {
  return new Intl.DateTimeFormat(intlLocale(lng), {
    weekday: 'short',
    day: '2-digit',
    month: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    timeZone,
  }).format(new Date(iso))
}

// A timezone's name in the locale, e.g. "Horário Padrão de Brasília".
export function formatTimeZone(timeZone: string, lng: string): string {
  const parts = new Intl.DateTimeFormat(intlLocale(lng), { timeZone, timeZoneName: 'long' }).formatToParts(new Date())
  return parts.find((p) => p.type === 'timeZoneName')?.value ?? timeZone
}

// Every number shown goes through here: 8,1 in pt-BR, 8.1 in en. Intl
// options cover the rest — { style: 'percent' } turns 0.52 into 52%,
// { signDisplay: 'exceptZero' } writes +3, { maximumFractionDigits: 1 }
// rounds a ratio.
export function formatNumber(n: number, lng: string, options?: Intl.NumberFormatOptions): string {
  return new Intl.NumberFormat(intlLocale(lng), options).format(n)
}
