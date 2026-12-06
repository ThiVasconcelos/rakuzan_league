import { type CSSProperties } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import type { Team } from '../api'
import { TeamTag } from '../components/TeamTag'
import { formatNumber } from '../format'
import { LANES, type Lane, type PlayerSummary, usePlayers } from '../players/api'
import { playerPath, rankLabel } from '../players/card'
import { teamStyle } from '../season'

// The series preview, lane by lane (docs/players.md, Stats views — item
// 9; design-manual → Game page): the two rosters side by side at each
// position with championship data only — the Nota Rakuzan, the
// championship games and wins at the role, the main champion there — and
// the official rank as text. Never ranked numbers, never on or linked
// from the tavern's bet screen.
export function SeriesPreview({ teamA, teamB }: { teamA?: Team; teamB?: Team }) {
  const { t } = useTranslation(['games', 'players', 'translation'])
  const [state] = usePlayers()
  if (!teamA || !teamB) return null
  if (state.status !== 'ready') return null
  const starters = (team: Team, lane: Lane) =>
    state.value.players.find((p) => p.team?.id === team.id && !p.substitute && (p.role.source === 'league' ? p.role.position : p.position ?? p.role.position) === lane) ??
    state.value.players.find((p) => p.team?.id === team.id && !p.substitute && p.position === lane)
  return (
    <section className="game-page__game" aria-labelledby="series-preview">
      <h2 className="t-title" id="series-preview">
        {t('preview.title')}
      </h2>
      <p className="game-page__note">{t('preview.note')}</p>
      <div className="lanes">
        {LANES.map((lane) => (
          <div key={lane} className="lane">
            <span className="lane__name">{t(`position.${lane}`, { ns: 'translation' })}</span>
            <PreviewCell side="blue" team={teamA} player={starters(teamA, lane)} lane={lane} />
            <PreviewCell side="red" team={teamB} player={starters(teamB, lane)} lane={lane} />
          </div>
        ))}
      </div>
    </section>
  )
}

function PreviewCell({ side, team, player, lane }: { side: 'blue' | 'red'; team: Team; player?: PlayerSummary; lane: Lane }) {
  const { t, i18n } = useTranslation(['games', 'players'])
  const { t: tp } = useTranslation('players')
  const lng = i18n.language
  if (!player) return <p className={`lane__side lane__side--${side} lane__side--missing`}>{t('preview.nobody')}</p>
  const nota = player.overall.value === null ? t('overall.none', { ns: 'players' }) : formatNumber(player.overall.value, lng)
  const atRole = player.role.source === 'league' && player.role.position === lane
  return (
    <div className={`lane__side lane__side--${side}`} style={teamStyle(team) as CSSProperties}>
      <span className="lane__who">
        <TeamTag team={team} />
        <span className="lane__names">
          <Link className="text-link lane__champion" to={playerPath(player, team.tag.toLowerCase())}>
            {player.nickname}
          </Link>
          <span className="lane__player">{player.rank ? rankLabel(tp, player.rank) : tp('rank.unranked')}</span>
        </span>
      </span>
      <span className="lane__stats">
        <span className="lane__stat">
          <abbr className="lane__label" title={t('overall.label', { ns: 'players' })}>
            {t('preview.nota')}
          </abbr>
          <span>{nota}</span>
        </span>
        {atRole ? (
          <>
            <span className="lane__stat">
              <abbr className="lane__label" title={t('preview.championshipLong')}>
                {t('preview.championship')}
              </abbr>
              <span>{t('preview.record', { games: player.role.games, wins: player.role.wins })}</span>
            </span>
            {player.role.champion && (
              <span className="lane__stat">
                <abbr className="lane__label" title={t('preview.mainLong')}>
                  {t('preview.main')}
                </abbr>
                <span>{player.role.champion.name}</span>
              </span>
            )}
          </>
        ) : (
          <span className="lane__stat lane__diff">{t('preview.noGames')}</span>
        )}
      </span>
    </div>
  )
}
