import { useTranslation } from 'react-i18next'
import { Icon } from '../components/Icon'
import { formatDateTime, formatNumber } from '../format'
import { useNow } from './polls'

// Time left until a poll closes, in minutes on the server's clock; the
// exact time in its title (design-manual → MVP poll).
export function Countdown({ closesAt, timeZone }: { closesAt: string; timeZone: string }) {
  const { t, i18n } = useTranslation('mvp')
  const lng = i18n.language
  const now = useNow()
  const minutes = Math.ceil((Date.parse(closesAt) - now) / 60_000)
  let left: string
  if (minutes <= 0) left = t('closing')
  else if (minutes < 60) left = t('closesIn.minutes', { minutes: formatNumber(minutes, lng) })
  else
    left = t('closesIn.hours', {
      hours: formatNumber(Math.floor(minutes / 60), lng),
      minutes: formatNumber(minutes % 60, lng),
    })
  return (
    <time
      className="mvp-timer"
      role="timer"
      dateTime={closesAt}
      title={t('closesAt', { when: formatDateTime(closesAt, lng, timeZone) })}
    >
      <Icon name="clock" />
      {left}
    </time>
  )
}
