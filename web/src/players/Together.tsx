import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { refreshMe, useMe } from '../auth/useMe'
import { TeamTag } from '../components/TeamTag'
import { formatNumber } from '../format'
import { PLAYERS_PATH } from '../routes'
import { setSharesTeammates, usePlayerTogether } from './api'
import { ErrorState } from './ErrorState'

// Played together (docs/players.md, Stats views — item 6; design-manual →
// Player page): the league players this player queued ranked games with,
// on the same team — shown only when both chose it. On their own page the
// player makes the choice here. Never called "duo".
export function TogetherBlock({ id }: { id: number }) {
  const { t, i18n } = useTranslation(['players', 'translation'])
  const lng = i18n.language
  const [me] = useMe()
  const [state, retry] = usePlayerTogether(id)
  const [saving, setSaving] = useState(false)
  const [failed, setFailed] = useState(false)
  const [pending, setPending] = useState<boolean | null>(null) // the choice being saved: the box shows it at once
  const own = me.status === 'signedIn' && me.me.player?.id === id
  const shares = own && me.status === 'signedIn' && me.me.settings?.sharesTeammates === true
  const shown = state.status === 'ready' && state.value.shown
  if (!own && !shown) return null

  const toggle = async (on: boolean) => {
    setSaving(true)
    setFailed(false)
    setPending(on)
    const ok = await setSharesTeammates(on)
    setSaving(false)
    if (ok) {
      await refreshMe()
      retry()
    } else {
      setFailed(true)
    }
    setPending(null)
  }

  let body
  if (state.status === 'loading')
    body = (
      <p className="records__note" role="status">
        {t('state.loading', { ns: 'translation' })}
      </p>
    )
  else if (state.status === 'error') body = <ErrorState code={state.code} retry={retry} />
  else if (!state.value.shown) body = null
  else if (state.value.players.length === 0) body = <p className="records__note">{t('together.nobody')}</p>
  else
    body = (
      <ul className="together">
        {state.value.players.map((p) => (
          <li key={p.id} className="together__row">
            {p.team && <TeamTag team={p.team} />}
            <Link className="text-link" to={`${PLAYERS_PATH}/${p.id}-${p.slug}`}>
              {p.nickname}
            </Link>
            <span className="together__games">
              {t('together.games', { count: p.games, wins: formatNumber(p.wins, lng) })}
            </span>
          </li>
        ))}
      </ul>
    )

  return (
    <section className="player-details__block" aria-labelledby="details-together">
      <h2 className="player-details__title" id="details-together">
        {t('together.title')}
      </h2>
      {own && (
        <label className="together__choice">
          <input type="checkbox" checked={pending ?? shares} disabled={saving} onChange={(event) => toggle(event.target.checked)} />
          <span>{t('together.choice')}</span>
        </label>
      )}
      {own && <p className="records__note">{t('together.why')}</p>}
      {failed && (
        <p className="records__note" role="alert">
          {t('together.failed')}
        </p>
      )}
      {body}
    </section>
  )
}
