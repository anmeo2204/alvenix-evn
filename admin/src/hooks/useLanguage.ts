import {useTranslation} from 'react-i18next'
import {LANGUAGES, type Language} from '@/i18n/languages'

/** Thin wrapper over react-i18next for the language switcher UI. */
export function useLanguage() {
    const {i18n} = useTranslation()
    const current = i18n.resolvedLanguage ?? i18n.language ?? 'en'
    const language: Language = LANGUAGES.find((l) => l.code === current) ?? LANGUAGES[0]

    return {
        /** Active language descriptor. */
        language,
        /** Active language code (e.g. 'en'). */
        code: language.code,
        /** All selectable languages. */
        languages: LANGUAGES,
        /** Switch language (persists to localStorage via the detector). */
        setLanguage: (code: string) => i18n.changeLanguage(code),
    }
}
