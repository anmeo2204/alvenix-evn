import i18n from 'i18next'
import {initReactI18next} from 'react-i18next'
import LanguageDetector from 'i18next-browser-languagedetector'
import resourcesToBackend from 'i18next-resources-to-backend'
import {DEFAULT_LANGUAGE, LANGUAGE_CODES, NAMESPACES} from './languages'

// English is bundled eagerly so the first paint is never a flash of raw keys.
const enModules = import.meta.glob('/src/locales/en/*.json', {eager: true}) as Record<
    string,
    {default: Record<string, string>}
>
const enResources: Record<string, Record<string, string>> = {}
for (const [path, mod] of Object.entries(enModules)) {
    const ns = path.split('/').pop()!.replace('.json', '')
    enResources[ns] = mod.default
}

// Other languages load lazily — Vite emits one chunk per namespace file, so only
// the active language's namespaces are fetched.
// `en` is excluded — it's bundled eagerly above (resources.en) so its backend
// loader is never called; excluding it also avoids Vite's static+dynamic glob overlap warning.
const lazyModules = import.meta.glob(['/src/locales/*/*.json', '!/src/locales/en/*.json'])

i18n.use(
    resourcesToBackend((language: string, namespace: string) => {
        const loader = lazyModules[`/src/locales/${language}/${namespace}.json`]
        if (!loader) return Promise.reject(new Error(`No locale: ${language}/${namespace}`))
        return loader()
    }),
)
    .use(LanguageDetector)
    .use(initReactI18next)
    .init({
        // Locale files are FLAT json, so keys are literal (no nesting);
        // namespaces are still addressed with the `:` separator, e.g. t('nav:dashboard').
        keySeparator: false,
        fallbackLng: DEFAULT_LANGUAGE,
        supportedLngs: LANGUAGE_CODES,
        nonExplicitSupportedLngs: true, // map e.g. "en-US" → "en"
        ns: NAMESPACES as unknown as string[],
        defaultNS: 'common',
        resources: {en: enResources},
        partialBundledLanguages: true, // en is bundled; the rest come from the backend
        detection: {
            order: ['localStorage', 'navigator'],
            lookupLocalStorage: 'language',
            caches: ['localStorage'],
        },
        interpolation: {escapeValue: false},
        react: {useSuspense: false},
    })

// Keep <html lang> in sync (also set pre-paint in index.html).
// resolvedLanguage, not lng: an unsupported code (e.g. a stale "fr") resolves to en.
i18n.on('languageChanged', (lng) => {
    document.documentElement.lang = i18n.resolvedLanguage ?? lng
})

export default i18n
