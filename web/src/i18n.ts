import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'
import en from './locales/en.json'
import zhCN from './locales/zh-CN.json'

export type Language = 'system' | 'en' | 'zh-CN'
const preferenceKey = 'mc-language'

export function preferredLanguage(): Language {
  const saved = localStorage.getItem(preferenceKey)
  return saved === 'en' || saved === 'zh-CN' ? saved : 'system'
}

export function resolveLanguage(mode: Language, system = navigator.language) {
  if (mode !== 'system') return mode
  return /^zh(?:-|$)/i.test(system) ? 'zh-CN' : 'en'
}

i18n.on('languageChanged', (language) => {
  document.documentElement.lang = language
  document.title = i18n.t('productName')
})

void i18n.use(initReactI18next).init({
  resources: { en: { translation: en }, 'zh-CN': { translation: zhCN } },
  lng: resolveLanguage(preferredLanguage()),
  fallbackLng: 'en',
  interpolation: { escapeValue: false },
  initAsync: false,
})

export function setLanguage(mode: Language) {
  localStorage.setItem(preferenceKey, mode)
  void i18n.changeLanguage(resolveLanguage(mode))
}

window.addEventListener('languagechange', () => {
  if (preferredLanguage() === 'system')
    void i18n.changeLanguage(resolveLanguage('system'))
})

export default i18n
