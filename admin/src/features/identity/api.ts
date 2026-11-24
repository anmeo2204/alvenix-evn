import {apiRequest} from '@/lib/api'

export interface IdentityUser {
    id: string
    email: string
}

/** What login and `/auth/me` return: the user plus the CSRF token for later mutations. */
export interface Session {
    user: IdentityUser
    csrf_token: string
}

export function login(email: string, password: string, signal?: AbortSignal): Promise<Session> {
    return apiRequest<Session>('/auth/login', {method: 'POST', body: {email, password}, signal})
}

export function me(signal?: AbortSignal): Promise<Session> {
    return apiRequest<Session>('/auth/me', {signal})
}

/** Resolves to nothing on 204. Legacy token argument is accepted; transport uses current memory at dispatch. */
export function logout(csrfToken: string): Promise<void> {
    return apiRequest<void>('/auth/logout', {method: 'POST', headers: {'X-CSRF-Token': csrfToken}})
}
