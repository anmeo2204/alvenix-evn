/** Curated country list for the PhoneInput dial-code picker. Names are proper nouns (not i18n'd);
 *  flags are emoji so no image assets are needed. */
export interface Country {
    /** ISO 3166-1 alpha-2 code. */
    code: string
    name: string
    /** International dial prefix, incl. the leading "+". */
    dial: string
    /** Emoji flag. */
    flag: string
}

export const COUNTRIES: Country[] = [
    {code: 'US', name: 'United States', dial: '+1', flag: '🇺🇸'},
    {code: 'CA', name: 'Canada', dial: '+1', flag: '🇨🇦'},
    {code: 'GB', name: 'United Kingdom', dial: '+44', flag: '🇬🇧'},
    {code: 'DE', name: 'Germany', dial: '+49', flag: '🇩🇪'},
    {code: 'FR', name: 'France', dial: '+33', flag: '🇫🇷'},
    {code: 'ES', name: 'Spain', dial: '+34', flag: '🇪🇸'},
    {code: 'IN', name: 'India', dial: '+91', flag: '🇮🇳'},
    {code: 'JP', name: 'Japan', dial: '+81', flag: '🇯🇵'},
    {code: 'CN', name: 'China', dial: '+86', flag: '🇨🇳'},
    {code: 'BR', name: 'Brazil', dial: '+55', flag: '🇧🇷'},
    {code: 'AU', name: 'Australia', dial: '+61', flag: '🇦🇺'},
    {code: 'SG', name: 'Singapore', dial: '+65', flag: '🇸🇬'},
    {code: 'AE', name: 'United Arab Emirates', dial: '+971', flag: '🇦🇪'},
]
