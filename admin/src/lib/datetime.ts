/**
 * Pure string↔Date converters for the local timezone. Used to bridge string-based date/time
 * state (`'YYYY-MM-DD'`, `'HH:mm'`) with the Date-based DatePicker/TimePicker primitives.
 * Bare `new Date('YYYY-MM-DD')` parses as UTC midnight — these build/read *local* dates.
 */

const pad = (n: number) => String(n).padStart(2, '0')

/** `'YYYY-MM-DD'` → local Date at midnight (or null if empty/invalid). */
export function parseLocalDate(value: string | undefined | null): Date | null {
    if (!value) return null
    const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(value)
    if (!m) return null
    return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]))
}

/** Date → `'YYYY-MM-DD'` (local). */
export function formatLocalDate(d: Date | null): string {
    if (!d) return ''
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

/** `'HH:mm'` → a Date (today) with that time (or null). */
export function parseLocalTime(value: string | undefined | null): Date | null {
    if (!value) return null
    const m = /^(\d{1,2}):(\d{2})/.exec(value)
    if (!m) return null
    const d = new Date()
    d.setHours(Number(m[1]), Number(m[2]), 0, 0)
    return d
}

/** Date → `'HH:mm'` (local). */
export function formatLocalTime(d: Date | null): string {
    if (!d) return ''
    return `${pad(d.getHours())}:${pad(d.getMinutes())}`
}
