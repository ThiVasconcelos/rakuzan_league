import { useEffect, useId, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { ARENA_PATH } from '../routes'
import { BetScreen, type Tab, type TableProps } from './bets/BetScreen'

interface Props extends TableProps {
  open: boolean
  onClose: () => void
  // The view the window opens on (the slot machine from its cabinet).
  tab?: Tab
  // Shown under the greeting (the phone fallback explains itself here).
  note?: string
  // The skip toggle; omitted until it is available.
  skip?: { on: boolean; onChange: (on: boolean) => void }
}

// The isekai "system window" at Garen's table (docs/tavern.md): a real
// modal dialog over the scene, so it is readable and keyboard friendly.
// The bet screen mounts each time it opens, on the view asked for.
export function SystemWindow({ open, onClose, tab, note, skip, state, show, retry }: Props) {
  const { t } = useTranslation(['tavern', 'translation'])
  const dialog = useRef<HTMLDialogElement>(null)
  const title = useRef<HTMLHeadingElement>(null)
  const titleId = useId()
  const hintId = useId()

  // Focus starts on the title, so screen readers announce the window and
  // Tab goes on to its first control (the bet screen loads after opening).
  useEffect(() => {
    const el = dialog.current
    if (!el) return
    if (open && !el.open) {
      el.showModal()
      title.current?.focus()
    }
    if (!open && el.open) el.close()
  }, [open])

  return (
    <dialog ref={dialog} className="system-window" aria-labelledby={titleId} onClose={onClose}>
      <p className="system-window__tag">{t('system.tag')}</p>
      <h2 id={titleId} ref={title} className="system-window__title" tabIndex={-1}>
        {t('system.title')}
      </h2>
      <p className="system-window__lead">{t('system.greeting')}</p>
      {note && <p className="system-window__note">{note}</p>}
      {/* Gnar Fu (docs/arena.md): the arena is its own page. */}
      <Link className="btn btn--ghost btn--sm system-window__arena" to={ARENA_PATH}>
        {t('arena.play')} <span className="system-window__arena-shout">{t('arena.shout')}</span>
      </Link>

      {open && <BetScreen state={state} show={show} retry={retry} tab={tab} />}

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
        <button className="btn btn--ghost" type="button" onClick={() => dialog.current?.close()}>
          {t('system.close')}
        </button>
      </div>
      <p className="system-window__legal">{t('footer.legal', { ns: 'translation' })}</p>
    </dialog>
  )
}
