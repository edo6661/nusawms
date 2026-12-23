import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import en from './locales/en.json';
import id from './locales/id.json';

const STORAGE_KEY = 'nusawms-lang';

function getInitialLanguage(): 'en' | 'id' {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved === 'en' || saved === 'id') return saved;
  } catch {
    // ignore storage errors in restricted environments
  }
  return 'en';
}

function syncDocumentLang(lang: 'en' | 'id'): void {
  if (typeof document !== 'undefined') {
    document.documentElement.lang = lang;
  }
}

const initialLanguage = getInitialLanguage();
syncDocumentLang(initialLanguage);

void i18n.use(initReactI18next).init({
  resources: {
    en: { translation: en },
    id: { translation: id },
  },
  lng: initialLanguage,
  fallbackLng: 'en',
  interpolation: {
    escapeValue: false,
  },
});

export function setAppLanguage(lang: 'en' | 'id'): void {
  syncDocumentLang(lang);
  void i18n.changeLanguage(lang);
  try {
    localStorage.setItem(STORAGE_KEY, lang);
  } catch {
    // ignore storage errors
  }
}

export default i18n;
