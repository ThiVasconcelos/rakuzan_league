import { useId } from 'react'
import { useTranslation } from 'react-i18next'
import type { Team } from '../api'
import { TeamTag } from '../components/TeamTag'
import { formatNumber } from '../format'
import { DOUBLE_WALKOVER, type ResultInput } from './api'
import { sameResult, scoresOf } from './model'

interface Props {
  label: string
  bestOf: number
  teamA: Team
  teamB: Team
  value: ResultInput | null
  onChange: (value: ResultInput) => void
  walkover?: boolean // offer a walkover per team, and a double one (the admin's)
}

// The result of a series as a choice among its valid scores, between the
// two tags (design-manual → Panels, Score pick); no invalid score can be
// entered.
export function ScorePick({ label, bestOf, teamA, teamB, value, onChange, walkover }: Props) {
  const { t, i18n } = useTranslation('admin')
  const id = useId()
  const n = (x: number) => formatNumber(x, i18n.language)
  return (
    <>
      <span className="series-edit__label" id={`${id}score`}>
        {label}
      </span>
      <div className="score-pick">
        <TeamTag team={teamA} />
        <div className="segmented" role="group" aria-labelledby={`${id}score`}>
          {scoresOf(bestOf).map((score) => (
            <button
              key={`${score.scoreA}-${score.scoreB}`}
              type="button"
              className="segmented__option"
              aria-pressed={sameResult(value, score)}
              aria-label={t('score.option', { a: teamA.tag, scoreA: n(score.scoreA), b: teamB.tag, scoreB: n(score.scoreB) })}
              onClick={() => onChange(score)}
            >
              {n(score.scoreA)}–{n(score.scoreB)}
            </button>
          ))}
        </div>
        <TeamTag team={teamB} />
      </div>
      {walkover && (
        <>
          <span className="series-edit__label" id={`${id}walkover`}>
            {t('score.walkover')}
          </span>
          <div className="segmented segmented--fill" role="group" aria-labelledby={`${id}walkover`}>
            {[teamA, teamB].map((team) => (
              <button
                key={team.id}
                type="button"
                className="segmented__option"
                aria-pressed={sameResult(value, { forfeit: team.id })}
                onClick={() => onChange({ forfeit: team.id })}
              >
                {t('score.noShow', { team: team.tag })}
              </button>
            ))}
            <button
              type="button"
              className="segmented__option"
              aria-pressed={sameResult(value, DOUBLE_WALKOVER)}
              onClick={() => onChange(DOUBLE_WALKOVER)}
            >
              {t('score.bothNoShow')}
            </button>
          </div>
        </>
      )}
    </>
  )
}
