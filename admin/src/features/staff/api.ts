import {apiRequest} from '@/lib/api'

export interface Employee {
    id: string
    hr_code: string
    full_name: string
    short_name: string
    active: boolean
    user_id: string | null
}
export interface EmployeeQuery {
    q: string
    active: string
    page: number
}
export interface EmployeePage {
    items: Employee[]
    pagination: {page: number; per_page: number; total: number; total_pages: number}
}
export type EmployeeInput = Pick<Employee, 'hr_code' | 'full_name' | 'short_name'>
const path = (id: string) => `/staff/employees/${encodeURIComponent(id)}`
export function listEmployees(query: EmployeeQuery, signal: AbortSignal) {
    const params = new URLSearchParams({page: String(query.page), per_page: '20'})
    if (query.q.trim()) params.set('q', query.q.trim())
    if (query.active) params.set('active', query.active)
    return apiRequest<EmployeePage>(`/staff/employees?${params}`, {signal, requiredPermission: 'staff.list'})
}
export const getEmployee = (id: string, signal: AbortSignal) =>
    apiRequest<Employee>(path(id), {signal, requiredPermission: 'staff.read'})
export const createEmployee = (body: EmployeeInput) =>
    apiRequest<Employee>('/staff/employees', {
        method: 'POST',
        body,
        requiredPermission: 'staff.create',
    })
export const updateEmployee = (id: string, body: EmployeeInput) =>
    apiRequest<Employee>(path(id), {
        method: 'PUT',
        body,
        requiredPermission: 'staff.update',
    })
export const deactivateEmployee = (id: string) =>
    apiRequest(`${path(id)}/deactivate`, {method: 'POST', requiredPermission: 'staff.update'})
