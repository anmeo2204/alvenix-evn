import type {Permission} from './permissions'
import {apiRequest} from '@/lib/api'

export interface IdentityUser {
    id: string
    email: string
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
