import {useTranslation} from 'react-i18next'
import {DEFAULT_LANGUAGE, LANGUAGES, STORAGE_KEY, type Language} from '@/i18n/languages'

/** Thin wrapper over react-i18next for the language switcher UI. */
export function useLanguage() {
    const {i18n} = useTranslation()
    const current = i18n.resolvedLanguage ?? i18n.language ?? DEFAULT_LANGUAGE
    const language: Language = LANGUAGES.find((l) => l.code === current) ?? LANGUAGES[0]

    return {
        /** Active language descriptor. */
        language,
        /** Active language code (e.g. 'en'). */
        code: language.code,
        /** All selectable languages. */
        languages: LANGUAGES,
        /** Switch language and remember the explicit choice. */
        setLanguage: (code: string) => {
            localStorage.setItem(STORAGE_KEY, code)
            return i18n.changeLanguage(code)
        },
    }
}
