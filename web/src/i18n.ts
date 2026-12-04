import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import authEn from './locales/auth.en.json'
import authPtBR from './locales/auth.pt-BR.json'
import en from './locales/en.json'
import ptBR from './locales/pt-BR.json'
import tavernEn from './locales/tavern.en.json'
import tavernPtBR from './locales/tavern.pt-BR.json'

export const LOCALES = ['pt-BR', 'en'] as const
export type Locale = (typeof LOCALES)[number]

// One namespace per area, so each feature owns its own catalog files.
export const resources = {
  'pt-BR': { translation: ptBR, auth: authPtBR, tavern: tavernPtBR },
  en: { translation: en, auth: authEn, tavern: tavernEn },
} as const

const STORAGE_KEY = 'locale'

function isLocale(value: string | null): value is Locale {
  return LOCALES.some((l) => l === value)
}

// Saved choice first, then the browser language; pt-BR is the default.
function initialLocale(): Locale {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (isLocale(saved)) return saved
  } catch {
    // Storage can be blocked; the browser language still works.
  }
  return navigator.language.toLowerCase().startsWith('en') ? 'en' : 'pt-BR'
}

i18n.use(initReactI18next).init({
  resources,
  ns: ['translation', 'auth', 'tavern'],
  defaultNS: 'translation',
  lng: initialLocale(),
  fallbackLng: 'pt-BR',
  interpolation: { escapeValue: false },
})

document.documentElement.lang = i18n.language
i18n.on('languageChanged', (lng) => {
  document.documentElement.lang = lng
  try {
    localStorage.setItem(STORAGE_KEY, lng)
  } catch {
    // Not persisted; the choice still applies to this visit.
  }
})

export default i18n
