import type {Permission} from './permissions'
import {createContext} from 'react'
import type {ApiError} from '@/lib/api'
import type {IdentityUser} from './api'

export type AuthStatus = 'loading' | 'authenticated' | 'unauthenticated' | 'error'

export interface AuthContextValue {
    permissions: Permission[]
    /** UI hint only; the server enforces who may grant what. */
    isDeveloper: boolean
    permissionsVerified: boolean
    transitioning: boolean
    refresh: () => Promise<void>
    /** Capture before self-revoke dispatch; stale callbacks cannot clear a newer login. */
    captureSelfRevocation: (userId: string) => () => void
    status: AuthStatus
    user: IdentityUser | null
    /** Held in memory only; sent as `X-CSRF-Token` on mutations. */
    csrfToken: string | null
    /** Initial or refresh snapshot failure; known identity remains distinct from permission trust. */
    error: ApiError | null
    /** Serializes cookie transitions; failures retain known identity and reverify permissions. */
    login: (email: string, password: string, signal?: AbortSignal) => Promise<void>
    /** Clears on 204/401; other failures retain known identity and reverify permissions. */
    logout: () => Promise<void>
    /** Shares the same `/auth/me` flight as bootstrap and explicit refresh. */
    retry: () => void
}

export const AuthContext = createContext<AuthContextValue | null>(null)
