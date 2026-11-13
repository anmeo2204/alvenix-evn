/**
 * Minimal iCalendar (.ics) export/import for the Calendar app — pure JS, no dependency.
 * Handles the common VEVENT properties (SUMMARY, DTSTART/DTEND, DESCRIPTION, LOCATION, RRULE) plus
 * RFC-5545 line folding + text escaping. Times are treated as floating local time (no TZID), which
 * matches how the app stores event dates.
 */

import type {CalendarEvent, RecurFreq, Recurrence, WeekdayCode} from '@/data/calendar'

const pad = (n: number) => String(n).padStart(2, '0')

/* ------------------------------ export ------------------------------ */

function escapeText(s: string): string {
    return s.replace(/\\/g, '\\\\').replace(/;/g, '\\;').replace(/,/g, '\\,').replace(/\r?\n/g, '\\n')
}

/** Fold a content line to ≤75 octets with CRLF + single space, per RFC 5545. */
function fold(line: string): string {
    if (line.length <= 75) return line
    const chunks: string[] = []
    let i = 0
    while (i < line.length) {
        chunks.push((i === 0 ? '' : ' ') + line.slice(i, i + 74))
        i += 74
    }
    return chunks.join('\r\n')
}

/** Local ISO (`YYYY-MM-DD[THH:mm:ss]`) → ICS date/date-time value (floating, no zone). */
function toIcsValue(iso: string, allDay: boolean): string {
    if (allDay) return iso.slice(0, 10).replace(/-/g, '')
    const [d, t = '00:00:00'] = iso.split('T')
    return `${d.replace(/-/g, '')}T${t.replace(/:/g, '').padEnd(6, '0')}`
}

/** Current instant as a UTC DTSTAMP. */
function dtstamp(): string {
    const d = new Date()
    return (
        `${d.getUTCFullYear()}${pad(d.getUTCMonth() + 1)}${pad(d.getUTCDate())}` +
        `T${pad(d.getUTCHours())}${pad(d.getUTCMinutes())}${pad(d.getUTCSeconds())}Z`
    )
}

const CODE_TO_BYDAY: Record<WeekdayCode, string> = {
    mo: 'MO',
    tu: 'TU',
    we: 'WE',
    th: 'TH',
    fr: 'FR',
    sa: 'SA',
    su: 'SU',
}

function recurrenceToRrule(r: Recurrence): string {
    const bits = [`FREQ=${r.freq.toUpperCase()}`, `INTERVAL=${r.interval || 1}`]
    if (r.byweekday?.length) bits.push(`BYDAY=${r.byweekday.map((c) => CODE_TO_BYDAY[c]).join(',')}`)
    if (r.until) bits.push(`UNTIL=${r.until.replace(/-/g, '')}`)
    return bits.join(';')
}

/** Serialize events to a VCALENDAR string. */
export function eventsToIcs(events: CalendarEvent[]): string {
    const lines: string[] = [
        'BEGIN:VCALENDAR',
        'VERSION:2.0',
        'PRODID:-//Alvenix//Calendar//EN',
        'CALSCALE:GREGORIAN',
    ]
    const stamp = dtstamp()
    for (const e of events) {
        lines.push('BEGIN:VEVENT')
        lines.push(`UID:${e.id}@adminpanel.local`)
        lines.push(`DTSTAMP:${stamp}`)
        lines.push(`SUMMARY:${escapeText(e.title)}`)
        if (e.allDay) {
            lines.push(`DTSTART;VALUE=DATE:${toIcsValue(e.start, true)}`)
            if (e.end) lines.push(`DTEND;VALUE=DATE:${toIcsValue(e.end, true)}`)
        } else {
            lines.push(`DTSTART:${toIcsValue(e.start, false)}`)
            if (e.end) lines.push(`DTEND:${toIcsValue(e.end, false)}`)
        }
        if (e.description) lines.push(`DESCRIPTION:${escapeText(e.description)}`)
        if (e.location) lines.push(`LOCATION:${escapeText(e.location)}`)
        if (e.recurrence) lines.push(`RRULE:${recurrenceToRrule(e.recurrence)}`)
        lines.push('END:VEVENT')
    }
    lines.push('END:VCALENDAR')
    return lines.map(fold).join('\r\n')
}

/** Trigger a browser download of an .ics file. */
export function downloadIcs(filename: string, text: string): void {
    const blob = new Blob([text], {type: 'text/calendar;charset=utf-8'})
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = filename.endsWith('.ics') ? filename : `${filename}.ics`
    document.body.appendChild(a)
    a.click()
    a.remove()
    URL.revokeObjectURL(url)
}

/* ------------------------------ import ------------------------------ */

function unescapeText(s: string): string {
    return s.replace(/\\n/gi, '\n').replace(/\\,/g, ',').replace(/\\;/g, ';').replace(/\\\\/g, '\\')
}

