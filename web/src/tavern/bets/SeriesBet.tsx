import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Icon } from '../../components/Icon'
import { TeamTag } from '../../components/TeamTag'
import { formatDateTime, formatNumber } from '../../format'
import { stageTitle } from '../../season'
import { type OpenSeries, placeBet, type Table } from './api'
import { type Fixtures, useFixtureName } from './fixtures'
import { type Write, WriteStatus } from './WriteStatus'
import { formatOdds, payout } from './payout'

interface Props {
  series: OpenSeries
  table: Table
  fixtures: Fixtures
  write: Write
}

// One series taking bets: pick a side, set the stake between the minimum
// and the balance, see what it would pay back, place or change the bet.
export function SeriesBet({ series, table, fixtures, write }: Props) {
  const { t, i18n } = useTranslation('tavern')
  const { t: tl } = useTranslation()
  const name = useFixtureName(fixtures)
  const titleId = useId()
  const stakeId = useId()
  const hintId = useId()
  const n = (value: number) => formatNumber(value, i18n.language)

  const { myBet, minStake: min, maxStake: max } = series
  const sides = series.sides.map((side) => ({ ...side, team: fixtures.teams.get(side.teamId) }))
  const [team, setTeam] = useState<number | null>(
    sides.find((side) => side.teamId === myBet?.teamId)?.teamId ?? series.ownTeam ?? null,
  )
  const [text, setText] = useState(String(myBet?.stake ?? min))
  const stake = Number(text)

  const fixture = fixtures.series.get(series.seriesId)
  const picked = sides.find((side) => side.teamId === team)
  const canBet = min > 0 && min <= max
  const inRange = Number.isInteger(stake) && stake >= min && stake <= max
  const unchanged = myBet !== null && myBet.teamId === team && myBet.stake === stake
  const back = picked && inRange ? payout(series, picked.teamId, stake, fixture?.stage.kind === 'final' ? table.pot : 0) : 0
  const key = `bet-${series.seriesId}`
  const myTeam = myBet ? fixtures.teams.get(myBet.teamId) : undefined

  return (
    <form
      className="bet-series"
      aria-labelledby={titleId}
      onSubmit={(event) => {
        event.preventDefault()
        if (!picked || !inRange || unchanged) return
        write.run(
          key,
          () => placeBet(series.seriesId, picked.teamId, stake),
          () => t('open.placed', { n: n(stake), team: picked.team?.tag ?? '' }),
        )
      }}
    >
      <header className="bet-series__head">
        {fixture && <p className="bet-series__stage">{stageTitle(tl, fixture.stage)}</p>}
        <h4 id={titleId} className="bet-series__title">
          {name(series.seriesId)}
        </h4>
        <p className="bet-series__meta">
          <Icon name="clock" />
          {t('open.closes', { when: formatDateTime(series.closesAt, i18n.language, fixtures.timezone) })}
        </p>
        {myBet && (
          <span className="chip chip--accent bet-series__mine">
            <Icon name="check" />
            {t('open.current', { n: n(myBet.stake), team: myTeam?.tag ?? '', odds: formatOdds(myBet.odds, i18n.language) })}
          </span>
        )}
      </header>

      <fieldset className="bet-sides" disabled={!canBet}>
        <legend className="field__label">{t('open.side')}</legend>
        {sides.map((side) => (
          <label key={side.teamId} className="bet-side">
            <input
              className="bet-side__input"
              type="radio"
              name={key}
              value={side.teamId}
              checked={team === side.teamId}
              disabled={series.ownTeam !== undefined && series.ownTeam !== side.teamId}
              onChange={() => setTeam(side.teamId)}
            />
            {side.team && <TeamTag team={side.team} />}
            <span className="bet-side__name">{side.team?.name}</span>
            <span className="bet-side__odds">{formatOdds(side.odds, i18n.language)}</span>
            <span className="bet-side__pool">{t('open.bettors', { count: side.bettors, n: n(side.bettors) })}</span>
            <span className="bet-side__mark" aria-hidden="true">
              <Icon name="check" />
            </span>
          </label>
        ))}
        {series.ownTeam !== undefined && <p className="field__hint bet-sides__hint">{t('open.ownTeam')}</p>}
      </fieldset>

      {canBet ? (
        <div className="field bet-stake">
          <label className="field__label" htmlFor={stakeId}>
            {t('open.stake')}
          </label>
          <div className="bet-stake__row">
            <input
              id={stakeId}
              className="input bet-stake__input"
              type="number"
              inputMode="numeric"
              min={min}
              max={max}
              step={1}
              value={text}
              aria-describedby={hintId}
              aria-invalid={!inRange || undefined}
              onChange={(event) => setText(event.target.value)}
            />
            {/* The number field is the control; the slider is a pointer shortcut. */}
            {min < max && (
              <input
                className="bet-stake__range"
                type="range"
                min={min}
                max={max}
                step={1}
                value={inRange ? stake : min}
                tabIndex={-1}
                aria-hidden="true"
                onChange={(event) => setText(event.target.value)}
              />
            )}
          </div>
          {min < max && (
            <div className="bet-stake__quick" role="group" aria-label={t('open.quick.label')}>
              {(
                [
                  ['min', min],
                  ['half', Math.min(max, Math.max(min, Math.ceil(max / 2)))],
                  ['all', max],
                ] as const
              ).map(([id, value]) => (
                <button
                  key={id}
                  className="btn btn--ghost btn--sm"
                  type="button"
                  aria-pressed={stake === value}
                  onClick={() => setText(String(value))}
                >
                  {t(`open.quick.${id}`)}
                </button>
              ))}
            </div>
          )}
          <p id={hintId} className={inRange ? 'field__hint' : 'field__error'}>
            {t(myBet ? 'open.raiseHint' : 'open.stakeHint', { min: n(min), max: n(max) })}
          </p>
        </div>
      ) : (
        <p className="bet-screen__aside">{t('open.brokeHint')}</p>
      )}

      {canBet &&
        (picked ? (
          back > 0 && (
            <p className="bet-series__payout">
              {t('open.payout', { team: picked.team?.tag ?? '', n: n(back), stake: n(stake), odds: formatOdds(picked.odds, i18n.language) })}
              <span className="bet-screen__aside">{t('open.payoutHint')}</span>
            </p>
          )
        ) : (
          <p className="bet-screen__aside">{t('open.pick')}</p>
        ))}

      {canBet && (
        <div className="bet-series__actions">
          <button
            className="btn btn--primary btn--sm"
            type="submit"
            disabled={!picked || !inRange || unchanged || write.busy !== null}
            aria-busy={write.busy === key || undefined}
          >
            {t(myBet ? 'open.change' : 'open.place')}
          </button>
          <WriteStatus write={write} name={key} />
        </div>
      )}
    </form>
  )
}
