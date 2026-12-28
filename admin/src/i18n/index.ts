import i18n from 'i18next'
import {initReactI18next} from 'react-i18next'
import {DEFAULT_LANGUAGE, FALLBACK_LANGUAGE, LANGUAGE_CODES, NAMESPACES, STORAGE_KEY} from './languages'

// en and vi are bundled eagerly so the first paint never flashes raw keys or the wrong language.
const modules = import.meta.glob('/src/locales/{en,vi}/*.json', {eager: true}) as Record<
    string,
    {default: Record<string, string>}
>
const resources: Record<string, Record<string, Record<string, string>>> = {en: {}, vi: {}}
for (const [path, mod] of Object.entries(modules)) {
    const [lng, file] = path.split('/').slice(-2)
    resources[lng][file.replace('.json', '')] = mod.default
}

// Vietnamese is the default: browser language is ignored, only a saved choice wins.
const saved = localStorage.getItem(STORAGE_KEY)
const initialLanguage = LANGUAGE_CODES.includes(saved ?? '') ? saved! : DEFAULT_LANGUAGE

i18n.use(initReactI18next).init({
    // Locale files are FLAT json, so keys are literal (no nesting);
    // namespaces are still addressed with the `:` separator, e.g. t('nav:dashboard').
    keySeparator: false,
    lng: initialLanguage,
    fallbackLng: FALLBACK_LANGUAGE, // keys missing in vi show English, never the raw key
    supportedLngs: LANGUAGE_CODES,
    nonExplicitSupportedLngs: true, // map e.g. "en-US" → "en"
    ns: NAMESPACES as unknown as string[],
    defaultNS: 'common',
    resources,
    interpolation: {escapeValue: false},
    react: {useSuspense: false},
})

// Keep <html lang> in sync (also set pre-paint in index.html).
// resolvedLanguage, not lng: an unsupported code (e.g. a stale "fr") resolves to en.
i18n.on('languageChanged', (lng) => {
    document.documentElement.lang = i18n.resolvedLanguage ?? lng
})

export default i18n
