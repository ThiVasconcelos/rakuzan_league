import { type FormEvent, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { type Position, POSITIONS } from '../api'
import { Icon } from '../components/Icon'
import { formatNumber } from '../format'
import { applyTeam, type ErrorCode, errorOf, type Requests, type TeamApplication, useWhen } from './api'
import { StatusChip } from './RequestList'
import { tagStyle } from './teamColor'
import { TextField } from './TextField'

// One starter per lane, the rest substitutes (docs/league_rules.md, Player
// registration).
const STARTERS = POSITIONS.filter((p) => p !== 'substitute')

// Refusals about one field of the application, or one field of a player.
const TAG_ERRORS: ErrorCode[] = ['invalid_tag', 'tag_taken']
const PLAYER_FIELD: Partial<Record<ErrorCode, keyof Row>> = {
  invalid_nickname: 'nickname',
  duplicate_nickname: 'nickname',
  invalid_riot_id: 'riotId',
  duplicate_riot_id: 'riotId',
  player_rostered: 'riotId',
  invalid_position: 'position',
  duplicate_position: 'position',
}
// About the roster as a whole: shown under the players.
const ROSTER_ERRORS: ErrorCode[] = ['roster_size', 'missing_position']

interface Row {
  key: number
  nickname: string
  riotId: string
  position: Position
}

// "Inscrever meu time" (docs/league_rules.md, Player registration): tag,
// name, color and players, pending an admin; then its status.
export function TeamFlow({ requests, reload }: { requests: Requests; reload: () => void }) {
  const open = requests.teamApplications.find((a) => a.status === 'pending' || a.status === 'approved')
  if (open) return <Application application={open} timeZone={requests.timezone} />
  return <TeamForm again={requests.teamApplications.length > 0} onSent={reload} />
}

// The application as sent: the team card with its players.
function Application({ application, timeZone }: { application: TeamApplication; timeZone: string }) {
  const { t } = useTranslation(['join', 'translation'])
  const when = useWhen(timeZone)
  const style = tagStyle(application.color)
  return (
    <article className="card card--team join-card" style={style}>
      <header className="card__header">
        <span className="tag tag--lg" style={style} aria-hidden="true">
          {application.tag}
        </span>
        <h3 className="card__title t-title">{application.name}</h3>
      </header>
      <p className="join-status">
        <StatusChip status={application.status} />
        <span>{t('requests.sent', { date: when(application.createdAt) })}</span>
      </p>
      <p className="join-text">{t(`team.status.${application.status === 'approved' ? 'approved' : 'pending'}`)}</p>
      <ul className="card__list join-roster">
        {application.players.map((p) => (
          <li key={p.riotId}>
            <span className="join-roster__position">{t(`position.${p.position}`, { ns: 'translation' })}</span>
            <span>{p.nickname}</span>
            <span className="join-roster__riot">{p.riotId}</span>
          </li>
        ))}
      </ul>
    </article>
  )
}

// The league's accent: a starting color that passes the check.
const startColor = () => getComputedStyle(document.documentElement).getPropertyValue('--color-accent').trim()

function TeamForm({ again, onSent }: { again: boolean; onSent: () => void }) {
  const { t, i18n } = useTranslation(['join', 'translation'])
  const id = useId()
  const [tag, setTag] = useState('')
  const [name, setName] = useState('')
  const [color, setColor] = useState(startColor)
  const [rows, setRows] = useState<Row[]>(() =>
    STARTERS.map((position, key) => ({ key, nickname: '', riotId: '', position })),
  )
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<{ code: ErrorCode; player?: number } | null>(null)

  const check = teamColor.check(color)
  // Two decimals: one would round 4.48 up to the 4.5 it fails.
  const ratio = (n: number) => formatNumber(n, i18n.language, { maximumFractionDigits: 2 })

  // Any change to the players clears the server's verdict: a refusal about
  // one player names them by their place, which a removal shifts.
  const edit = (key: number, change: Partial<Row>) => {
    setRows((all) => all.map((r) => (r.key === key ? { ...r, ...change } : r)))
    setError(null)
  }
  const remove = (key: number) => {
    setRows((all) => all.filter((r) => r.key !== key))
    setError(null)
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (busy) return
    if (!check.ok) {
      setError({ code: 'invalid_color' })
      return
    }
    setBusy(true)
    setError(null)
    try {
      await applyTeam({
        tag,
        name,
        color,
        players: rows.map(({ nickname, riotId, position }) => ({ nickname, riotId, position })),
      })
      onSent() // the requests reload with the application pending
    } catch (err) {
      const { code, player } = errorOf(err)
      setError({ code, player })
      setBusy(false)
    }
  }

  const code = error?.code
  const fieldError = (codes: ErrorCode[]) => (code && codes.includes(code) ? t(`errors.${code}`) : null)
  const rowError = (index: number, field: keyof Row) =>
    code && error?.player === index && PLAYER_FIELD[code] === field ? t(`errors.${code}`) : null
  const rosterError = code && ROSTER_ERRORS.includes(code) ? code : null
  const shownByField =
    code &&
    (TAG_ERRORS.includes(code) ||
      code === 'invalid_team_name' ||
      code === 'invalid_color' ||
      rosterError ||
      (error?.player !== undefined && PLAYER_FIELD[code]))
  const formError = code && !shownByField ? code : null

  return (
    <form className="join-form" onSubmit={submit} noValidate>
      {again && <p className="notice">{t('team.again')}</p>}
      <p className="join-text">{t('team.intro')}</p>
      <div className="join-fields">
        <TextField
          id={`${id}-tag`}
          label={t('team.tag.label')}
          hint={t('team.tag.hint')}
          error={fieldError(TAG_ERRORS)}
          value={tag}
          onChange={(value) => {
            setTag(value.toUpperCase())
            setError(null)
          }}
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          required
        />
        <TextField
          id={`${id}-name`}
          label={t('team.name.label')}
          hint={t('team.name.hint')}
          error={fieldError(['invalid_team_name'])}
          value={name}
          onChange={(value) => {
            setName(value)
            setError(null)
          }}
          autoComplete="off"
          required
        />
      </div>

      <div className="field">
        <label className="field__label" htmlFor={`${id}-color`}>
          {t('team.color.label')}
        </label>
        <div className="color-check">
          <input
            className="color-check__input"
            id={`${id}-color`}
            type="color"
            value={color}
            aria-describedby={`${id}-color-verdict`}
            onChange={(event) => {
              setColor(event.target.value)
              setError(null)
            }}
          />
          <span className="tag tag--lg" style={tagStyle(color)} aria-hidden="true">
            {tag || t('team.tag.preview')}
          </span>
          <code className="color-check__hex">{color}</code>
        </div>
        <p
          className={`color-check__verdict color-check__verdict--${check.ok ? 'pass' : 'fail'}`}
          id={`${id}-color-verdict`}
          role={code === 'invalid_color' ? 'alert' : undefined}
        >
          <Icon name={check.ok ? 'check' : 'alert'} />
          {check.ok
            ? t('team.color.pass', { tagText: ratio(check.tagText), page: ratio(check.page) })
            : check.tagText < teamColor.MIN_TAG_TEXT
              ? t('team.color.failTag', { ratio: ratio(check.tagText), min: ratio(teamColor.MIN_TAG_TEXT) })
              : t('team.color.failPage', { ratio: ratio(check.page), min: ratio(teamColor.MIN_PAGE) })}
        </p>
      </div>

      <fieldset className="join-players">
        <legend className="join-players__title">{t('team.players.title')}</legend>
        <p className="field__hint">{t('team.players.hint')}</p>
        <ol className="roster">
          {rows.map((row, index) => {
            const rowId = `${id}-p${row.key}`
            const number = formatNumber(index + 1, i18n.language)
            const positionError = rowError(index, 'position')
            return (
              <li key={row.key}>
                <fieldset className="roster__row">
                  <legend className="sr-only">{t('team.players.row', { number })}</legend>
                  <div className="field roster__position">
                    <label className="field__label" htmlFor={`${rowId}-position`}>
                      {t('team.players.position')}
                    </label>
                    <select
                      className="input"
                      id={`${rowId}-position`}
                      value={row.position}
                      aria-invalid={positionError ? true : undefined}
                      aria-describedby={positionError ? `${rowId}-position-note` : undefined}
                      onChange={(event) => edit(row.key, { position: event.target.value as Position })}
                    >
                      {POSITIONS.map((p) => (
                        <option key={p} value={p}>
                          {t(`position.${p}`, { ns: 'translation' })}
                        </option>
                      ))}
                    </select>
                    {positionError && (
                      <span className="field__error" id={`${rowId}-position-note`} role="alert">
                        {positionError}
                      </span>
                    )}
                  </div>
                  <div className="roster__nickname">
                    <TextField
                      id={`${rowId}-nickname`}
                      label={t('team.players.nickname')}
                      error={rowError(index, 'nickname')}
                      value={row.nickname}
                      onChange={(nickname) => edit(row.key, { nickname })}
                      autoComplete="off"
                      required
                    />
                  </div>
                  <div className="roster__riot">
                    <TextField
                      id={`${rowId}-riot`}
                      label={t('team.players.riotId')}
                      error={rowError(index, 'riotId')}
                      value={row.riotId}
                      onChange={(riotId) => edit(row.key, { riotId })}
                      placeholder={t('freeAgent.riotId.placeholder')}
                      autoComplete="off"
                      autoCapitalize="off"
                      spellCheck={false}
                      required
                    />
                  </div>
                  {index >= STARTERS.length && (
                    <button
                      className="btn btn--ghost btn--sm roster__remove"
                      type="button"
                      aria-label={t('team.players.remove', { number })}
                      onClick={() => remove(row.key)}
                    >
                      <Icon name="cross" />
                    </button>
                  )}
                </fieldset>
              </li>
            )
          })}
        </ol>
        {rosterError && (
          <p className="field__error" role="alert">
            {t(`errors.${rosterError}`)}
          </p>
        )}
        <button
          className="btn btn--ghost btn--sm roster__add"
          type="button"
          onClick={() =>
            setRows((all) => [
              ...all,
              { key: Math.max(...all.map((r) => r.key)) + 1, nickname: '', riotId: '', position: 'substitute' },
            ])
          }
        >
          {t('team.players.add')}
        </button>
      </fieldset>

      {formError && (
        <p className="field__error" role="alert">
          {t(`errors.${formError}`)}
        </p>
      )}
      <div className="join-actions">
        <button className="btn btn--primary" type="submit" aria-busy={busy}>
          {t('team.submit')}
        </button>
      </div>
    </form>
  )
}
