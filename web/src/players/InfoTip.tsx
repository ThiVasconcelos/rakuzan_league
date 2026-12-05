import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { type TipOptions, useTip } from './useTip'

// Info tooltip (design-manual → Info tooltip): what a number measures and
// how it is computed, beside the number.

interface Props extends TipOptions {
  label: string // what the number is: "KDA", "Farm"
  children: ReactNode // the tip's words
}

// The small "i" button beside a label (its accessible name: "What is KDA?").
export function InfoTip({ label, children, ...options }: Props) {
  const { t } = useTranslation('players')
  const { props, open, tip } = useTip(children, options)
  return (
    <>
      <button {...props} className="info" aria-label={t('info.what', { label })} data-open={open || undefined}>
        <span aria-hidden="true">i</span>
      </button>
      {tip}
    </>
  )
}
