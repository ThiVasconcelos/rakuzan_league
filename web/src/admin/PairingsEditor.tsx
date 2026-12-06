import { type FormEvent, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Season, Stage, Team } from '../api'
import { Icon } from '../components/Icon'
import { TeamTag } from '../components/TeamTag'
import { stageTitle } from '../season'
import { useAction } from './action'
import { admin, codeOf, type Pairing } from './api'
import { checkRound, repeatsOf, roundChanged, roundOk, sameMatchup } from './model'
import { ActionStatus } from './Panel'

interface Props {
  season: Season
  stage: Stage // a regular season round
  teams: Map<number, Team>
  onSaved: () => Promise<void> // reloads the series
}

// A draft row: a series as the admin wants it, keyed for React while new.
interface Row extends Pairing {
  key: string
}

const rowsOf = (stage: Stage): Row[] =>
  stage.series.map((s) => ({ key: String(s.id), id: s.id, teamA: s.teamA ?? 0, teamB: s.teamB ?? 0 }))

// Who plays whom in a regular season round (design-manual → Panels,
// Pairings editor; docs/league_rules.md, Changing a round's pairings): a
// row per series, two team selects each, what breaks the round live, and
// the matchups another round holds before saving them anyway.
export function PairingsEditor({ season, stage, teams, onSaved }: Props) {
  const { t } = useTranslation('admin')
  const { t: tc } = useTranslation()
  const id = useId()
  const toggle = useRef<HTMLButtonElement>(null)
  const added = useRef(0)
  const [rows, setRows] = useState<Row[] | null>(null) // the draft; null while closed
  const [action, run] = useAction()

  const title = stageTitle(tc, stage)
  const tagOf = (team: number | null) => (team === null ? '?' : (teams.get(team)?.tag ?? '?'))
  // A withdrawn team plays no more: never an option, its walkover rows fixed.
  const active = season.teams.filter((team) => !team.withdrawn)
  const withdrawn = season.teams.filter((team) => team.withdrawn).map((team) => team.id)
  const options = active.toSorted((a, b) => a.tag.localeCompare(b.tag))

  function close() {
    setRows(null)
    toggle.current?.focus()
  }

  const head = (
    <div className="panel-actions">
      <button
        ref={toggle}
        className="btn btn--ghost btn--sm"
        type="button"
        aria-expanded={rows !== null}
        aria-controls={`${id}form`}
        onClick={() => (rows === null ? setRows(rowsOf(stage)) : close())}
      >
        {t(rows === null ? 'pairings.edit' : 'pairings.close')}
      </button>
      {rows === null && <ActionStatus action={action} />}
    </div>
  )
  if (rows === null) return <div className="pairings-edit">{head}</div>

  const teamIds = active.map((team) => team.id)
  const check = checkRound(rows, teamIds, withdrawn)
  const ok = roundOk(check)
  const repeats = ok ? repeatsOf(season.stages, stage, rows) : []
  const nameOf = (i: number) => (rows[i].id === undefined ? t('pairings.newSeries') : t('pairings.series', { n: i + 1 }))
  const issues = [
    ...(check.size === null ? [] : [t('pairings.issues.size', { count: check.size, teams: teamIds.length })]),
    ...check.unpicked.map((i) => t('pairings.issues.unpicked', { series: nameOf(i) })),
    ...check.self.map((i) => t('pairings.issues.self', { series: nameOf(i), team: tagOf(rows[i].teamA) })),
    ...check.twice.map((team) => t('pairings.issues.twice', { team: tagOf(team) })),
  ]

  const set = (i: number, side: 'teamA' | 'teamB', team: number) =>
    setRows(rows.map((r, j) => (j === i ? { ...r, [side]: team } : r)))

  // A new series takes the first two teams without one.
  const add = () => {
    added.current += 1
    const [a = 0, b = 0] = check.bye
    setRows([...rows, { key: `new-${added.current}`, teamA: a, teamB: b }])
  }

  const save = async (event: FormEvent) => {
    event.preventDefault()
    const series = rows.map(({ id, teamA, teamB }) => (id === undefined ? { teamA, teamB } : { id, teamA, teamB }))
    const write = () =>
      admin.pairings(stage.id, series, repeats.length > 0).catch(async (err: unknown) => {
        // Another round took the matchup since the season loaded: reload it,
        // so the warning shows and Save confirms the repeat.
        if (codeOf(err) === 'repeated_matchup') await onSaved()
        throw err
      })
    if (await run('save', write, t('pairings.saved'))) {
      close()
      await onSaved()
    }
  }

  const side = (i: number, field: 'teamA' | 'teamB', locked: boolean) => {
    const value = rows[i][field]
    const team = teams.get(value)
    if (locked)
      return (
        <span className="pairings-edit__side">
          {team && <TeamTag team={team} />}
          {team?.name}
        </span>
      )
    const invalid = check.unpicked.includes(i) || check.self.includes(i) || check.twice.includes(value)
    return (
      <span className="pairings-edit__side">
        {team ? (
          <TeamTag team={team} />
        ) : (
          <span className="tag" aria-hidden="true">
            ?
          </span>
        )}
        <select
          className="input"
          aria-label={t(field === 'teamA' ? 'pairings.sideA' : 'pairings.sideB', { series: nameOf(i) })}
          aria-invalid={invalid || undefined}
          value={value || ''}
          onChange={(event) => set(i, field, Number(event.target.value))}
        >
          {!team && (
            <option value="" disabled>
              {t('pairings.pick')}
            </option>
          )}
          {options.map((o) => (
            <option key={o.id} value={o.id}>
              {t('pairings.option', { tag: o.tag, name: o.name })}
            </option>
          ))}
        </select>
      </span>
    )
  }

  const need = rows.filter((r) => withdrawn.includes(r.teamA) || withdrawn.includes(r.teamB)).length + (check.size ?? Math.floor(teamIds.length / 2))
  const described = [issues.length > 0 && `${id}issues`, repeats.length > 0 && `${id}repeats`].filter(Boolean).join(' ')

  return (
    <div className="pairings-edit">
      {head}
      <form
        id={`${id}form`}
        className="panel-form pairings-edit__form"
        aria-label={t('pairings.form', { stage: title })}
        onSubmit={save}
      >
        <p className="text-muted">{t('pairings.hint')}</p>
        <ol className="pairings-edit__rows">
          {rows.map((row, i) => {
            const was = stage.series.find((s) => s.id === row.id)
            const locked = was !== undefined && was.scoreA !== null
            const changed = was !== undefined && !sameMatchup(was.teamA, was.teamB, row.teamA, row.teamB)
            return (
              <li key={row.key}>
                <div className="pairings-edit__row" role="group" aria-labelledby={`${id}row${row.key}`}>
                  <div className="pairings-edit__head">
                    <span className="pairings-edit__name" id={`${id}row${row.key}`}>
                      {nameOf(i)}
                    </span>
                    {was && changed && (
                      <span className="chip chip--accent">
                        {t('pairings.was', { a: tagOf(was.teamA), b: tagOf(was.teamB) })}
                      </span>
                    )}
                    {rows.length > need && !locked && (
                      <button
                        className="btn btn--ghost btn--sm"
                        type="button"
                        aria-label={t('pairings.removeNamed', { series: nameOf(i) })}
                        onClick={() => setRows(rows.filter((r) => r.key !== row.key))}
                      >
                        {t('pairings.remove')}
                      </button>
                    )}
                  </div>
                  <div className="pairings-edit__sides">
                    {side(i, 'teamA', locked)}
                    <span className="pairings-edit__versus" aria-hidden="true">
                      ×
                    </span>
                    {side(i, 'teamB', locked)}
                  </div>
                  {locked && <p className="text-muted">{t('pairings.locked')}</p>}
                </div>
              </li>
            )
          })}
        </ol>
        {rows.length < need && (
          <div className="panel-actions">
            <button className="btn btn--ghost btn--sm" type="button" onClick={add}>
              {t('pairings.add')}
            </button>
          </div>
        )}
        {issues.length > 0 && (
          <ul className="pairings-edit__issues" id={`${id}issues`} role="alert">
            {issues.map((issue) => (
              <li key={issue}>
                <Icon name="alert" />
                {issue}
              </li>
            ))}
          </ul>
        )}
        {ok && check.bye.length > 0 && (
          <p className="text-muted">{t('pairings.bye', { team: teams.get(check.bye[0])?.name ?? '' })}</p>
        )}
        {repeats.length > 0 && (
          <div className="notice notice--warning" id={`${id}repeats`}>
            <strong className="notice__title">{t('pairings.repeat.title')}</strong>
            {repeats.map((r) => (
              <p key={`${r.teamA}-${r.teamB}-${r.stage.id}`}>
                {t('pairings.repeat.held', { a: tagOf(r.teamA), b: tagOf(r.teamB), stage: stageTitle(tc, r.stage) })}
              </p>
            ))}
            <p>{t('pairings.repeat.hint')}</p>
          </div>
        )}
        <div className="panel-actions">
          <button
            className="btn btn--primary btn--sm"
            type="submit"
            disabled={!ok || !roundChanged(stage, rows) || action.busy !== null}
            aria-busy={action.busy === 'save'}
            aria-describedby={described || undefined}
          >
            {t(repeats.length > 0 ? 'pairings.saveAnyway' : 'pairings.save')}
          </button>
          <button className="btn btn--ghost btn--sm" type="button" onClick={close}>
            {t('cancel')}
          </button>
          <ActionStatus action={action} />
        </div>
      </form>
    </div>
  )
}
