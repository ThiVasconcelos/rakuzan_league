import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Season, Series, Stage, Team } from '../api'
import { Fixture } from '../components/CalendarFixture'
import { DateTimePicker } from '../components/DateTimePicker'
import { Icon } from '../components/Icon'
import { SeriesStatusChip } from '../components/SeriesCard'
import { TeamTag } from '../components/TeamTag'
import { formatDateTime, formatNumber } from '../format'
import { isDoubleWalkover } from '../season'
import {
  admin,
  type Confirmation,
  type ConfirmKind,
  DOUBLE_WALKOVER,
  president,
  type ResultInput,
  type TournamentCode,
  type TournamentMode,
} from './api'
import { useAction } from './action'
import { GamesEditor } from './GamesEditor'
import { ActionStatus } from './Panel'
import { sameResult } from './model'
import { ScorePick } from './ScorePick'
import { TournamentCodes } from './TournamentCodes'

// The tournament codes as the admin panel loaded them: the mode and every
// code (the editor keeps its series'); absent until loaded, or for a president.
export interface TournamentState {
  mode: TournamentMode
  codes: TournamentCode[]
  reload: () => Promise<void>
}

interface Props {
  mode: 'admin' | 'president'
  season: Season
  stage: Stage
  series: Series
  teams: Map<number, Team>
  words: Confirmation[] // the presidents' words on this series
  myTeam?: number // the president's team
  initiallyOpen?: boolean
  tournament?: TournamentState
  onSaved: () => Promise<void> // reloads what the write changed
}

// A word's value in the series' terms.
const valueOf = (w: Confirmation): string | ResultInput | null =>
  w.kind === 'schedule' ? (w.scheduledAt ?? null) : { scoreA: w.scoreA ?? 0, scoreB: w.scoreB ?? 0 }

// Two instants as the API and the picker write them (with or without
// milliseconds) are the same time.
const sameInstant = (a: string | null | undefined, b: string | null | undefined) =>
  !!a && !!b && Date.parse(a) === Date.parse(b)

// The series' result as the editor writes it: a walkover names the team that
// did not show up, the one on zero.
function recorded(s: Series): ResultInput | null {
  if (s.scoreA === null || s.scoreB === null) return null
  if (isDoubleWalkover(s)) return DOUBLE_WALKOVER
  if (s.status === 'walkover' && s.teamA !== null && s.teamB !== null) return { forfeit: s.scoreA === 0 ? s.teamA : s.teamB }
  return { scoreA: s.scoreA, scoreB: s.scoreB }
}

