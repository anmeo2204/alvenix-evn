import type {Permission} from './permissions'
import {apiRequest} from '@/lib/api'

export interface IdentityUser {
    id: string
    email: string
    display_name?: string
}

/** Login is provisional; `/auth/me` must also return a validated catalog permissions array. */
export interface Session {
    user: IdentityUser
    permissions?: Permission[]
    /** From `/auth/me`: only developer may grant the protected administration permissions. */
    is_developer?: boolean
    csrf_token: string
}

export function login(email: string, password: string, signal?: AbortSignal): Promise<Session> {
    return apiRequest<Session>('/auth/login', {method: 'POST', body: {email, password}, signal})
}

export function me(signal?: AbortSignal): Promise<Session> {
    return apiRequest<Session>('/auth/me', {signal})
}

/** Identity supplies the current wire token after preceding serialized cookie transitions. */
export function logout(csrfToken: string): Promise<void> {
    return apiRequest<void>('/auth/logout', {method: 'POST', identityTransition: {csrfToken}})
}

/** Signed-in user changes their own password; the server ends their other sessions. */
export const changePassword = (currentPassword: string, newPassword: string) =>
    apiRequest<void>('/auth/password', {
        method: 'POST',
        body: {current_password: currentPassword, new_password: newPassword},
    })

/** Sets the signed-in user's own display name (empty clears it). */
export const updateProfile = (displayName: string) =>
    apiRequest<{user: IdentityUser}>('/auth/me', {method: 'PATCH', body: {display_name: displayName}})
