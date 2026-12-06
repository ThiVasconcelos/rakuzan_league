import { type FormEvent, useEffect, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { POSITIONS, type Position, type Season, type Team } from '../api'
import { Icon } from '../components/Icon'
import { TeamTag } from '../components/TeamTag'
import { zonedParts } from '../dates'
import type { TeamApplication } from '../join/api'
import { tagStyle } from '../join/teamColor'
import { TextField } from '../join/TextField'
import type { PlayerSummary } from '../players/api'
import { admin, type Disposition, type ErrorCode, type NewPlayer, president, type TeamInput, type UserRef, useLoad } from './api'
import { useAction } from './action'
import { ActionStatus } from './Panel'
import { decodeLogo, LOGO_TYPES, logoPng } from './logo'
import { LogoCanvas, LogoZoom, TeamLogoEditor } from './TeamLogoEditor'

// The Teams tab (design-manual → Panels, Teams editor; docs/league_rules.md,
// Managing teams): a team joins before the first stage starts; any team is
// edited, or removed with a disposition for each of its players.

interface Props {
  season: Season
  onSaved: () => Promise<void> // reloads the season and the rosters
}

const DEFAULT_COLOR = '#2e6afe'

// A player the roster flow refused when the team was created.
interface LeftOut {
  nickname: string
  riotId: string
  reason: ErrorCode | 'logo'
}

// Whether the season's first stage has begun today, in its time zone: the
// server refuses a new team from then on (season_started).
const seasonStarted = (season: Season) =>
  season.stages.length > 0 && zonedParts(new Date(), season.timezone).date >= season.stages[0].startsOn

export function TeamsEditor({ season, onSaved }: Props) {
  const { t } = useTranslation('admin')
  const id = useId()
  const toggle = useRef<HTMLButtonElement>(null)
  const [creating, setCreating] = useState(false)
  const [leftOut, setLeftOut] = useState<{ name: string; players: LeftOut[] } | null>(null)
  const [action, run] = useAction()
  const started = seasonStarted(season)

  const close = () => {
    setCreating(false)
    toggle.current?.focus()
  }

  return (
    <div className="teams-edit">
      <p className="text-muted">{t('teams.intro')}</p>
      {started ? (
        <p className="text-muted">{t('teams.started')}</p>
      ) : (
        <div className="panel-actions">
          <button
            ref={toggle}
            className="btn btn--primary btn--sm"
            type="button"
            aria-expanded={creating}
            aria-controls={`${id}new`}
            onClick={() => (creating ? close() : setCreating(true))}
          >
            {t(creating ? 'teams.closeNew' : 'teams.new')}
          </button>
          {!creating && <ActionStatus action={action} />}
        </div>
      )}
      {creating && (
        <NewTeamForm
          id={`${id}new`}
          run={run}
          action={action}
          onCancel={close}
          onCreated={async (name, players) => {
            setLeftOut(players.length > 0 ? { name, players } : null)
            close()
            await onSaved()
          }}
        />
      )}
      {leftOut && (
        <div className="notice notice--warning" role="status">
          <strong className="notice__title">{t('teams.failedTitle', { name: leftOut.name })}</strong>
          {leftOut.players.map((p) => (
            <p key={`${p.riotId}-${p.reason}`}>
              {p.reason === 'logo'
                ? t('teams.imageNotSaved')
                : t('teams.failedPlayer', { nickname: p.nickname, riotId: p.riotId, reason: t(`errors.${p.reason}`) })}
            </p>
          ))}
          <p>{t('teams.failedHint')}</p>
        </div>
      )}
      <div className="teams-edit__list">
        {season.teams.map((team) => (
          <TeamCard key={team.id} season={season} team={team} started={started} onSaved={onSaved} />
        ))}
      </div>
    </div>
  )
}

// The fields a team is made of, shared by the create and edit forms.
function TeamFields({
  id,
  value,
  onChange,
  tagLocked,
}: {
  id: string
  value: TeamInput
  onChange: (value: TeamInput) => void
  tagLocked: boolean
}) {
  const { t } = useTranslation('admin')
  const { t: tj } = useTranslation('join')
  const check = teamColor.check(value.color)
  const ratio = (n: number) => n.toFixed(1)
  return (
    <div className="teams-edit__fields">
      <TextField
        id={`${id}tag`}
        label={t('teams.tag')}
        hint={t(tagLocked ? 'teams.tagLocked' : 'teams.tagHint')}
        value={value.tag}
        onChange={(tag) => onChange({ ...value, tag: tag.toUpperCase() })}
        disabled={tagLocked}
        maxLength={5}
        autoComplete="off"
        spellCheck={false}
        required
      />
      <TextField
        id={`${id}name`}
        label={t('teams.name')}
        value={value.name}
        onChange={(name) => onChange({ ...value, name })}
        maxLength={32}
        autoComplete="off"
        required
      />
      <div className="field">
        <label className="field__label" htmlFor={`${id}color`}>
          {t('teams.color')}
        </label>
        <div className="color-check">
          <input
            className="color-check__input"
            id={`${id}color`}
            type="color"
            value={value.color}
            aria-describedby={`${id}verdict`}
            onChange={(event) => onChange({ ...value, color: event.target.value })}
          />
          <span className="tag tag--lg" style={tagStyle(value.color)} aria-hidden="true">
            {value.tag || tj('team.tag.preview')}
          </span>
          <code className="color-check__hex">{value.color}</code>
        </div>
        <p className={`color-check__verdict color-check__verdict--${check.ok ? 'pass' : 'fail'}`} id={`${id}verdict`}>
          <Icon name={check.ok ? 'check' : 'alert'} />
          {check.ok
            ? tj('team.color.pass', { tagText: ratio(check.tagText), page: ratio(check.page) })
            : check.tagText < teamColor.MIN_TAG_TEXT
              ? tj('team.color.failTag', { ratio: ratio(check.tagText), min: ratio(teamColor.MIN_TAG_TEXT) })
              : tj('team.color.failPage', { ratio: ratio(check.page), min: ratio(teamColor.MIN_PAGE) })}
        </p>
      </div>
    </div>
  )
}

// A row of the new team's players: typed by Riot ID, or a free agent picked
// from the board (their nickname and Riot ID fixed).
type Row = { key: string; position: Position | '' } & (
  | { kind: 'riot'; nickname: string; riotId: string }
  | { kind: 'free'; playerId: number; nickname: string; riotId: string }
)

interface NewTeamProps {
  id: string
  run: ReturnType<typeof useAction>[1]
  action: ReturnType<typeof useAction>[0]
  onCancel: () => void
  onCreated: (name: string, leftOut: LeftOut[]) => Promise<void>
}

function NewTeamForm({ id, run, action, onCancel, onCreated }: NewTeamProps) {
  const { t } = useTranslation('admin')
  const { t: tc } = useTranslation()
  const [applications] = useLoad(admin.applications)
  const [board] = useLoad(president.freeAgents)
  const [team, setTeam] = useState<TeamInput>({ tag: '', name: '', color: DEFAULT_COLOR })
  const [applicationId, setApplicationId] = useState(0)
  const [filled, setFilled] = useState<string | null>(null)
  const [rows, setRows] = useState<Row[]>([])
  const [pick, setPick] = useState(0) // the free agent select
  const [logo, setLogo] = useState<{ bitmap: ImageBitmap; zoom: number } | null>(null)
  const added = useRef(0)
  const file = useRef<HTMLInputElement>(null)
  const busy = action.busy !== null
  const taken = new Set(rows.flatMap((r) => (r.kind === 'free' ? [r.playerId] : [])))
  const freeAgents = (board.status === 'ready' ? board.value : []).filter((p) => !taken.has(p.id))
  const apps = applications.status === 'ready' ? applications.value : []

  useEffect(() => (logo ? () => logo.bitmap.close() : undefined), [logo])

  const key = () => `row-${++added.current}`
  const addRow = () => setRows([...rows, { key: key(), kind: 'riot', nickname: '', riotId: '', position: '' }])
  const addFreeAgent = (p: PlayerSummary) =>
    setRows([...rows, { key: key(), kind: 'free', playerId: p.id, nickname: p.nickname, riotId: p.riotId ?? '', position: '' }])
  const setRow = (i: number, change: Partial<Row>) => setRows(rows.map((r, j) => (j === i ? ({ ...r, ...change } as Row) : r)))

  const fill = (app: TeamApplication & { user: UserRef }) => {
    setTeam({ tag: app.tag, name: app.name, color: app.color })
    setApplicationId(app.id)
    setRows(app.players.map((p) => ({ key: key(), kind: 'riot', nickname: p.nickname, riotId: p.riotId, position: p.position })))
    setFilled(app.name)
  }

  const chooseImage = async (picked: File | undefined) => {
    if (!picked) return
    await run(
      'image',
      async () => {
        const bitmap = await decodeLogo(picked)
        setLogo({ bitmap, zoom: 100 })
      },
      '',
    )
  }

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    const riot = rows.filter((r) => r.kind === 'riot')
    const players: NewPlayer[] = riot.map((r) => ({ nickname: r.nickname.trim(), riotId: r.riotId.trim(), position: r.position }))
    const freeAgentsPicked = rows.flatMap((r) => (r.kind === 'free' ? [{ playerId: r.playerId, position: r.position }] : []))
    const leftOut: LeftOut[] = []
    const write = async () => {
      const created = await admin.createTeam({ ...team, players, freeAgents: freeAgentsPicked, applicationId })
      for (const f of created.failed) leftOut.push({ ...players[f.index], reason: f.error as ErrorCode })
      if (logo) await admin.logo(created.id, await logoPng(logo.bitmap, logo.zoom)).catch(() => leftOut.push({ nickname: '', riotId: '', reason: 'logo' }))
    }
    if (await run('create', write, t('teams.created', { name: team.name }))) await onCreated(team.name, leftOut)
  }

  return (
    <form id={id} className="panel-form teams-edit__form" aria-label={t('teams.form')} onSubmit={submit}>
      {apps.length > 0 && (
        <div className="panel-actions">
          <label className="field">
            <span className="field__label">{t('teams.fromApplication')}</span>
            <select className="input" value={applicationId || ''} onChange={(event) => setApplicationId(Number(event.target.value))}>
              <option value="">—</option>
              {apps.map((a) => (
                <option key={a.id} value={a.id}>
                  {t('teams.applicationOption', { tag: a.tag, name: a.name, user: a.user.name })}
                </option>
              ))}
            </select>
          </label>
          <button
            className="btn btn--ghost btn--sm"
            type="button"
            disabled={!apps.some((a) => a.id === applicationId)}
            onClick={() => {
              const app = apps.find((a) => a.id === applicationId)
              if (app) fill(app)
            }}
          >
            {t('teams.fill')}
          </button>
          <span className="panel-status" role="status">
            {filled && (
              <>
                <Icon name="check" />
                {t('teams.filled', { name: filled })}
              </>
            )}
          </span>
        </div>
      )}
      <TeamFields id={id} value={team} onChange={setTeam} tagLocked={false} />
      <div className="teams-edit__logo">
        <input
          ref={file}
          type="file"
          accept={LOGO_TYPES.join(',')}
          hidden
          onChange={(event) => {
            void chooseImage(event.target.files?.[0])
            event.target.value = ''
          }}
        />
        {logo && (
          <>
            <span className="tag tag--logo team-logo__preview" style={tagStyle(team.color)}>
              <LogoCanvas bitmap={logo.bitmap} zoom={logo.zoom} label={t('teams.imagePreview', { team: team.name || team.tag })} />
            </span>
            <LogoZoom bitmap={logo.bitmap} zoom={logo.zoom} onChange={(zoom) => setLogo({ ...logo, zoom })} disabled={busy} />
          </>
        )}
        <button
          className="btn btn--ghost btn--sm"
          type="button"
          aria-busy={action.busy === 'image'}
          disabled={busy}
          onClick={() => (logo ? setLogo(null) : file.current?.click())}
        >
          {t(logo ? 'teams.dropImage' : 'teams.chooseImage')}
        </button>
      </div>
      <fieldset className="teams-edit__players">
        <legend>{t('teams.players')}</legend>
        {rows.map((row, i) => {
          const name = row.nickname || t('teams.player', { n: i + 1 })
          return (
            <div key={row.key} className="teams-edit__player">
              {row.kind === 'riot' ? (
                <>
                  <TextField
                    id={`${id}nick${row.key}`}
                    label={t('form.nickname')}
                    value={row.nickname}
                    onChange={(nickname) => setRow(i, { nickname })}
                    maxLength={24}
                    required
                  />
                  <TextField
                    id={`${id}riot${row.key}`}
                    label={t('form.riotId')}
                    value={row.riotId}
                    onChange={(riotId) => setRow(i, { riotId })}
                    placeholder={t('freeAgent.riotId.placeholder', { ns: 'join' })}
                    autoComplete="off"
                    spellCheck={false}
                    required
                  />
                </>
              ) : (
                <span className="teams-edit__who">
                  {row.nickname} <span className="text-muted">{row.riotId}</span>
                  <span className="chip chip--accent">{t('teams.freeAgent')}</span>
                </span>
              )}
              <label className="field">
                <span className="field__label">{t('form.position')}</span>
                <select
                  className="input"
                  value={row.position}
                  onChange={(event) => setRow(i, { position: event.target.value as Position | '' })}
                >
                  <option value="">{t('roster.positionUnset')}</option>
                  {POSITIONS.map((pos) => (
                    <option key={pos} value={pos}>
                      {tc(`position.${pos}`)}
                    </option>
                  ))}
                </select>
              </label>
              <button
                className="btn btn--ghost btn--sm"
                type="button"
                aria-label={t('teams.removePlayer', { nickname: name })}
                onClick={() => setRows(rows.filter((r) => r.key !== row.key))}
              >
                {t('pairings.remove')}
              </button>
            </div>
          )
        })}
      </fieldset>
      <div className="panel-actions">
        <button className="btn btn--ghost btn--sm" type="button" onClick={addRow}>
          {t('teams.addPlayer')}
        </button>
        {freeAgents.length > 0 && (
          <>
            <label className="field">
              <span className="sr-only">{t('teams.freeAgentPick')}</span>
              <select className="input input--sm" value={pick || ''} onChange={(event) => setPick(Number(event.target.value))}>
                <option value="">{t('teams.freeAgentPick')}</option>
                {freeAgents.map((p) => (
                  <option key={p.id} value={p.id}>
                    {t('teams.freeAgentOption', { nickname: p.nickname, riotId: p.riotId ?? t('roster.noRiotId') })}
                  </option>
                ))}
              </select>
            </label>
            <button
              className="btn btn--ghost btn--sm"
              type="button"
              disabled={!freeAgents.some((p) => p.id === pick)}
              onClick={() => {
                const p = freeAgents.find((q) => q.id === pick)
                if (p) addFreeAgent(p)
                setPick(0)
              }}
            >
              {t('teams.addFreeAgent')}
            </button>
          </>
        )}
      </div>
      <div className="panel-actions">
        <button className="btn btn--primary btn--sm" type="submit" aria-busy={action.busy === 'create'} disabled={busy}>
          {t('teams.create')}
        </button>
        <button className="btn btn--ghost btn--sm" type="button" disabled={busy} onClick={onCancel}>
          {t('cancel')}
        </button>
        <ActionStatus action={action} />
      </div>
    </form>
  )
}

