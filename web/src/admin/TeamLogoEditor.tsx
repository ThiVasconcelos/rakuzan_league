import { useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Team } from '../api'
import { teamStyle } from '../season'
import { admin } from './api'
import { type Action, type Run, useAction } from './action'
import { decodeLogo, drawLogo, fitZoom, type Frame, LOGO_TYPES, logoPng, MAX_ZOOM, SIDE } from './logo'
import { ActionStatus } from './Panel'

// The preview: the SIDE × SIDE pixels that go up, redrawn as the zoom moves.
// It sits inside a tag (.tag--logo) so it shows as the tags will.
export function LogoCanvas({ bitmap, zoom, label }: { bitmap: ImageBitmap; zoom: number; label: string }) {
  const canvas = useRef<HTMLCanvasElement>(null)
  useEffect(() => {
    if (canvas.current) drawLogo(canvas.current, bitmap, zoom)
  }, [bitmap, zoom])
  return <canvas ref={canvas} className="tag__logo" width={SIDE} height={SIDE} role="img" aria-label={label} />
}

interface ZoomProps {
  bitmap: ImageBitmap
  zoom: number
  onChange: (zoom: number) => void
  disabled?: boolean
  frame?: Frame // the square by default
}

// The zoom slider (design-manual → Team logo, Zoom): from the whole file
// fitting up to MAX_ZOOM, its value beside it.
export function LogoZoom({ bitmap, zoom, onChange, disabled, frame }: ZoomProps) {
  const { t } = useTranslation('admin')
  const id = useId()
  return (
    <div className="team-logo__zoom">
      <label htmlFor={id}>{t('logo.zoom')}</label>
      <input
        id={id}
        type="range"
        min={fitZoom(bitmap, frame)}
        max={MAX_ZOOM}
        step={1}
        value={zoom}
        aria-valuetext={t('logo.zoomValue', { zoom })}
        disabled={disabled}
        onChange={(event) => onChange(Number(event.target.value))}
      />
      {/* The slider says its value itself; an output would announce each step again. */}
      <output htmlFor={id} aria-hidden="true">
        {t('logo.zoomValue', { zoom })}
      </output>
    </div>
  )
}

interface Props {
  team: Team
  onSaved: () => Promise<void> // reloads the season: every tag takes the new image
}

type Step = 'idle' | 'preview' | 'remove'

const QUIET: Action = { busy: null, done: null, error: null }

// A team's image on its roster's head in the admin panel (design-manual →
// Team logo): pick a file, zoom it in its round preview, save it; or remove
// the image after a confirm step.
export function TeamLogoEditor({ team, onSaved }: Props) {
  const { t } = useTranslation('admin')
  const id = useId()
  const [action, runAction] = useAction()
  const [draft, setDraft] = useState<ImageBitmap | null>(null) // the picked file, decoded
  const [zoom, setZoom] = useState(100)
  const [removing, setRemoving] = useState(false)
  const input = useRef<HTMLInputElement>(null)
  const uploadButton = useRef<HTMLButtonElement>(null)
  const removeButton = useRef<HTMLButtonElement>(null)
  const confirmButton = useRef<HTMLButtonElement>(null)
  const step: Step = draft ? 'preview' : removing ? 'remove' : 'idle'
  const lastStep = useRef<Step>(step)
  const busy = action.busy !== null
  // The step the last write came from: a step shows only its own outcome;
  // the controls show theirs and a step's success, never a step's error.
  const [from, setFrom] = useState<Step>('idle')
  const run: Run = (key, write, done) => {
    setFrom(step)
    return runAction(key, write, done)
  }
  const names = { team: team.name }

  // The decoded file lives as long as the draft.
  useEffect(() => (draft ? () => draft.close() : undefined), [draft])

  // A step takes the focus to its confirm button; closing it gives the focus
  // back to the button that opened it, or Upload once Remove is gone.
  useEffect(() => {
    if (step !== 'idle') confirmButton.current?.focus()
    else if (lastStep.current !== 'idle')
      ((lastStep.current === 'remove' && removeButton.current) || uploadButton.current)?.focus()
    lastStep.current = step
  }, [step])

  const pick = (file: File | undefined) =>
    file &&
    run(
      'pick',
      async () => {
        const bitmap = await decodeLogo(file)
        setZoom(100)
        setDraft(bitmap)
      },
      '',
    )

  // The busy state lasts until the reloaded season shows the change.
  const save = async (bitmap: ImageBitmap) => {
    const write = async () => {
      await admin.logo(team.id, await logoPng(bitmap, zoom))
      await onSaved()
    }
    if (await run('save', write, t('logo.saved'))) setDraft(null)
  }

  const remove = async () => {
    const write = async () => {
      await admin.removeLogo(team.id)
      await onSaved()
    }
    if (await run('remove', write, t('logo.removed'))) setRemoving(false)
  }

  if (step === 'idle')
    return (
      <div className="team-logo">
        <input
          ref={input}
          type="file"
          accept={LOGO_TYPES.join(',')}
          hidden
          onChange={(event) => {
            void pick(event.target.files?.[0])
            event.target.value = '' // the same file again is a new pick
          }}
        />
        <button
          ref={uploadButton}
          className="btn btn--ghost btn--sm"
          type="button"
          aria-label={t('logo.uploadOf', names)}
          aria-busy={action.busy === 'pick'}
          disabled={busy}
          onClick={() => input.current?.click()}
        >
          {t('logo.upload')}
        </button>
        {team.logoUrl && (
          <button
            ref={removeButton}
            className="btn btn--danger btn--sm"
            type="button"
            aria-label={t('logo.removeOf', names)}
            disabled={busy}
            onClick={() => setRemoving(true)}
          >
            {t('logo.remove')}
          </button>
        )}
        <ActionStatus action={from === 'idle' || action.done ? action : QUIET} />
      </div>
    )

  return (
    <div className="panel-form team-logo__form" role="group" aria-label={t(draft ? 'logo.preview' : 'logo.removeOf', names)}>
      <span className="tag tag--logo team-logo__preview" style={teamStyle(team)}>
        {draft ? (
          <LogoCanvas bitmap={draft} zoom={zoom} label={t('logo.preview', names)} />
        ) : team.logoUrl ? (
          <img className="tag__logo" src={team.logoUrl} alt={t('logo.current', names)} />
        ) : (
          team.tag // for a moment once removed
        )}
      </span>
      <div className="team-logo__body">
        {draft ? (
          <>
            <p className="team-logo__title">{t('logo.previewTitle')}</p>
            <p className="team-logo__hint" id={`${id}what`}>
              {t('logo.previewHint')}
            </p>
            <LogoZoom bitmap={draft} zoom={zoom} onChange={setZoom} disabled={busy} />
          </>
        ) : (
          <p id={`${id}what`}>{t('logo.removeWhat', names)}</p>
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
            {t(draft ? 'logo.save' : 'logo.removeConfirm')}
          </button>
          <button
            className="btn btn--ghost btn--sm"
            type="button"
            disabled={busy}
            onClick={() => (draft ? setDraft(null) : setRemoving(false))}
          >
            {t('cancel')}
          </button>
        </div>
        <ActionStatus action={from === step ? action : QUIET} />
      </div>
    </div>
  )
}
