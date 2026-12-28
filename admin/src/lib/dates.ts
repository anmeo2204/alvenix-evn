/**
 * Pure Intl-based date-label helpers for chart axes and demo data.
 * Month/weekday names must never be i18n keys — they come from the active
 * locale via Intl, so charts re-label themselves on language change (the
 * calling component re-renders via useTranslation; pass `i18n.language`).
 */

/** Short month names ("Jan"…"Dec" / "1月"…"12月") for the given locale. Slice for partial ranges. */
export function monthsShort(locale: string): string[] {
    return Array.from({length: 12}, (_, m) =>
        new Date(2024, m, 1).toLocaleDateString(locale, {month: 'short'}),
    )
}

/** Locale "Jul 12" / "7月12日" style label from a 1-based month + day. */
export function monthDayShort(locale: string, month: number, day: number): string {
    return new Date(2024, month - 1, day).toLocaleDateString(locale, {month: 'short', day: 'numeric'})
}

/** Compact relative-past label ("2 min. ago" / "2分前") for demo activity feeds. */
export function relTimeShort(locale: string, value: number, unit: Intl.RelativeTimeFormatUnit): string {
    return new Intl.RelativeTimeFormat(locale, {style: 'narrow'}).format(-value, unit)
}

/** API date ("2026-10-05" or "2026-10-05T00:00:00Z") as "05/10/2026". Reads the date part only, so no timezone shift. */
export function formatDMY(value: string): string {
    const [y, m, d] = value.slice(0, 10).split('-')
    return d && m && y ? `${d}/${m}/${y}` : value
}

/** "2026-10-05" (or an RFC 3339 string) to a local Date at midnight, for DatePicker. */
export function fromISODate(value: string): Date {
    return new Date(`${value.slice(0, 10)}T00:00:00`)
}

/** Local Date to "2026-10-05". Avoids toISOString, which shifts the day in UTC+7. */
export function toISODate(d: Date): string {
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}
