import { useTranslation } from 'react-i18next'
import { VIEWS, type View } from './api'

interface Props {
  view: View
  counts: Record<View, number> // each view's games at the role shown
  onView: (view: View) => void
  className?: string
}

// "Ranqueadas | Camp", each with its games; the chosen one wears its radar
// series color with its name (design-manual → Details panel, Role views).
// Always both: a view with no games opens its empty state.
export function ViewSwitch({ view, counts, onView, className }: Props) {
  const { t } = useTranslation('players')
  return (
    <div className={className ? `segmented ${className}` : 'segmented'} role="group" aria-label={t('view.label')}>
      {VIEWS.map((v) => (
        <button
          key={v}
          type="button"
          className="segmented__option"
          data-view={v}
          aria-pressed={view === v}
          aria-label={t(`viewSwitch.${v}`, { count: counts[v] })}
          onClick={() => onView(v)}
        >
          {t(`viewShort.${v}`)}
          <span className="segmented__count">{counts[v]}</span>
        </button>
      ))}
    </div>
  )
}