// One series in a panel (design-manual → Panels, Series editor): the
// admin sets its time and result; a president confirms them for their team,
// official once both presidents confirmed the same.
export function SeriesEditor({ mode, season, stage, series, teams, words, myTeam, initiallyOpen, tournament, onSaved }: Props) {
  const { t, i18n } = useTranslation('admin')
  const id = useId()
  const lng = i18n.language
  const tz = season.timezone
  const teamA = series.teamA === null ? undefined : teams.get(series.teamA)
  const teamB = series.teamB === null ? undefined : teams.get(series.teamB)
  const mine = (kind: ConfirmKind) => words.find((w) => w.kind === kind && w.teamId === myTeam)
  const myTime = mine('schedule')?.scheduledAt ?? null
  const myWord = mine('result')
  const myResult = myWord ? (valueOf(myWord) as ResultInput) : null
  const decided = recorded(series)
  const closed = mode === 'president' && decided !== null // a correction is the admin's

  const [open, setOpen] = useState(initiallyOpen ?? false)
  const [time, setTime] = useState<string | null>(() => myTime ?? series.scheduledAt)
  const [result, setResult] = useState<ResultInput | null>(() => myResult ?? decided)
  const [timeAction, runTime] = useAction()
  const [resultAction, runResult] = useAction()

  const when = (iso: string) => formatDateTime(iso, lng, tz)
  const score = (r: ResultInput) =>
    'forfeit' in r
      ? t('score.noShow', { team: teams.get(r.forfeit)?.tag ?? '' })
      : 'doubleWalkover' in r
        ? t('score.bothNoShow')
        : `${formatNumber(r.scoreA, lng)}–${formatNumber(r.scoreB, lng)}`

  // A president's confirmation answers whether it made the value official.
  const confirmed = ({ official }: { official: boolean }) => t(official ? 'series.official' : 'series.waitingOther')

  async function saveTime(at: string | null) {
    const ok =
      mode === 'admin'
        ? await runTime('time', () => admin.schedule(series.id, at), t(at ? 'series.timeSaved' : 'series.timeCleared'))
        : at !== null && (await runTime('time', () => president.schedule(series.id, at), confirmed))
    if (ok) await onSaved()
  }

  async function saveResult(r: ResultInput) {
    const ok =
      mode === 'admin'
        ? await runResult('result', () => admin.result(series.id, r), t('series.resultSaved'))
        : !('forfeit' in r) && (await runResult('result', () => president.result(series.id, r.scoreA, r.scoreB), confirmed))
    if (ok) await onSaved()
  }

  async function clearResult() {
    if (await runResult('clear', () => admin.clearResult(series.id), t('series.resultCleared'))) {
      setResult(null)
      await onSaved()
    }
  }

  // The presidents' words of one kind: each side's, "waiting" for a missing
  // one, a warning when they differ. The admin can take a word as the draft;
  // a president can confirm the other side's at once.
  function wordsOf(kind: ConfirmKind) {
    if (!teamA || !teamB) return null
    const byTeam = (team: Team) => words.find((w) => w.kind === kind && w.teamId === team.id)
    const [a, b] = [byTeam(teamA), byTeam(teamB)]
    if (mode === 'admin' && !a && !b) return null
    const differ =
      a && b && (kind === 'schedule' ? !sameInstant(a.scheduledAt, b.scheduledAt) : !sameResult(valueOf(a) as ResultInput, valueOf(b) as ResultInput))
    const shown = (w: Confirmation) => (kind === 'schedule' ? when(w.scheduledAt ?? '') : score(valueOf(w) as ResultInput))
    return (
      <ul className="series-edit__words" aria-label={t(`words.${kind}`)}>
        {[teamA, teamB].map((team) => {
          const word = byTeam(team)
          const theirs = mode === 'president' && team.id !== myTeam && word && !closed
          const agreesWithMine = theirs && mine(kind) && !differ
          return (
            <li key={team.id} className="series-edit__word">
              <TeamTag team={team} />
              {word ? t('words.said', { team: team.name, value: shown(word) }) : t('words.waiting', { team: team.name })}
              {mode === 'admin' && word && (
                <button
                  className="btn btn--ghost btn--sm"
                  type="button"
                  onClick={() => (kind === 'schedule' ? setTime(word.scheduledAt ?? null) : setResult(valueOf(word) as ResultInput))}
                >
                  {t('words.use')}
                </button>
              )}
              {theirs && !agreesWithMine && (
                <button
                  className="btn btn--primary btn--sm"
                  type="button"
                  aria-busy={(kind === 'schedule' ? timeAction : resultAction).busy !== null}
                  onClick={() => {
                    if (kind === 'schedule') {
                      setTime(word.scheduledAt ?? null)
                      void saveTime(word.scheduledAt ?? null)
                    } else {
                      setResult(valueOf(word) as ResultInput)
                      void saveResult(valueOf(word) as ResultInput)
                    }
                  }}
                >
                  {t('words.confirmSame')}
                </button>
              )}
            </li>
          )
        })}
        {differ && (
          <li className="series-edit__word series-edit__word--warning">
            <Icon name="alert" />
            {t('words.differ')}
          </li>
        )}
      </ul>
    )
  }

  // The presidents' words in a chip on the head, so a closed card still says
  // what waits: a dispute, the president's turn, or the other side's.
  function wordsChip() {
    if (!teamA || !teamB || words.length === 0 || closed) return null
    const kinds: ConfirmKind[] = ['schedule', 'result']
    const sides = kinds.map((kind) => ({
      a: words.find((w) => w.kind === kind && w.teamId === teamA.id),
      b: words.find((w) => w.kind === kind && w.teamId === teamB.id),
    }))
    const other = myTeam === teamA.id ? teamB : teamA
    let chip: { variant: string; icon: 'alert' | 'hourglass'; text: string }
    if (sides.some(({ a, b }) => a && b)) chip = { variant: 'chip--warning', icon: 'alert', text: t('words.chip.differ') }
    else if (mode === 'admin') chip = { variant: '', icon: 'hourglass', text: t('words.chip.waiting') }
    else if (words.some((w) => w.teamId !== myTeam))
      chip = { variant: 'chip--accent', icon: 'hourglass', text: t('words.chip.yourTurn', { team: other.tag }) }
    else chip = { variant: '', icon: 'hourglass', text: t('words.chip.waitingFor', { team: other.tag }) }
    return (
      <span className={`chip ${chip.variant}`}>
        <Icon name={chip.icon} />
        {chip.text}
      </span>
    )
  }

  const body = (
    <div className="series-edit__body" id={`${id}body`}>
      <div className="series-edit__part">
        {wordsOf('schedule')}
        {closed ? (
          <p className="text-muted">{series.scheduledAt ? t('series.playedAt', { when: when(series.scheduledAt) }) : t('series.noTime')}</p>
        ) : (
          <>
            <DateTimePicker
              label={t('series.time')}
              value={time}
              onChange={setTime}
              timeZone={tz}
              min={stage.startsOn}
              max={stage.weekendEnds}
            />
            <div className="panel-actions">
              <button
                className="btn btn--primary btn--sm"
                type="button"
                disabled={
                  !time ||
                  sameInstant(time, mode === 'admin' ? series.scheduledAt : myTime) ||
                  timeAction.busy !== null
                }
                aria-busy={timeAction.busy === 'time'}
                onClick={() => saveTime(time)}
              >
                {t(mode === 'admin' ? 'series.saveTime' : 'series.confirmTime')}
              </button>
              {mode === 'admin' && series.scheduledAt && (
                <button
                  className="btn btn--ghost btn--sm"
                  type="button"
                  disabled={timeAction.busy !== null}
                  onClick={() => {
                    setTime(null)
                    void saveTime(null)
                  }}
                >
                  {t('series.clearTime')}
                </button>
              )}
              <ActionStatus action={timeAction} />
            </div>
          </>
        )}
      </div>
      <div className="series-edit__part">
        {wordsOf('result')}
        {!teamA || !teamB ? (
          <p className="text-muted">{t('series.sidesUndecided')}</p>
        ) : closed && decided ? (
          <p className="text-muted">{t('series.recorded', { score: score(decided) })}</p>
        ) : (
          <>
            <ScorePick
              label={t('series.result')}
              bestOf={stage.bestOf}
              teamA={teamA}
              teamB={teamB}
              value={result}
              onChange={setResult}
              walkover={mode === 'admin'}
            />
            <div className="panel-actions">
              <button
                className="btn btn--primary btn--sm"
                type="button"
                disabled={
                  !result ||
                  sameResult(result, mode === 'admin' ? decided : myResult) ||
                  resultAction.busy !== null
                }
                aria-busy={resultAction.busy === 'result'}
                onClick={() => result && saveResult(result)}
              >
                {t(mode === 'admin' ? 'series.saveResult' : 'series.confirmResult')}
              </button>
              {mode === 'admin' && decided && (
                <button
                  className="btn btn--danger btn--sm"
                  type="button"
                  disabled={resultAction.busy !== null}
                  aria-busy={resultAction.busy === 'clear'}
                  onClick={clearResult}
                >
                  {t('series.clearResult')}
                </button>
              )}
              <ActionStatus action={resultAction} />
            </div>
          </>
        )}
      </div>
      {mode === 'admin' && teamA && teamB && tournament && tournament.mode !== 'off' && (
        <TournamentCodes
          seriesId={series.id}
          bestOf={stage.bestOf}
          teamA={teamA}
          teamB={teamB}
          teams={teams}
          timeZone={tz}
          mode={tournament.mode}
          codes={tournament.codes.filter((c) => c.seriesId === series.id)}
          reload={tournament.reload}
          recorded={decided}
          draft={result}
          onUseScore={setResult}
        />
      )}
      {mode === 'admin' && teamA && teamB && series.status === 'finished' && (
        <GamesEditor series={series} teamA={teamA} teamB={teamB} timeZone={tz} />
      )}
    </div>
  )

  return (
    <article className="series-edit">
      <div className="series-edit__head">
        <Fixture series={series} teams={teams} timeZone={tz} linked />
        {/* A scheduled series' time is already in the fixture. */}
        {series.status !== 'scheduled' && <SeriesStatusChip series={series} timeZone={tz} />}
        {wordsChip()}
        <button
          className="btn btn--ghost btn--sm series-edit__toggle"
          type="button"
          aria-expanded={open}
          aria-controls={`${id}body`}
          onClick={() => setOpen(!open)}
        >
          {t(open ? 'series.close' : mode === 'admin' ? 'series.edit' : 'series.open')}
        </button>
      </div>
      {open && body}
    </article>
  )
}
