import {asset} from '@/lib/asset'
/** Supported languages: English (source and fallback) and Vietnamese. */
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

export const DEFAULT_LANGUAGE = 'en'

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
