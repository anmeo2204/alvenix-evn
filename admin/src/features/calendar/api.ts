import {apiRequest} from '@/lib/api'
export type HolidayKind = 'off' | 'makeup' | 'note'
export interface Holiday {
    id: string
    day: string
    label: string
    lunar_label: string | null
    /** off: holiday or substitute day off; makeup: a weekend that is worked; note: listed only. */
    kind: HolidayKind
}
export interface Month {
    year: number
    month: number
    norm_days: number
    status: 'draft' | 'published' | 'locked'
    published_by: string | null
    published_at: string | null
}
export const listHolidays = (y: number, signal: AbortSignal) =>
    apiRequest<{items: Holiday[]}>(`/calendar/holidays?year=${y}`, {
        signal,
        requiredPermission: 'calendar.list',
    })
// The API binds JSON dates as RFC 3339; the date input gives YYYY-MM-DD.
const withDay = (body: Omit<Holiday, 'id'>) => ({...body, day: `${body.day.slice(0, 10)}T00:00:00Z`})
export const createHoliday = (body: Omit<Holiday, 'id'>) =>
    apiRequest<Holiday>('/calendar/holidays', {
        method: 'POST',
        body: withDay(body),
        requiredPermission: 'calendar.create',
    })
export interface HolidaySuggestion extends Omit<Holiday, 'id'> {
    exists: boolean
}
export const suggestHolidays = (y: number) =>
    apiRequest<{items: HolidaySuggestion[]}>(`/calendar/holidays/suggestions?year=${y}`, {
        requiredPermission: 'calendar.list',
    })
export const updateHoliday = (id: string, body: Omit<Holiday, 'id'>) =>
    apiRequest<Holiday>(`/calendar/holidays/${encodeURIComponent(id)}`, {
        method: 'PUT',
        body: withDay(body),
        requiredPermission: 'calendar.update',
    })
export const deleteHoliday = (id: string) =>
    apiRequest(`/calendar/holidays/${encodeURIComponent(id)}`, {
        method: 'DELETE',
        requiredPermission: 'calendar.delete',
    })
export const getMonth = (y: number, m: number) =>
    apiRequest<Month>(`/calendar/months/${y}/${m}`, {requiredPermission: 'calendar.read'})
export const setNormDays = (y: number, m: number, n: number) =>
    apiRequest<Month>(`/calendar/months/${y}/${m}`, {
        method: 'PUT',
        body: {norm_days: n},
        requiredPermission: 'calendar.update',
    })
export const monthAction = (y: number, m: number, a: 'recompute' | 'publish' | 'lock' | 'reopen') =>
    apiRequest<Month>(`/calendar/months/${y}/${m}/${a}`, {
        method: 'POST',
        requiredPermission: a === 'recompute' ? 'calendar.update' : 'calendar.publish',
    })
