/**
 * Calendar types shared by `lib/ics.ts`. Seed/demo event data is not included
 * in the base app — pull types and usage from the shared template checkout
 * named in `AGENTS.md` (`src/data/calendar.ts`) when adding the calendar feature.
 */

/** Weekday codes used by both the UI chips and the rrule mapping (Mon-first). */
export const WEEKDAY_CODES = ['mo', 'tu', 'we', 'th', 'fr', 'sa', 'su'] as const
export type WeekdayCode = (typeof WEEKDAY_CODES)[number]

export type RecurFreq = 'daily' | 'weekly' | 'monthly'

/** A simple recurrence rule. `byweekday` applies to weekly; `until` is a `YYYY-MM-DD` end date. */
export interface Recurrence {
    freq: RecurFreq
    interval: number
    byweekday?: WeekdayCode[]
    until?: string
}

export interface CalendarEvent {
    id: string
    title: string
    description?: string
    /** Local ISO — `YYYY-MM-DD` for all-day, `YYYY-MM-DDTHH:mm:ss` for timed. */
    start: string
    /** Optional end (same format as `start`). */
    end?: string
    allDay: boolean
    categoryId: string
    location?: string
    attendeeIds: string[]
    /** When set, the event repeats; `start` is the anchor (DTSTART). */
    recurrence?: Recurrence
}
