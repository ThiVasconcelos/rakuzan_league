import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMe } from '../auth/useMe'
import { formatNumber } from '../format'
import { useAction } from './action'
import { admin, type RosterPlayer } from './api'
import { ActionStatus } from './Panel'

// Admin hands on a player (docs/league_rules.md, Card images and grades):
// the provisional Nota Rakuzan, and Krakens given or taken with a reason.

const GRADE_MIN = 0 // league.GradeMin (0–99 since 2026-12-07)
const GRADE_MAX = 99

export function PlayerAdminTools({ player, onSaved }: { player: RosterPlayer; onSaved: () => Promise<void> }) {
  const { t, i18n } = useTranslation('admin')
  const n = (value: number) => formatNumber(value, i18n.language)
  const id = useId()
  const [action, run] = useAction()
  const [me] = useMe()
  // Krakens by hand are the root admins' alone (docs/league_rules.md).
  const root = me.status === 'signedIn' && me.me.roles.includes('root')
  const [grade, setGrade] = useState(player.grade === null ? '' : String(player.grade))
  const [amount, setAmount] = useState('')
  const [reason, setReason] = useState('')
  const names = { nickname: player.nickname }
  const gradeValue = Number(grade)
  const gradeOk = grade !== '' && Number.isInteger(gradeValue) && gradeValue >= GRADE_MIN && gradeValue <= GRADE_MAX
  const amountValue = Number(amount)
  const amountOk = amount !== '' && Number.isInteger(amountValue) && amountValue !== 0
  const busy = action.busy !== null

  return (
    <div className="player-tools">
      <form
        className="player-tools__block"
        aria-label={t('tools.gradeOf', names)}
        onSubmit={(event) => {
          event.preventDefault()
          if (!gradeOk) return
          void run(
            'grade',
            async () => {
              await admin.setPlayerGrade(player.id, gradeValue)
              await onSaved()
            },
            t('tools.gradeSaved', { ...names, grade: n(gradeValue) }),
          )
        }}
      >
        <div className="field">
          <label className="field__label" htmlFor={`${id}grade`}>
            {t('tools.grade')}
          </label>
          <input
            id={`${id}grade`}
            className="input"
            type="number"
            inputMode="numeric"
            min={GRADE_MIN}
            max={GRADE_MAX}
            value={grade}
            onChange={(event) => setGrade(event.target.value)}
            aria-describedby={`${id}gradeHint`}
          />
          <span id={`${id}gradeHint`} className="field__hint">
            {t('tools.gradeHint', names)}
          </span>
        </div>
        <div className="panel-actions">
          <button className="btn btn--ghost btn--sm" type="submit" disabled={!gradeOk || busy} aria-busy={action.busy === 'grade' || undefined}>
            {t('tools.gradeSave')}
          </button>
          {player.grade !== null && (
            <button
              className="btn btn--ghost btn--sm"
              type="button"
              disabled={busy}
              onClick={() => {
                setGrade('')
                void run(
                  'grade',
                  async () => {
                    await admin.removePlayerGrade(player.id)
                    await onSaved()
                  },
                  t('tools.gradeRemoved', names),
                )
              }}
            >
              {t('tools.gradeRemove')}
            </button>
          )}
        </div>
      </form>

      {root && (
      <form
        className="player-tools__block"
        aria-label={t('tools.krakens')}
        onSubmit={(event) => {
          event.preventDefault()
          if (!amountOk) return
          void run(
            'krakens',
            async () => {
              const result = await admin.adjustKrakens(player.id, amountValue, reason.trim())
              setAmount('')
              setReason('')
              await onSaved()
              return result
            },
            (result) => t('tools.applied', { ...names, amount: (amountValue > 0 ? '+' : '') + n(amountValue), balance: n(result.balance) }),
          )
        }}
      >
        <p className="text-muted">{player.balance === null ? t('tools.noBalance') : t('tools.balance', { n: n(player.balance) })}</p>
        <div className="field">
          <label className="field__label" htmlFor={`${id}amount`}>
            {t('tools.amount')}
          </label>
          <input id={`${id}amount`} className="input" type="number" inputMode="numeric" step={1} value={amount} onChange={(event) => setAmount(event.target.value)} />
        </div>
        <div className="field">
          <label className="field__label" htmlFor={`${id}reason`}>
            {t('tools.reason')}
          </label>
          <input id={`${id}reason`} className="input" type="text" maxLength={200} value={reason} onChange={(event) => setReason(event.target.value)} aria-describedby={`${id}reasonHint`} />
          <span id={`${id}reasonHint`} className="field__hint">
            {t('tools.reasonHint')}
          </span>
        </div>
        <div className="panel-actions">
          <button className="btn btn--primary btn--sm" type="submit" disabled={!amountOk || player.balance === null || busy} aria-busy={action.busy === 'krakens' || undefined}>
            {t('tools.apply')}
          </button>
        </div>
      </form>
      )}
      <ActionStatus action={action} />
    </div>
  )
}
