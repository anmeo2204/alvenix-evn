import {apiDownload, apiRequest} from '@/lib/api'

export interface EmployeeStats {
    employee_id: string
    short_name: string
    full_name: string
    c11: number
    c22: number
    c33: number
    weekend_shifts: number
    shifts: number
    night_shifts: number
    hc_days: number
    comp_days: number
    comp_hours: number
    total_work: number
    norm_days: number
    diff: number
}
export interface YearEmployee {
    employee_id: string
    short_name: string
    full_name: string
    c11: number
    c22: number
    c33: number
    weekend_shifts: number
    shifts: number
}
export interface YearSummary {
    employees: YearEmployee[]
    months: YearEmployee[]
    total: YearEmployee
}
export const monthStats = (y: number, m: number) =>
    apiRequest<EmployeeStats[]>(`/rosterreport/months/${y}/${m}/stats`, {
        requiredPermission: 'rosterreport.read',
    })
export const yearSummary = (y: number) =>
    apiRequest<YearSummary>(`/rosterreport/years/${y}/summary`, {requiredPermission: 'rosterreport.read'})
export const exportMonth = (y: number, m: number) =>
    apiDownload(`/rosterreport/months/${y}/${m}/export`, {requiredPermission: 'rosterreport.export'})
