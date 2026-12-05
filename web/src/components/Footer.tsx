import { useTranslation } from 'react-i18next'

// The author's signature: a Riot ID (a proper noun) and the year the site
// was made, both data; only the words around them are translated.
const SIGNATURE = { author: 'pitbull#cat', year: '2026' }

// Every page carries Riot's legal notice, then the signature
// (design-manual → Footer).
export function Footer() {
  const { t } = useTranslation()
  return (
    <footer className="footer container">
      <p>{t('footer.legal')}</p>
      <p>{t('footer.signature', SIGNATURE)}</p>
    </footer>
  )
}
