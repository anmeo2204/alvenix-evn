/** Login form validators. Each returns a per-field map of i18n message KEYS in the `auth` namespace. */
export type AuthErrors = Record<string, string>

export interface LoginValues {
    email: string
    password: string
}

const EMAIL = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

export function validateLogin(v: LoginValues): AuthErrors {
    const e: AuthErrors = {}
    if (!v.email.trim()) e.email = 'errEmailRequired'
    else if (!EMAIL.test(v.email.trim())) e.email = 'errEmailInvalid'
    if (!v.password) e.password = 'errPasswordRequired'
    return e
}
