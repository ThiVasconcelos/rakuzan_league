import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Team } from '../api'
import { Icon, type IconName } from '../components/Icon'
import { TeamTag } from '../components/TeamTag'
import { formatDateTime, formatNumber } from '../format'
import {
  admin,
  type CodeGame,
  type Loadable,
  type Missing,
  type ResultInput,
  type Tournament,
  type TournamentCode,
  type TournamentMode,
} from './api'
import { useAction } from './action'
import { codesScore, sameResult } from './model'
import { ActionStatus } from './Panel'

// Tournament codes (design-manual → Panels, Mode banner, Tournament codes,
// Code value; docs/riot_data.md, Tournament codes): what codes do on this
// server, a series' code per game, the games the codes played and the
// score their winners suggest.

// The banner atop the Series and Test game tabs: the mode in a notice, a
// failed load as a warning with Retry (the series stay editable).
export function ModeBanner({ tournament, retry }: { tournament: Loadable<Tournament>; retry: () => void }) {
  const { t } = useTranslation('admin')
  if (tournament.status === 'loading') return null
  if (tournament.status === 'error')
    return (
      <div className="notice notice--warning" role="group" aria-label={t('tournament.title')}>
        <strong className="notice__title">{t('tournament.failed')}</strong>
        <p>{t(`errors.${tournament.code}`)}</p>
        <div className="panel-actions">
          <button className="btn btn--ghost btn--sm" type="button" onClick={retry}>
            {t('tournament.retry')}
          </button>
        </div>
      </div>
    )
  const mode = tournament.value.mode
  return (
    <div className={mode === 'stub' ? 'notice notice--warning' : 'notice'} role="group" aria-label={t('tournament.title')}>
      <strong className="notice__title">{t(`tournament.${mode}.title`)}</strong>
      <p>{t(`tournament.${mode}.body`)}</p>
    </div>
  )
}

// A code to copy: the value, Copy (named after what it copies) and a polite
// status — "Copied", or the code selected when the browser refuses the
// clipboard.
export function CodeValue({ code, what }: { code: string; what: string }) {
  const { t } = useTranslation('admin')
  const ref = useRef<HTMLElement>(null)
  const [status, setStatus] = useState<'copied' | 'selected' | null>(null)

  function select() {
    const node = ref.current
    const selection = window.getSelection()
    if (!node || !selection) return
    const range = document.createRange()
    range.selectNodeContents(node)
    selection.removeAllRanges()
    selection.addRange(range)
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(code)
      setStatus('copied')
    } catch {
      select()
      setStatus('selected')
    }
  }

  return (
    <span className="code-value">
      <code ref={ref}>{code}</code>
      <button className="btn btn--ghost btn--sm" type="button" aria-label={t('codes.copyOf', { what })} onClick={copy}>
        {t('codes.copy')}
      </button>
      <span className="panel-status" role="status">
        {status && (
          <>
            <Icon name="check" />
            {t(`codes.${status}`)}
          </>
        )}
      </span>
    </span>
  )
}

// The players a new code cannot let in, as a warning notice.
export function MissingNotice({ missing }: { missing: Missing[] }) {
  const { t } = useTranslation('admin')
  if (missing.length === 0) return null
  const names = missing.map((m) => m.nickname ?? m.riotId ?? '?')
  return (
    <div className="notice notice--warning" role="group" aria-label={t('codes.missingTitle')}>
      <strong className="notice__title">{t('codes.missingTitle')}</strong>
      <p>{t('codes.missing', { names: names.join(', '), count: names.length })}</p>
    </div>
  )
}

// The state chip of a game a code played (design-manual → Chip).
export function CodeGameChip({ game }: { game: CodeGame }) {
  const { t, i18n } = useTranslation('admin')
  let chip: string
  let icon: IconName
  let text: string
  if (!game.complete) [chip, icon, text] = ['chip', 'cross', t('codes.played.incomplete')]
  else if (game.game !== null) [chip, icon, text] = ['chip chip--success', 'check', t('codes.played.inGame', { n: formatNumber(game.game, i18n.language) })]
  else if (game.attachedAt) [chip, icon, text] = ['chip', 'cross', t('codes.played.moved')]
  else [chip, icon, text] = ['chip chip--warning', 'alert', t('codes.played.unattached')]
  return (
    <span className={chip}>
      <Icon name={icon} />
      {text}
    </span>
  )
}

interface Props {
  seriesId: number
  bestOf: number
  teamA: Team
  teamB: Team
  teams: Map<number, Team>
  timeZone: string
  mode: TournamentMode // on: stub or real
  codes: TournamentCode[] // this series', newest first
  reload: () => Promise<void>
  recorded: ResultInput | null // the series' result on file
  draft: ResultInput | null // the Result part's draft
  onUseScore: (score: ResultInput) => void // puts the codes' score in the draft
}

