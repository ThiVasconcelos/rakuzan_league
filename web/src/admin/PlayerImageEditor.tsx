import { useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { admin, type RosterPlayer } from './api'
import { type Action, type Run, useAction } from './action'
import { CENTER, decodeLogo, drawLogo, IMAGE_FRAME, LOGO_TYPES, logoPng, type Offset, slack } from './logo'
import { ActionStatus } from './Panel'
import { LogoZoom } from './TeamLogoEditor'

type Step = 'idle' | 'preview' | 'remove'

const QUIET: Action = { busy: null, done: null, error: null }

// A player's card image in the admin's roster editor (design-manual → Card
// image; asked by the admins, 2026-12-06): pick a file, frame it with the
// zoom in a 4:3 preview, save it — the card shows it in place of the main
// champion's art; or remove it after a confirm step.
export function PlayerImageEditor({ player, onSaved }: { player: RosterPlayer; onSaved: () => Promise<void> }) {
  const { t } = useTranslation('admin')
  const id = useId()
  const [action, runAction] = useAction()
  const [draft, setDraft] = useState<ImageBitmap | null>(null)
  const [zoom, setZoom] = useState(100)
  const [offset, setOffset] = useState<Offset>(CENTER)
  const drag = useRef<{ x: number; y: number; offset: Offset } | null>(null)
  const [removing, setRemoving] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const canvas = useRef<HTMLCanvasElement>(null)
  const confirmButton = useRef<HTMLButtonElement>(null)
  const step: Step = draft ? 'preview' : removing ? 'remove' : 'idle'
  const busy = action.busy !== null
  const [from, setFrom] = useState<Step>('idle')
  const run: Run = (key, write, done) => {
    setFrom(step)
    return runAction(key, write, done)
  }
  const names = { nickname: player.nickname }

  useEffect(() => (draft ? () => draft.close() : undefined), [draft])
  useEffect(() => {
    if (step !== 'idle') confirmButton.current?.focus()
  }, [step])
  useEffect(() => {
    if (draft && canvas.current) drawLogo(canvas.current, draft, zoom, IMAGE_FRAME, offset)
  }, [draft, zoom, offset])
  const over = draft ? slack(draft, zoom, IMAGE_FRAME) : CENTER
  const clamp = (v: number) => Math.max(-1, Math.min(1, v))
  // Dragging the preview slides the crop: a pointer's move in canvas pixels
  // against the overflow on each axis.
  const dragStart = (event: React.PointerEvent<HTMLCanvasElement>) => {
    if (!draft) return
    event.currentTarget.setPointerCapture(event.pointerId)
    drag.current = { x: event.clientX, y: event.clientY, offset }
  }
  const dragMove = (event: React.PointerEvent<HTMLCanvasElement>) => {
    if (!drag.current || !draft) return
    const ratio = IMAGE_FRAME.width / event.currentTarget.clientWidth
    const dx = (event.clientX - drag.current.x) * ratio
    const dy = (event.clientY - drag.current.y) * ratio
    setOffset({
      x: over.x > 0 ? clamp(drag.current.offset.x - (2 * dx) / over.x) : 0,
      y: over.y > 0 ? clamp(drag.current.offset.y - (2 * dy) / over.y) : 0,
    })
  }
  const dragEnd = () => {
    drag.current = null
  }

  const pick = (file: File | undefined) =>
    file &&
    run(
      'pick',
      async () => {
        const bitmap = await decodeLogo(file)
        setZoom(100)
        setOffset(CENTER)
        setDraft(bitmap)
      },
      '',
    )
  const save = async (bitmap: ImageBitmap) => {
    const write = async () => {
      await admin.playerImage(player.id, await logoPng(bitmap, zoom, IMAGE_FRAME, offset))
      await onSaved()
    }
    if (await run('save', write, t('image.saved', names))) setDraft(null)
  }
  const remove = async () => {
    const write = async () => {
      await admin.removePlayerImage(player.id)
      await onSaved()
    }
    if (await run('remove', write, t('image.removed', names))) setRemoving(false)
  }

  if (step === 'idle')
    return (
      <div className="card-image">
        <input
          ref={input}
          type="file"
          accept={LOGO_TYPES.join(',')}
          hidden
          onChange={(event) => {
            void pick(event.target.files?.[0])
            event.target.value = ''
          }}
        />
        <button
          className="btn btn--ghost btn--sm"
          type="button"
          aria-label={t('image.uploadOf', names)}
          aria-busy={action.busy === 'pick'}
          disabled={busy}
          onClick={() => input.current?.click()}
        >
          {t(player.imageUrl ? 'image.replace' : 'image.upload')}
        </button>
        {player.imageUrl && (
          <button className="btn btn--ghost btn--sm" type="button" aria-label={t('image.removeOf', names)} disabled={busy} onClick={() => setRemoving(true)}>
            {t('image.remove')}
          </button>
        )}
        <ActionStatus action={from === 'idle' || action.done ? action : QUIET} />
      </div>
    )

  return (
    <div className="panel-form card-image__form" role="group" aria-label={t(draft ? 'image.preview' : 'image.removeOf', names)}>
      <span className="card-image__preview">
        {draft ? (
          <canvas
            ref={canvas}
            className="card-image__canvas"
            width={IMAGE_FRAME.width}
            height={IMAGE_FRAME.height}
            role="img"
            aria-label={t('image.preview', names)}
            onPointerDown={dragStart}
            onPointerMove={dragMove}
            onPointerUp={dragEnd}
            onPointerCancel={dragEnd}
          />
        ) : (
          player.imageUrl && <img src={player.imageUrl} alt={t('image.current', names)} />
        )}
      </span>
      <div className="card-image__body">
        {draft ? (
          <>
            <p className="team-logo__title">{t('image.previewTitle')}</p>
            <p className="team-logo__hint" id={`${id}what`}>
              {t('image.previewHint')}
            </p>
            <LogoZoom bitmap={draft} zoom={zoom} onChange={setZoom} disabled={busy} frame={IMAGE_FRAME} />
            <p className="team-logo__hint">{t('image.dragHint')}</p>
            {(['x', 'y'] as const).map((axis) => (
              <div className="team-logo__zoom" key={axis}>
                <label htmlFor={`${id}${axis}`}>{t(axis === 'x' ? 'image.moveX' : 'image.moveY')}</label>
                <input
                  id={`${id}${axis}`}
                  type="range"
                  min={-100}
                  max={100}
                  step={1}
                  value={Math.round(offset[axis] * 100)}
                  disabled={busy || over[axis] === 0}
                  onChange={(event) => setOffset({ ...offset, [axis]: Number(event.target.value) / 100 })}
                />
                <output htmlFor={`${id}${axis}`} aria-hidden="true">
                  {over[axis] === 0 ? t('image.fits') : `${Math.round(offset[axis] * 100)}%`}
                </output>
              </div>
            ))}
          </>
        ) : (
          <p id={`${id}what`}>{t('image.removeWhat', names)}</p>
        )}
        <div className="panel-actions">
          <button
            ref={confirmButton}
            className={draft ? 'btn btn--primary btn--sm' : 'btn btn--danger btn--sm'}
            type="button"
            aria-describedby={`${id}what`}
            aria-busy={busy}
            disabled={busy}
            onClick={() => (draft ? save(draft) : remove())}
          >
            {t(draft ? 'image.save' : 'image.removeConfirm')}
          </button>
          <button className="btn btn--ghost btn--sm" type="button" disabled={busy} onClick={() => (draft ? setDraft(null) : setRemoving(false))}>
            {t('cancel')}
          </button>
        </div>
        <ActionStatus action={from === step ? action : QUIET} />
      </div>
    </div>
  )
}
