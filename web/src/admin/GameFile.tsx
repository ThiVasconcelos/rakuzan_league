import { type DragEvent, useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Team } from '../api'
import { Icon } from '../components/Icon'
import { TeamTag } from '../components/TeamTag'
import { formatDateTime, formatNumber } from '../format'
import { admin, codeOf, type ErrorCode, type GameFileAnswer, type SeriesGame } from './api'

// The game file (docs/league_rules.md, Championship games → Game files;
// design-manual → Series editor): the match a player exported from the
// client (web/public/ferramentas/exportar-partidas.txt), dropped here for one game. The server maps its ten
// Riot IDs to the rosters and answers the game as it would be stored with
// the problems found; the admin reads the preview, then confirms. The
// file itself never leaves this step: nothing is stored until Confirm.

interface Props {
  seriesId: number
  number: number
  teams: Team[] // the series' two
  timeZone: string
  onSaved: (game: SeriesGame) => void
}

type Step =
  | { kind: 'idle' }
  | { kind: 'reading' }
  | { kind: 'preview'; file: unknown; name: string; answer: GameFileAnswer }
  | { kind: 'saving'; file: unknown; name: string; answer: GameFileAnswer }
  | { kind: 'failed'; code: ErrorCode | 'not_json' }

// The failures with their own words; any other reads as internal.
const FILE_ERRORS = ['not_json', 'invalid_game_file', 'game_file_mismatch', 'series_not_played', 'game_out_of_range', 'winner_mismatch', 'invalid_scoreboard'] as const
type FileError = (typeof FILE_ERRORS)[number]
const fileError = (code: ErrorCode | 'not_json'): FileError | 'internal' => (FILE_ERRORS.find((c) => c === code) ?? 'internal')