export function TournamentCodes({ seriesId, bestOf, teamA, teamB, teams, timeZone, mode, codes, reload, recorded, draft, onUseScore }: Props) {
  const { t, i18n } = useTranslation('admin')
  const lng = i18n.language
  const n = (x: number) => formatNumber(x, lng)
  const [action, run] = useAction()
  const [last, setLast] = useState<{ game: number; missing: Missing[] } | null>(null) // the last code made here
  const numbers = Array.from({ length: bestOf }, (_, i) => i + 1)

  async function generate(game: number) {
    let missing: Missing[] = []
    const ok = await run(
      `code-${game}`,
      async () => (missing = (await admin.seriesCode(seriesId, game)).missing),
      t('codes.made', { n: n(game) }),
    )
    setLast({ game, missing: ok ? missing : [] })
    if (ok) await reload()
  }

  // The lobby's state in icon and words: the current code's.
  function state(code: TournamentCode | undefined) {
    if (!code) return <span className="codes__state">{t('codes.state.none')}</span>
    let icon: IconName
    let text: string
    if (code.games.length > 0) [icon, text] = ['check', t('codes.state.played', { count: code.games.length })]
    else if (code.callbackAt) [icon, text] = ['clock', t('codes.state.reported', { when: formatDateTime(code.callbackAt, lng, timeZone) })]
    else [icon, text] = ['hourglass', t('codes.state.waiting')]
    return (
      <span className="codes__state">
        <Icon name={icon} />
        {text}
      </span>
    )
  }

  const played = codes
    .flatMap((c) => c.games)
    .toSorted((a, b) => a.playedAt.localeCompare(b.playedAt))
  const refused = played.some((g) => g.complete && g.game === null && g.attachedAt === null)
  const score = codesScore(codes, teamA.id, teamB.id, bestOf)
  const suggestion: ResultInput = { scoreA: score.scoreA, scoreB: score.scoreB }
  const winnerOf = (g: CodeGame) => (g.winnerTeamId === null ? undefined : teams.get(g.winnerTeamId))

  return (
    <div className="series-edit__part codes" role="group" aria-label={t('codes.title')}>
      <span className="series-edit__label">{t('codes.title')}</span>
      <p className="text-muted">{t(mode === 'stub' ? 'codes.note.stub' : 'codes.note.real')}</p>
      <ol className="codes__games">
        {numbers.map((game) => {
          const mine = codes.filter((c) => c.game === game)
          const current = mine.find((c) => !c.superseded && c.mode === mode)
          const earlier = mine.length - (current ? 1 : 0)
          const name = t('codes.game', { n: n(game) })
          return (
            <li key={game} className="codes__game" role="group" aria-label={name}>
              <div className="codes__row">
                <span className="codes__name">{name}</span>
                {current && <CodeValue code={current.code} what={name} />}
                <button
                  className="btn btn--ghost btn--sm"
                  type="button"
                  disabled={action.busy !== null}
                  aria-busy={action.busy === `code-${game}`}
                  aria-label={t(current ? 'codes.anotherFor' : 'codes.generateFor', { game: name })}
                  onClick={() => generate(game)}
                >
                  {t(current ? 'codes.another' : 'codes.generate')}
                </button>
              </div>
              {state(current)}
              {earlier > 0 && <span className="codes__state">{t('codes.earlier', { count: earlier })}</span>}
              {last?.game === game && (
                <>
                  <MissingNotice missing={last.missing} />
                  <ActionStatus action={action} />
                </>
              )}
            </li>
          )
        })}
      </ol>
      {played.length > 0 && (
        <>
          <span className="series-edit__label">{t('codes.playedTitle')}</span>
          <ol className="codes__played">
            {played.map((g) => {
              const winner = winnerOf(g)
              return (
                <li key={g.matchId}>
                  <time dateTime={g.playedAt}>{formatDateTime(g.playedAt, lng, timeZone)}</time>
                  <span className="codes__match">{g.matchId}</span>
                  {g.complete &&
                    (winner ? (
                      <>
                        <TeamTag team={winner} />
                        {t('codes.won', { team: winner.name })}
                      </>
                    ) : (
                      t('codes.noWinner')
                    ))}
                  <CodeGameChip game={g} />
                </li>
              )
            })}
          </ol>
          {refused && <p className="text-muted">{t(recorded === null ? 'codes.refusedPending' : 'codes.refused')}</p>}
          {(score.scoreA > 0 || score.scoreB > 0) && (
            <div className="codes__score">
              <span>{t('codes.score', { a: teamA.tag, scoreA: n(score.scoreA), b: teamB.tag, scoreB: n(score.scoreB) })}</span>
              {score.full &&
                (sameResult(recorded, suggestion) ? (
                  <span className="panel-status">
                    <Icon name="check" />
                    {t('codes.matches')}
                  </span>
                ) : sameResult(draft, suggestion) ? (
                  <span className="text-muted">{t('codes.inDraft')}</span>
                ) : (
                  <button className="btn btn--ghost btn--sm" type="button" onClick={() => onUseScore(suggestion)}>
                    {t('codes.use')}
                  </button>
                ))}
            </div>
          )}
        </>
      )}
    </div>
  )
}