/** ICS date/date-time value → local ISO (`YYYY-MM-DD` or `YYYY-MM-DDTHH:mm:ss`). */
function fromIcsValue(value: string): {iso: string; allDay: boolean} {
    const v = value.trim()
    // Date only: YYYYMMDD
    if (/^\d{8}$/.test(v)) {
        return {iso: `${v.slice(0, 4)}-${v.slice(4, 6)}-${v.slice(6, 8)}`, allDay: true}
    }
    // Date-time: YYYYMMDDTHHMMSS(Z)?
    const m = /^(\d{4})(\d{2})(\d{2})T(\d{2})(\d{2})(\d{2})?(Z)?$/.exec(v)
    if (m) {
        const [, y, mo, d, h, mi, s = '00', z] = m
        if (z) {
            // UTC → local wall clock
            const dt = new Date(Date.UTC(+y, +mo - 1, +d, +h, +mi, +s))
            return {
                iso: `${dt.getFullYear()}-${pad(dt.getMonth() + 1)}-${pad(dt.getDate())}T${pad(dt.getHours())}:${pad(dt.getMinutes())}:${pad(dt.getSeconds())}`,
                allDay: false,
            }
        }
        return {iso: `${y}-${mo}-${d}T${h}:${mi}:${s}`, allDay: false}
    }
    return {iso: v, allDay: false}
}

const BYDAY_TO_CODE: Record<string, WeekdayCode> = {
    MO: 'mo',
    TU: 'tu',
    WE: 'we',
    TH: 'th',
    FR: 'fr',
    SA: 'sa',
    SU: 'su',
}

function rruleToRecurrence(value: string): Recurrence | undefined {
    const parts: Record<string, string> = {}
    for (const kv of value.split(';')) {
        const [k, val] = kv.split('=')
        if (k && val) parts[k.toUpperCase()] = val
    }
    const freq = parts.FREQ?.toLowerCase()
    if (freq !== 'daily' && freq !== 'weekly' && freq !== 'monthly') return undefined
    const rec: Recurrence = {freq: freq as RecurFreq, interval: Number(parts.INTERVAL) || 1}
    if (parts.BYDAY) {
        rec.byweekday = parts.BYDAY.split(',')
            .map((d) => BYDAY_TO_CODE[d.trim().slice(-2).toUpperCase()])
            .filter(Boolean) as WeekdayCode[]
    }
    if (parts.UNTIL) {
        const u = parts.UNTIL.slice(0, 8)
        if (/^\d{8}$/.test(u)) rec.until = `${u.slice(0, 4)}-${u.slice(4, 6)}-${u.slice(6, 8)}`
    }
    return rec
}

/** Split a raw property line into `{name, params, value}` (params are the bits after `;`). */
function splitLine(line: string): {name: string; params: string[]; value: string} {
    const colon = line.indexOf(':')
    if (colon === -1) return {name: line, params: [], value: ''}
    const head = line.slice(0, colon)
    const value = line.slice(colon + 1)
    const [name, ...params] = head.split(';')
    return {name: name.toUpperCase(), params, value}
}

/**
 * Parse a VCALENDAR string into partial events (no id/category — the caller assigns those).
 * Handles line unfolding and the common VEVENT properties.
 */
export function parseIcs(text: string): Partial<CalendarEvent>[] {
    // Unfold: a line beginning with a space/tab continues the previous one.
    const raw = text.replace(/\r\n/g, '\n').replace(/\r/g, '\n').split('\n')
    const lines: string[] = []
    for (const l of raw) {
        if ((l.startsWith(' ') || l.startsWith('\t')) && lines.length) lines[lines.length - 1] += l.slice(1)
        else lines.push(l)
    }

    const out: Partial<CalendarEvent>[] = []
    let cur: Partial<CalendarEvent> | null = null
    for (const line of lines) {
        const {name, params, value} = splitLine(line)
        if (name === 'BEGIN' && value === 'VEVENT') {
            cur = {allDay: false, attendeeIds: []}
        } else if (name === 'END' && value === 'VEVENT') {
            if (cur && cur.start) out.push(cur)
            cur = null
        } else if (cur) {
            const isDate = params.some((p) => p.toUpperCase() === 'VALUE=DATE')
            if (name === 'SUMMARY') cur.title = unescapeText(value)
            else if (name === 'DESCRIPTION') cur.description = unescapeText(value)
            else if (name === 'LOCATION') cur.location = unescapeText(value)
            else if (name === 'DTSTART') {
                const {iso, allDay} = fromIcsValue(value)
                cur.start = iso
                cur.allDay = allDay || isDate
            } else if (name === 'DTEND') {
                cur.end = fromIcsValue(value).iso
            } else if (name === 'RRULE') {
                const rec = rruleToRecurrence(value)
                if (rec) cur.recurrence = rec
            }
        }
    }
    // Ensure a title fallback.
    return out.map((e) => ({...e, title: e.title || 'Untitled event'}))
}
