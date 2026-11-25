import {apiRequest} from '@/lib/api'
import type {Permission} from '@/features/identity/permissions'

export interface User {
    id: string
    email: string
    active: boolean
    management_protected: boolean
    created_at: string
    updated_at: string
}
export interface Role {
    id: string
    name: string
    description: string
    is_system: boolean
    permissions: string[]
    created_at: string
    updated_at: string
}
export interface UserPage {
    items: User[]
    pagination: {page: number; per_page: number; total: number; total_pages: number}
}
export interface UserQuery {
    q: string
    active: string
    page: number
}
const path = (id: string) => `/users/${encodeURIComponent(id)}`
export function listUsers(query: UserQuery, signal: AbortSignal) {
    const params = new URLSearchParams({page: String(query.page), per_page: '20'})
    if (query.q.trim()) params.set('q', query.q.trim())
    if (query.active) params.set('active', query.active)
    return apiRequest<UserPage>(`/users?${params}`, {signal, requiredPermission: 'users.read'})
}
export const getUser = (id: string, signal: AbortSignal) =>
    apiRequest<User>(path(id), {signal, requiredPermission: 'users.read'})
export const createUser = (email: string, password: string) =>
    apiRequest<User>('/users', {method: 'POST', body: {email, password}, requiredPermission: 'users.manage'})
export function patchUser(
    id: string,
    body: {email?: string; active?: boolean},
    can: (p: Permission) => boolean,
) {
    if (body.email !== undefined && !can('users.credentials.manage')) throw new Error('Permission denied')
    if (body.active !== undefined && !can('users.manage')) throw new Error('Permission denied')
    return apiRequest<User>(path(id), {
        method: 'PATCH',
        body,
        requiredPermission: body.email !== undefined ? 'users.credentials.manage' : 'users.manage',
    })
}
export const resetPassword = (id: string, password: string) =>
    apiRequest(`${path(id)}/password`, {
        method: 'PUT',
        body: {password},
        requiredPermission: 'users.credentials.manage',
    })
export const revokeSessions = (id: string) =>
    apiRequest(`${path(id)}/sessions`, {
        method: 'DELETE',
        expectedStatus: 204,
        requiredPermission: 'users.credentials.manage',
    })
export const getAssignments = (id: string, signal: AbortSignal) =>
    apiRequest<Role[]>(`${path(id)}/roles`, {signal, requiredPermission: 'users.roles.read'})
export const getRoles = (signal: AbortSignal) =>
    apiRequest<Role[]>('/roles', {signal, requiredPermission: 'roles.read'})
export const replaceRoles = (id: string, roles: string[]) =>
    apiRequest<Role[]>(`${path(id)}/roles`, {
        method: 'PUT',
        body: {roles},
        requiredPermission: 'users.roles.manage',
    })
export function validPassword(password: string) {
    return [...password].length >= 15 && new TextEncoder().encode(password).length <= 128
}
