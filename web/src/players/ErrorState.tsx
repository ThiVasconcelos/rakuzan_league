import { useTranslation } from 'react-i18next'
import type { ErrorCode } from './api'

// What went wrong: a players code, or another area's words for its own.
type Failure = { code: ErrorCode } | { message: string }

// A failed load: what went wrong, and a retry.
export function ErrorState({ retry, ...failure }: Failure & { retry: () => void }) {
  const { t } = useTranslation(['players', 'translation'])
  let message: string
  if ('message' in failure) message = failure.message
  else if (
    failure.code === 'player_not_found' ||
    failure.code === 'invalid_player_id' ||
    failure.code === 'invalid_view' ||
    failure.code === 'invalid_limit' ||
    failure.code === 'invalid_position' ||
    failure.code === 'too_few_champion_games' ||
    failure.code === 'too_few_role_games'
  )
    message = t(`errors.${failure.code}`)
  else message = t(`errors.${failure.code}`, { ns: 'translation' })
  return (
    <div className="status-screen">
      <p role="alert">{message}</p>
      <button className="btn btn--primary" type="button" onClick={retry}>
        {t('state.retry', { ns: 'translation' })}
      </button>
    </div>
  )
}
