import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { Icon } from '../components/Icon'
import { flowLink, type JoinPathKey } from './paths'

// A way into the league (design-manual → Entry tile): it opens its flow on
// the join page, from there or from the players page's free agents.
export function PathTile({ path, current = false }: { path: JoinPathKey; current?: boolean }) {
  const { t } = useTranslation('join')
  return (
    <Link className="entry-tile" to={flowLink(path)} aria-current={current ? 'true' : undefined}>
      <span className="entry-tile__mark" aria-hidden="true">
        {path === 'claim' ? <Icon name="check" /> : '+'}
      </span>
      <span className="entry-tile__title">{t(`paths.${path}.title`)}</span>
      <span className="entry-tile__body">{t(`paths.${path}.body`)}</span>
    </Link>
  )
}
