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

export function formatSigned(n: number, lng: string): string {
  return new Intl.NumberFormat(intlLocale(lng), { signDisplay: 'exceptZero' }).format(n)
}
