import {asset} from '@/lib/asset'
/** Supported languages: Vietnamese (default), English (source and fallback). */
export interface Language {
    code: string
    /** English name. */
    label: string
    /** Endonym (shown in the picker). */
    native: string
    /** Flag image (SVG) served from `public/flags/`. */
    flag: string
}

export const LANGUAGES: Language[] = [
    {code: 'en', label: 'Global', native: 'English', flag: asset('/flags/en.svg')},
    {code: 'vi', label: 'Vietnamese', native: 'Tiếng Việt', flag: asset('/flags/vi.svg')},
]

export const LANGUAGE_CODES = LANGUAGES.map((l) => l.code)

export const DEFAULT_LANGUAGE = 'vi'

/** Language used for keys missing in the active language. */
export const FALLBACK_LANGUAGE = 'en'

/** localStorage key holding the user's explicit language choice. The old `language` key was auto-cached by the detector, so it is ignored. */
export const STORAGE_KEY = 'ui-language'

/** Translation namespaces — one flat JSON file per namespace per language. */
export const NAMESPACES = [
    'common',
    'nav',
    'header',
    'footer',
    'customizer',
    'search',
    'dashboard',
    'pages',
    'chat',
    'notifications',
    'scrumboard',
    'calendar',
    'staff',
    'roster',
    'rosterreport',
    'pricing',
    'contacts',
    'email',
    'forms',
    'demo',
    'faq',
    'invoice',
    'cookies',
    'settings',
    'errors',
    'auth',
    'users',
    'content',
    'taxonomy',
    'media',
    'roles',
    'widgets',
] as const
