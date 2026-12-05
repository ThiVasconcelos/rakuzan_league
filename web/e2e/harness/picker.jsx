// Test-only page for e2e/polish.spec.ts, served by the Vite dev server: the
// date-time picker (no app page mounts it yet) and locale-formatted numbers.
// Plain JSX on purpose: it stays out of the type-checked projects.
import { StrictMode, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { useTranslation } from 'react-i18next'
import '../../../design-manual/fonts.css'
import '../../../design-manual/tokens.css'
import '../../../design-manual/components.css'
import '../../src/i18n'
import { DateTimePicker } from '../../src/components/DateTimePicker'
import { formatNumber } from '../../src/format'

export function Harness() {
  const { t, i18n } = useTranslation()
  const [value, setValue] = useState(null)
  const lng = i18n.language

  return (
    <main className="container section">
      <button
        className="btn btn--ghost btn--sm"
        type="button"
        aria-label={t('nav.switchLanguage')}
        onClick={() => i18n.changeLanguage(lng === 'en' ? 'pt-BR' : 'en')}
      >
        {t('nav.otherLanguage')}
      </button>
      {/* Round 4's week, Mon 11 – Sun 17/01/2027, as the series editor gives it. */}
      <DateTimePicker
        label={t('rules.scheduling.title')}
        value={value}
        onChange={setValue}
        timeZone="America/Sao_Paulo"
        min="2027-01-11"
        max="2027-01-17"
      />
      <output data-testid="value">{value ?? ''}</output>
      <ul data-testid="numbers">
        <li>{formatNumber(8.1, lng)}</li>
        <li>{formatNumber(0.523, lng, { style: 'percent', maximumFractionDigits: 1 })}</li>
        <li>{formatNumber(-3, lng, { signDisplay: 'exceptZero' })}</li>
        <li>{formatNumber(12345.6, lng)}</li>
      </ul>
    </main>
  )
}

createRoot(document.getElementById('root')).render(
  <StrictMode>
    <Harness />
  </StrictMode>,
)
