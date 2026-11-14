import {createContext} from 'react'
import type {ApiError} from '@/lib/api'
import type {IdentityUser} from './api'

export type AuthStatus = 'loading' | 'authenticated' | 'unauthenticated' | 'error'

export interface AuthContextValue {
    status: AuthStatus
    user: IdentityUser | null
    /** Held in memory only; sent as `X-CSRF-Token` on mutations. */
    csrfToken: string | null
    /** Set when `status` is `error`: the `/auth/me` check failed on the network or with a 5xx. */
    error: ApiError | null
    /** Rejects with the `ApiError` (or the abort error) and leaves the state untouched on failure. */
    login: (email: string, password: string, signal?: AbortSignal) => Promise<void>
    /** Clears the session on 204 or 401. Rejects on any other failure and keeps the session. */
    logout: () => Promise<void>
    /** Re-runs the `/auth/me` check after an `error` status. */
    retry: () => void
}

export const AuthContext = createContext<AuthContextValue | null>(null)