export function GameFile({ seriesId, number, teams, timeZone, onSaved }: Props) {
  const { t, i18n } = useTranslation('admin')
  const { t: tc } = useTranslation()
  const id = useId()
  const input = useRef<HTMLInputElement>(null)
  const [step, setStep] = useState<Step>({ kind: 'idle' })
  const [over, setOver] = useState(false)
  const [saved, setSaved] = useState<number | null>(null) // the game a file just stored
  const [standInsOk, setStandInsOk] = useState(false) // the admin confirmed the file's stand-ins (2026-12-13)
  const lng = i18n.language
  const team = (teamId: number) => teams.find((x) => x.id === teamId)

  async function read(file: File | undefined) {
    if (!file) return
    setSaved(null)
    setStep({ kind: 'reading' })
    let json: unknown
    try {
      json = JSON.parse(await file.text())
    } catch {
      setStep({ kind: 'failed', code: 'not_json' })
      return
    }
    try {
      const answer = await admin.gameFile(seriesId, number, json, true)
      setStandInsOk(false)
      setStep({ kind: 'preview', file: json, name: file.name, answer })
    } catch (err) {
      setStep({ kind: 'failed', code: codeOf(err) })
    }
  }

  async function confirm() {
    if (step.kind !== 'preview') return
    setStep({ ...step, kind: 'saving' })
    try {
      const answer = await admin.gameFile(seriesId, number, step.file, false, standIns.length > 0 && standInsOk)
      setStep({ kind: 'idle' })
      setSaved(number)
      onSaved(answer.game)
    } catch (err) {
      setStep({ kind: 'failed', code: codeOf(err) })
    }
  }

  const onDrop = (event: DragEvent) => {
    event.preventDefault()
    setOver(false)
    void read(event.dataTransfer.files[0])
  }
  const busy = step.kind === 'reading' || step.kind === 'saving'
  // Stand-ins wait for the admin's word; any other problem keeps the file out.
  const problems = step.kind === 'preview' || step.kind === 'saving' ? step.answer.problems : []
  const standIns = problems.filter((p) => p.code === 'stand_in')
  const blocking = problems.filter((p) => p.code !== 'stand_in')
  const duration = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`

  return (
    <div className="panel-form game-file" aria-labelledby={`${id}title`}>
      <span className="series-edit__label" id={`${id}title`}>
        {t('games.file.title')}
      </span>
      <p className="text-muted">{t('games.file.note')}</p>
      <label
        className="file-drop"
        data-over={over || undefined}
        data-busy={busy || undefined}
        onDragOver={(event) => {
          event.preventDefault()
          setOver(true)
        }}
        onDragLeave={() => setOver(false)}
        onDrop={onDrop}
      >
        <span className="file-drop__mark" aria-hidden="true">
          +
        </span>
        <span className="file-drop__text">{t(busy ? 'games.file.reading' : 'games.file.drop', { n: formatNumber(number, lng) })}</span>
        <span className="file-drop__hint">{t('games.file.dropHint')}</span>
        <input
          ref={input}
          className="sr-only"
          type="file"
          accept=".json,application/json"
          disabled={busy}
          aria-label={t('games.file.pick', { n: formatNumber(number, lng) })}
          onChange={(event) => {
            void read(event.target.files?.[0])
            event.target.value = ''
          }}
        />
      </label>
      {step.kind === 'failed' && (
        <p className="field__error" role="alert">
          {t(`games.file.error.${fileError(step.code)}`)}
        </p>
      )}
      {saved !== null && (
        <p className="panel-status" role="status">
          <Icon name="check" />
          {t('games.file.saved', { n: formatNumber(saved, lng) })}
        </p>
      )}
      {(step.kind === 'preview' || step.kind === 'saving') && (
        <div className="file-preview" role="group" aria-label={t('games.file.preview', { name: step.name })}>
          <p className="file-preview__meta">
            <span>{t('games.file.of', { name: step.name })}</span>
            {' · '}
            {t('games.blueSide')}: {team(step.answer.game.blueTeamId)?.name ?? '—'}
            {' · '}
            {t('games.winner')}: {team(step.answer.game.winnerTeamId)?.name ?? '—'}
            {' · '}
            {t('games.duration')}: {duration(step.answer.game.duration)}
            {' · '}
            {formatDateTime(step.answer.game.playedAt, lng, timeZone)}
          </p>
          {blocking.length > 0 && (
            <ul className="notice notice--warning file-preview__problems">
              {blocking.map((p, i) => (
                <li key={i}>{t(`games.file.problem.${p.code}`, { riotId: p.riotId })}</li>
              ))}
            </ul>
          )}
          {standIns.length > 0 && (
            <div className="notice file-preview__problems">
              <ul>
                {standIns.map((p, i) => (
                  <li key={i}>{t('games.file.problem.stand_in', { name: p.nickname, riotId: p.riotId, team: team(p.teamId ?? 0)?.name ?? '—' })}</li>
                ))}
              </ul>
              <label className="check">
                <input type="checkbox" checked={standInsOk} disabled={step.kind === 'saving'} onChange={(e) => setStandInsOk(e.target.checked)} />
                <span>{t('games.file.standInsOk', { count: standIns.length })}</span>
              </label>
            </div>
          )}
          <div className="table-scroll" role="region" aria-label={t('games.file.lines')} tabIndex={0}>
            <table className="table file-preview__table">
              <caption className="sr-only">{t('games.file.lines')}</caption>
              <thead>
                <tr>
                  <th scope="col">{t('games.player')}</th>
                  <th scope="col">{t('games.champion')}</th>
                  <th scope="col">{t('games.stat.kills')}</th>
                  <th scope="col">{t('games.stat.deaths')}</th>
                  <th scope="col">{t('games.stat.assists')}</th>
                  <th scope="col">{t('games.stat.cs')}</th>
                  <th scope="col">{t('games.stat.gold')}</th>
                  <th scope="col">{t('games.stat.damage')}</th>
                  <th scope="col">{t('games.stat.visionScore')}</th>
                </tr>
              </thead>
              <tbody>
                {step.answer.game.players.map((l) => {
                  const side = team(l.teamId)
                  return (
                    <tr key={l.playerId}>
                      <th scope="row">
                        <span className="file-preview__who">
                          {side && <TeamTag team={side} />}
                          {l.nickname}
                          {l.standIn && <span className="chip">{t('games.standIn')}</span>}
                          <span className="text-muted">{tc(`position.${l.position}`)}</span>
                        </span>
                      </th>
                      <td>{l.champion.name}</td>
                      <td>{l.kills}</td>
                      <td>{l.deaths}</td>
                      <td>{l.assists}</td>
                      <td>{formatNumber(l.cs, lng)}</td>
                      <td>{formatNumber(l.gold, lng)}</td>
                      <td>{formatNumber(l.damage, lng)}</td>
                      <td>{l.visionScore}</td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
          <div className="panel-actions">
            <button
              className="btn btn--primary btn--sm"
              type="button"
              disabled={step.kind === 'saving' || blocking.length > 0 || (standIns.length > 0 && !standInsOk)}
              aria-busy={step.kind === 'saving'}
              onClick={confirm}
            >
              {t('games.file.confirm', { n: formatNumber(number, lng) })}
            </button>
            <button className="btn btn--ghost btn--sm" type="button" disabled={step.kind === 'saving'} onClick={() => setStep({ kind: 'idle' })}>
              {t('games.file.discard')}
            </button>
          </div>
        </div>
      )}
    </div>
  )
}
