import 'i18next'
import type { resources } from './i18n'

// Type-checks every t() key against the pt-BR catalogs.
declare module 'i18next' {
  interface CustomTypeOptions {
    defaultNS: 'translation'
    resources: (typeof resources)['pt-BR']
  }
}