interface CardProps {
  season: Season
  team: Team
  started: boolean
  onSaved: () => Promise<void>
}

type Step = 'idle' | 'edit' | 'remove'

// One team: its head, then Edit or Remove team, each opening its step below.
function TeamCard({ season, team, started, onSaved }: CardProps) {
  const { t } = useTranslation('admin')
  const id = useId()
  const [step, setStep] = useState<Step>('idle')
  const [draft, setDraft] = useState<TeamInput>({ tag: team.tag, name: team.name, color: team.color })
  const [dispositions, setDispositions] = useState<Record<number, Disposition>>({})
  const [action, run] = useAction()
  const editButton = useRef<HTMLButtonElement>(null)
  const removeButton = useRef<HTMLButtonElement>(null)
  const confirm = useRef<HTMLButtonElement>(null)
  const lastStep = useRef<Step>('idle')
  const busy = action.busy !== null
  const names = { team: team.name }

  // The team's series without a result, and whether any has one: a removal
  // is a withdrawal then (docs/league_rules.md, Managing teams).
  const mine = season.stages.flatMap((st) => st.series.filter((s) => s.teamA === team.id || s.teamB === team.id))
  const hasResult = mine.some((s) => s.scoreA !== null)
  const remaining = mine.filter((s) => s.scoreA === null).length

  // A step takes the focus to its confirm button; closing it gives the focus
  // back to the button that opened it.
  useEffect(() => {
    if (step !== 'idle') confirm.current?.focus()
    else if (lastStep.current === 'edit') editButton.current?.focus()
    else if (lastStep.current === 'remove') removeButton.current?.focus()
    lastStep.current = step
  }, [step])

  const openEdit = () => {
    setDraft({ tag: team.tag, name: team.name, color: team.color })
    setStep('edit')
  }
  const openRemove = () => {
    setDispositions(Object.fromEntries(team.roster.map((r) => [r.playerId, 'remove' as Disposition])))
    setStep('remove')
  }
  const everyone = (d: Disposition) => setDispositions(Object.fromEntries(team.roster.map((r) => [r.playerId, d])))

  const save = async (event: FormEvent) => {
    event.preventDefault()
    const write = async () => {
      await admin.editTeam(team.id, draft)
      await onSaved()
    }
    if (await run('edit', write, t('teams.saved'))) setStep('idle')
  }

  const remove = async () => {
    const write = async () => {
      const done = await admin.removeTeam(team.id, dispositions)
      await onSaved()
      return done
    }
    const ok = await run('remove', write, (done) =>
      done.withdrawn ? t('teams.withdrew', { team: team.name, count: done.series }) : t('teams.removed', names),
    )
    if (ok) setStep('idle')
  }

  return (
    <article className="card teams-edit__team" aria-labelledby={`${id}name`}>
      <div className="teams-edit__head">
        <TeamTag team={team} size="lg" />
        <span className="teams-edit__name" id={`${id}name`}>
          {team.name}
        </span>
        <span className="chip">{team.tag}</span>
        <span className="chip">{t('roster.count', { count: team.roster.length })}</span>
        {team.withdrawn && (
          <span className="chip chip--warning">
            <Icon name="alert" />
            {t('teams.withdrawn')}
          </span>
        )}
      </div>
      {!team.withdrawn && <TeamLogoEditor team={team} onSaved={onSaved} />}
      {!team.withdrawn && (
        <div className="panel-actions">
          <button
            ref={editButton}
            className="btn btn--ghost btn--sm"
            type="button"
            aria-label={t('teams.editOf', names)}
            aria-expanded={step === 'edit'}
            disabled={busy}
            onClick={() => (step === 'edit' ? setStep('idle') : openEdit())}
          >
            {t('teams.edit')}
          </button>
          <button
            ref={removeButton}
            className="btn btn--danger btn--sm"
            type="button"
            aria-label={t('teams.removeOf', names)}
            aria-expanded={step === 'remove'}
            disabled={busy}
            onClick={() => (step === 'remove' ? setStep('idle') : openRemove())}
          >
            {t('teams.remove')}
          </button>
          {step === 'idle' && <ActionStatus action={action} />}
        </div>
      )}
      {step === 'edit' && (
        <form className="panel-form teams-edit__form" aria-label={t('teams.editOf', names)} onSubmit={save}>
          <TeamFields id={`${id}edit`} value={draft} onChange={setDraft} tagLocked={started} />
          <div className="panel-actions">
            <button ref={confirm} className="btn btn--primary btn--sm" type="submit" aria-busy={action.busy === 'edit'} disabled={busy}>
              {t('teams.save')}
            </button>
            <button className="btn btn--ghost btn--sm" type="button" disabled={busy} onClick={() => setStep('idle')}>
              {t('cancel')}
            </button>
            <ActionStatus action={action} />
          </div>
        </form>
      )}
      {step === 'remove' && (
        <div className="panel-form teams-edit__remove" role="group" aria-label={t('teams.removeOf', names)}>
          <p id={`${id}what`}>{t(hasResult ? 'teams.removeWithdraw' : 'teams.removeDelete', { team: team.name, count: remaining })}</p>
          {team.roster.length === 0 ? (
            <p className="text-muted">{t('teams.noPlayers')}</p>
          ) : (
            <>
              <div className="panel-actions">
                <span className="text-muted">{t('teams.everyone')}</span>
                <button className="btn btn--ghost btn--sm" type="button" onClick={() => everyone('remove')}>
                  {t('teams.leave')}
                </button>
                <button className="btn btn--ghost btn--sm" type="button" onClick={() => everyone('free_agent')}>
                  {t('teams.release')}
                </button>
              </div>
              <ul className="teams-edit__dispositions">
                {team.roster.map((r) => (
                  <li key={r.playerId} className="teams-edit__disposition">
                    {r.nickname}
                    <div className="segmented" role="group" aria-label={t('teams.dispositionOf', { nickname: r.nickname })}>
                      {(['remove', 'free_agent'] as const).map((d) => (
                        <button
                          key={d}
                          type="button"
                          className="segmented__option"
                          aria-pressed={dispositions[r.playerId] === d}
                          onClick={() => setDispositions({ ...dispositions, [r.playerId]: d })}
                        >
                          {t(d === 'remove' ? 'teams.leave' : 'teams.release')}
                        </button>
                      ))}
                    </div>
                  </li>
                ))}
              </ul>
            </>
          )}
          <div className="panel-actions">
            <button
              ref={confirm}
              className="btn btn--danger btn--sm"
              type="button"
              aria-describedby={`${id}what`}
              aria-busy={action.busy === 'remove'}
              disabled={busy}
              onClick={remove}
            >
              {t('teams.confirmRemove', names)}
            </button>
            <button className="btn btn--ghost btn--sm" type="button" disabled={busy} onClick={() => setStep('idle')}>
              {t('cancel')}
            </button>
            <ActionStatus action={action} />
          </div>
        </div>
      )}
    </article>
  )
}
