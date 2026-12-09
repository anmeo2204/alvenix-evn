import {asset} from '@/lib/asset'
/** Supported languages — mirrors the DeepL translate tool's target set (+ source en). */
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
    {code: 'fr', label: 'French', native: 'Français', flag: asset('/flags/fr.svg')},
    {code: 'nl', label: 'Dutch', native: 'Nederlands', flag: asset('/flags/nl.svg')},
    {code: 'de', label: 'German', native: 'Deutsch', flag: asset('/flags/de.svg')},
    {code: 'es', label: 'Spanish', native: 'Español', flag: asset('/flags/es.svg')},
    {code: 'pt', label: 'Portuguese', native: 'Português', flag: asset('/flags/pt.svg')},
    {code: 'zh', label: 'Chinese', native: '中文', flag: asset('/flags/zh.svg')},
    {code: 'ja', label: 'Japanese', native: '日本語', flag: asset('/flags/ja.svg')},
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
    'widgets',
] as const
