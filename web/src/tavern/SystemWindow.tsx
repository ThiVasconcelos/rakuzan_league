import { useEffect, useId, useRef } from 'react'
import { useTranslation } from 'react-i18next'

interface Props {
  open: boolean
  onClose: () => void
  // Shown under the greeting (the phone fallback explains itself here).
  note?: string
  // The skip toggle; omitted until it is available.
  skip?: { on: boolean; onChange: (on: boolean) => void }
}

// The isekai "system window" at Garen's table (docs/tavern.md): a real
// modal dialog over the scene, so it is readable and keyboard friendly.
// Balance and bets are placeholders until the betting API exists.
export function SystemWindow({ open, onClose, note, skip }: Props) {
  const { t } = useTranslation(['tavern', 'translation'])
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  const hintId = useId()

  useEffect(() => {
    const el = dialog.current
    if (!el) return
    if (open && !el.open) el.showModal()
    if (!open && el.open) el.close()
  }, [open])

  return (
    <dialog ref={dialog} className="system-window" aria-labelledby={titleId} onClose={onClose}>
      <p className="system-window__tag">{t('system.tag')}</p>
      <h2 id={titleId} className="system-window__title">
        {t('system.title')}
      </h2>
      <p className="system-window__lead">{t('system.greeting')}</p>
      {note && <p className="system-window__note">{note}</p>}

      <dl className="system-window__stat">
        <dt>{t('system.balance')}</dt>
        <dd>
          <span className="system-window__value" aria-hidden="true">
            {t('system.unknown')}
          </span>{' '}
          {t('system.currency')}
          <span className="system-window__soon">{t('system.soon')}</span>
        </dd>
      </dl>

      <section className="system-window__section">
        <h3>{t('system.bets')}</h3>
        <p>{t('system.betsSoon')}</p>
      </section>
      <section className="system-window__section">
        <h3>{t('system.notifications')}</h3>
        <p>{t('system.noNotifications')}</p>
      </section>

      {skip && (
        <div className="system-window__section">
          <label className="system-window__toggle">
            <input
              type="checkbox"
              role="switch"
              checked={skip.on}
              aria-describedby={hintId}
              onChange={(event) => skip.onChange(event.target.checked)}
            />
            {t('system.skip')}
          </label>
          <p id={hintId} className="system-window__hint">
            {t('system.skipHint')}
          </p>
        </div>
      )}

      <div className="system-window__actions">
        <button className="btn btn--primary" type="button" onClick={() => dialog.current?.close()}>
          {t('system.close')}
        </button>
      </div>
      <p className="system-window__legal">{t('footer.legal', { ns: 'translation' })}</p>
    </dialog>
  )
}
