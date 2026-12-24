import type {Role} from '@/features/users/api'
import {apiRequest} from '@/lib/api'
export {getRoles} from '@/features/users/api'
export type {Role} from '@/features/users/api'
export interface CatalogPermission {
    name: string
    description: string
}
export const getPermissions = (signal: AbortSignal) =>
    apiRequest<CatalogPermission[]>('/permissions', {signal, requiredPermission: 'roles.read'})
const path = (id: string) => `/roles/${encodeURIComponent(id)}`
export const createRole = (body: {name: string; description?: string}) =>
    apiRequest<Role>('/roles', {method: 'POST', body, requiredPermission: 'roles.manage'})
export const patchRole = (id: string, body: {name?: string; description?: string}) =>
    apiRequest<Role>(path(id), {method: 'PATCH', body, requiredPermission: 'roles.manage'})
export const deleteRole = (id: string) =>
    apiRequest(path(id), {method: 'DELETE', expectedStatus: 204, requiredPermission: 'roles.manage'})
export const replacePermissions = (id: string, permissions: string[]) =>
    apiRequest<Role>(`${path(id)}/permissions`, {
        method: 'PUT',
        body: {permissions},
        requiredPermission: 'roles.manage',
    })
export const protectedPermissions = [
    'roles.manage',
    'users.roles.manage',
    'users.manage',
    'users.credentials.manage',
]
export const readonlyRole = (role: Role) => role.is_system || role.name.trim().toLowerCase() === 'developer'

/** Groups permission keys by the resource before the first '.', keeping first-seen order. */
export function groupByResource<T>(items: T[], key: (item: T) => string) {
    const groups = new Map<string, T[]>()
    for (const item of items) {
        const resource = key(item).split('.')[0]
        groups.set(resource, [...(groups.get(resource) ?? []), item])
    }
    return [...groups]
}

export const rolePath = (id: string) => `/roles/${encodeURIComponent(id)}`
