import {useCallback, useEffect, useMemo, useRef, useState, type ReactNode} from 'react'
import {ApiError, isAbortError, setCsrfToken} from '@/lib/api'
import * as identityApi from './api'
import {AuthContext, type AuthContextValue, type AuthStatus} from './AuthContext'

interface AuthState {
    status: AuthStatus
    user: identityApi.IdentityUser | null
    csrfToken: string | null
    error: ApiError | null
}

const LOADING: AuthState = {status: 'loading', user: null, csrfToken: null, error: null}
const UNAUTHENTICATED: AuthState = {status: 'unauthenticated', user: null, csrfToken: null, error: null}

function authenticated(session: identityApi.Session): AuthState {
    return {status: 'authenticated', user: session.user, csrfToken: session.csrf_token, error: null}
}

/**
 * Holds the session in React memory only. The server cookie is the credential; on every page load
 * `/auth/me` restores the user and CSRF token.
 */
export function AuthProvider({children}: {children: ReactNode}) {
    const [state, setState] = useState<AuthState>(LOADING)
    const [attempt, setAttempt] = useState(0)

    const meController = useRef<AbortController | null>(null)

    useEffect(() => {
        const controller = new AbortController()
        meController.current = controller
        identityApi
            .me(controller.signal)
            .then((session) => {
                if (controller.signal.aborted) return
                setCsrfToken(session.csrf_token)
                setState(authenticated(session))
            })
            .catch((error: unknown) => {
                // Aborted (unmount / StrictMode re-run / retry): not a verdict on the session.
                if (controller.signal.aborted || isAbortError(error)) return
                if (error instanceof ApiError && error.status === 401) {
                    setCsrfToken(null)
                    setState(UNAUTHENTICATED)
                    return
                }
                const apiError =
                    error instanceof ApiError
                        ? error
                        : new ApiError({status: 0, code: 'NETWORK_ERROR', message: 'Network error'})
                setState({status: 'error', user: null, csrfToken: null, error: apiError})
            })
        return () => controller.abort()
    }, [attempt])

    const login = useCallback(async (email: string, password: string, signal?: AbortSignal) => {
        const session = await identityApi.login(email, password, signal)
        if (signal?.aborted) return
        meController.current?.abort()
        setCsrfToken(session.csrf_token)
        setState(authenticated(session))
    }, [])

    const csrfToken = state.csrfToken
    const logout = useCallback(async () => {
        try {
            await identityApi.logout(csrfToken ?? '')
        } catch (error) {
            // 401 means the session is already gone on the server.
            if (!(error instanceof ApiError && error.status === 401)) throw error
        }
        meController.current?.abort()
        setCsrfToken(null)
        setState(UNAUTHENTICATED)
    }, [csrfToken])

    const retry = useCallback(() => {
        setState(LOADING)
        setAttempt((n) => n + 1)
    }, [])

    const value = useMemo<AuthContextValue>(
        () => ({...state, login, logout, retry}),
        [state, login, logout, retry],
    )
    return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
