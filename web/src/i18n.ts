import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import adminEn from './locales/admin.en.json'
import arenaEn from './locales/arena.en.json'
import arenaPtBR from './locales/arena.pt-BR.json'
import adminPtBR from './locales/admin.pt-BR.json'
import authEn from './locales/auth.en.json'
import authPtBR from './locales/auth.pt-BR.json'
import gamesEn from './locales/games.en.json'
import gamesPtBR from './locales/games.pt-BR.json'
import joinEn from './locales/join.en.json'
import joinPtBR from './locales/join.pt-BR.json'
import mvpEn from './locales/mvp.en.json'
import mvpPtBR from './locales/mvp.pt-BR.json'
import playersEn from './locales/players.en.json'
import playersPtBR from './locales/players.pt-BR.json'
import tavernEn from './locales/tavern.en.json'
import tavernPtBR from './locales/tavern.pt-BR.json'
import en from './locales/en.json'
import ptBR from './locales/pt-BR.json'

export const LOCALES = ['pt-BR', 'en'] as const
export type Locale = (typeof LOCALES)[number]

// One namespace per area, so each feature owns its own catalog files.
export const resources = {
  'pt-BR': { translation: ptBR, admin: adminPtBR, arena: arenaPtBR, auth: authPtBR, games: gamesPtBR, join: joinPtBR, mvp: mvpPtBR, players: playersPtBR, tavern: tavernPtBR },
  en: { translation: en, admin: adminEn, arena: arenaEn, auth: authEn, games: gamesEn, join: joinEn, mvp: mvpEn, players: playersEn, tavern: tavernEn },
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
  ns: ['translation', 'admin', 'arena', 'auth', 'games', 'join', 'mvp', 'players', 'tavern'],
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
