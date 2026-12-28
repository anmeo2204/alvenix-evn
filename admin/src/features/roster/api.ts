import {apiRequest, apiUpload} from '@/lib/api'

export interface Assignment {
    id: string
    employee_id: string
    shift_code: string
    date: string
}
export interface OffDay {
    id: string
    employee_id: string
    kind: string
    note: string
    date: string
}
export interface ShiftType {
    code: string
    name: string
    comp_hours: number
    counts_as_shift: boolean
}
export interface Violation {
    code: string
    date: string
    employee_id: string
    message: string
}
export interface RosterMonth {
    assignments: Assignment[]
    off_days: OffDay[]
    shift_types: ShiftType[]
    status: 'draft' | 'published' | 'locked'
    norm_days: number
}
export interface Validation {
    violations: Violation[]
    warnings: Violation[]
}
export interface Swap {
    id: string
    assignment_id: string
    to_employee_id: string
    reason: string
    status: string
    requested_by: string
    decided_by: string | null
    decided_at: string | null
    created_at: string
    from_employee_id: string
    work_date: string
    shift_code: string
}
// The API binds JSON dates as RFC 3339; query strings (DELETE) take plain YYYY-MM-DD.
const rfc3339 = (date: string) => `${date}T00:00:00Z`
const base = (y: number, m: number) => `/roster/months/${y}/${m}`
export const getRosterMonth = (y: number, m: number) =>
    apiRequest<RosterMonth>(base(y, m), {requiredPermission: 'roster.read'})
export const validateRoster = (y: number, m: number) =>
    apiRequest<Validation>(`${base(y, m)}/validate`, {requiredPermission: 'roster.read'})
export const setAssignment = (date: string, employee_id: string, shift_code: string) =>
    apiRequest('/roster/assignments', {
        method: 'PUT',
        body: {date: rfc3339(date), employee_id, shift_code},
        requiredPermission: 'roster.update',
    })
export const clearAssignment = (date: string, employee_id: string) =>
    apiRequest(`/roster/assignments?date=${date}&employee_id=${encodeURIComponent(employee_id)}`, {
        method: 'DELETE',
        requiredPermission: 'roster.update',
    })
export const addOffDay = (body: {employee_id: string; date: string; kind: string; note: string}) =>
    apiRequest('/roster/off-days', {
        method: 'POST',
        body: {...body, date: rfc3339(body.date)},
        requiredPermission: 'roster.update',
    })
export const removeOffDay = (date: string, employee_id: string) =>
    apiRequest(`/roster/off-days?date=${date}&employee_id=${encodeURIComponent(employee_id)}`, {
        method: 'DELETE',
        requiredPermission: 'roster.update',
    })
export const listSwaps = (year: number, month: number, status: string) =>
    apiRequest<{items: Swap[]}>(
        `/roster/swaps?year=${year}&month=${month}&status=${encodeURIComponent(status)}`,
        {requiredPermission: 'roster.read'},
    )
export const requestSwap = (assignment_id: string, to_employee_id: string, reason: string) =>
    apiRequest<Swap>('/roster/swaps', {
        method: 'POST',
        body: {assignment_id, to_employee_id, reason},
        requiredPermission: 'roster.swap',
    })
export const decideSwap = (id: string, action: 'approve' | 'reject' | 'cancel') =>
    apiRequest(`/roster/swaps/${encodeURIComponent(id)}/${action}`, {
        method: 'POST',
        requiredPermission: action === 'cancel' ? 'roster.swap' : 'roster.approve',
    })
export interface ImportResult {
    shifts: number
    hc: number
    shortages: {employee: string; missing: number}[]
    /** Sheet read from an uploaded workbook (file import only). */
    sheet?: string
}
export const importSchedule = (y: number, m: number, file: File, sheet?: string) =>
    apiUpload<ImportResult>(
        `${base(y, m)}/import${sheet ? `?sheet=${encodeURIComponent(sheet)}` : ''}`,
        file,
        {requiredPermission: 'roster.update'},
    )
/** Sheets of a workbook; `suggested` is the sheet named for (or dated in) the month, or "". */
export const listImportSheets = (y: number, m: number, file: File) =>
    apiUpload<{sheets: string[]; suggested: string}>(`${base(y, m)}/import/sheets`, file, {
        requiredPermission: 'roster.update',
    })
export const importScheduleText = (y: number, m: number, text: string) =>
    apiRequest<ImportResult>(`${base(y, m)}/import-text`, {
        method: 'POST',
        body: {text},
        requiredPermission: 'roster.update',
    })
/** Removes every shift and HC of a draft month; off days, holidays and norm days stay. */
export const resetMonth = (y: number, m: number) =>
    apiRequest(`${base(y, m)}/assignments`, {method: 'DELETE', requiredPermission: 'roster.update'})
