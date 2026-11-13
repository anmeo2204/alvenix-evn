export type PasswordTone = 'danger' | 'warning' | 'info' | 'success'

/** Pure password-strength scorer (no i18n). 0 = empty, 1 = weak … 4 = strong. */
export function passwordScore(pw: string): {score: 0 | 1 | 2 | 3 | 4; tone: PasswordTone} {
    if (!pw) return {score: 0, tone: 'danger'}
    let s = 0
    if (pw.length >= 8) s++
    if (/[a-z]/.test(pw) && /[A-Z]/.test(pw)) s++
    if (/\d/.test(pw)) s++
    if (/[^A-Za-z0-9]/.test(pw)) s++
    const score = Math.max(1, s) as 1 | 2 | 3 | 4
    const tone: PasswordTone =
        score <= 1 ? 'danger' : score === 2 ? 'warning' : score === 3 ? 'info' : 'success'
    return {score, tone}
}
