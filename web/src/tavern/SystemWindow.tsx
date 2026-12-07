import { useEffect, useId, useRef } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Icon } from '../components/Icon'
import { formatNumber } from '../format'
import { ARENA_PATH } from '../routes'
import { BetScreen, type Tab, type TableProps } from './bets/BetScreen'

const KLEPTO_ICON = 'https://ddragon.leagueoflegends.com/cdn/img/perk-images/Styles/Inspiration/Kleptomancy/Kleptomancy.png'
const ARENA_FALLBACK = { prize: 10, kleptoStake: 25, kleptoPrize: 50 } // until the table loads (bets.DefaultRules)

interface Props extends TableProps {
  open: boolean
  onClose: () => void
  // The view the window opens on (the slot machine from its cabinet).
  tab?: Tab
  // Shown under the greeting (the phone fallback explains itself here).
  note?: string
  // The skip toggle; omitted until it is available.
  skip?: { on: boolean; onChange: (on: boolean) => void }
  // Stays open: no close button, Esc does nothing, the way out is a link
  // back to the site (the user, 2026-12-07: "deixa a janela do sistema
  // aberta sempre, já que a taverna tá pausada").
  persistent?: boolean
}

// The isekai "system window" at Garen's table (docs/tavern.md): a real
// modal dialog over the scene, so it is readable and keyboard friendly.
// The bet screen mounts each time it opens, on the view asked for.
export function SystemWindow({ open, onClose, tab, note, skip, persistent, state, show, retry }: Props) {
  const { t, i18n } = useTranslation(['tavern', 'translation'])
  const n = (value: number) => formatNumber(value, i18n.language)
  const money = state.status === 'ready' ? state.table.rules.arena : ARENA_FALLBACK
  // Under the line, the call changes: go work (the user, 2026-12-07:
  // "quem ficar quebrado vai ter que trabalhar para recuperar na arena").
  const poor = state.status === 'ready' && state.table.wallet.balance < state.table.rules.arenaCtaBelow
  const promoId = useId()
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
      // A persistent window is not modal: the page behind stays live, so
      // the corner's "Voltar ao site" works with it open (the user,
      // 2026-12-07). Otherwise a real modal, focus trapped inside.
      if (persistent) el.show()
      else el.showModal()
      title.current?.focus()
    }
    if (!open && el.open) el.close()
  }, [open, persistent])

  return (
    <dialog
      ref={dialog}
      className={persistent ? 'system-window system-window--free' : 'system-window'}
      aria-labelledby={titleId}
      onClose={onClose}
      onCancel={(e) => {
        if (persistent) e.preventDefault() // Esc: the window stays
      }}
    >
      <p className="system-window__tag">{t('system.tag')}</p>
      <h2 id={titleId} ref={title} className="system-window__title" tabIndex={-1}>
        {t('system.title')}
      </h2>
      <p className="system-window__lead">{t('system.greeting')}</p>
      {note && <p className="system-window__note">{note}</p>}
      {/* Gnar Fu's call (design-manual → System window): the arena is its own page. */}
      <section className="arena-promo" aria-labelledby={promoId}>
        <div className="slot__bulbs" aria-hidden="true">
          {Array.from({ length: 24 }, (_, i) => (
            <i key={i} style={{ '--i': i } as React.CSSProperties} />
          ))}
        </div>
        <span className={`chip ${poor ? 'chip--warning' : 'chip--accent'} arena-promo__new`}>{poor ? t('arena.workChip') : t('arena.new')}</span>
        <h3 id={promoId} className="arena-promo__title">
          {t('arena.title')} <span className="arena-promo__shout">{poor ? t('arena.workShout') : t('arena.shout')}</span>
        </h3>
        <p className="arena-promo__prize">
          <strong>{t('arena.prize', { n: n(money.prize) })}</strong> {t('arena.perWin')}
        </p>
        <p className="arena-promo__pitch">{poor ? t('arena.workPitch') : t('arena.pitch')}</p>
        <p className="arena-promo__klepto">
          <img src={KLEPTO_ICON} alt="" loading="lazy" />
          {t('arena.klepto', { stake: n(money.kleptoStake), prize: n(money.kleptoPrize) })}
        </p>
        <Link className="btn btn--primary arena-promo__cta" to={ARENA_PATH}>
          {poor ? t('arena.work') : t('arena.play')}
          <Icon name="chevron-right" />
        </Link>
      </section>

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
        {persistent ? (
          <Link className="btn btn--ghost" to="/">
            {t('exit')}
          </Link>
        ) : (
          <button className="btn btn--ghost" type="button" onClick={() => dialog.current?.close()}>
            {t('system.close')}
          </button>
        )}
      </div>
      <p className="system-window__legal">{t('footer.legal', { ns: 'translation' })}</p>
    </dialog>
  )
}
