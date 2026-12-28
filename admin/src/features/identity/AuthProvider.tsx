import {useCallback, useEffect, useMemo, useRef, useState, type ReactNode} from 'react'
import {ApiError, classifyForbidden, observeIdentity, setCsrfToken} from '@/lib/api'
import * as identityApi from './api'
import {AuthContext, type AuthContextValue, type AuthStatus} from './AuthContext'
import {hasPermission, isPermission, type Permission} from './permissions'

interface AuthState {
    status: AuthStatus
    user: identityApi.IdentityUser | null
    csrfToken: string | null
    error: ApiError | null
    permissions: Permission[]
    isDeveloper: boolean
    permissionsVerified: boolean
    transitioning: boolean
}
const GUEST: AuthState = {
    status: 'unauthenticated',
    user: null,
    csrfToken: null,
    error: null,
    permissions: [],
    isDeveloper: false,
    permissionsVerified: false,
    transitioning: false,
}
const invalid = () =>
    new ApiError({status: 200, code: 'INVALID_RESPONSE', message: 'Invalid session snapshot'})
function validate(session: identityApi.Session, snapshot: boolean) {
    if (
        !session ||
        typeof session.user?.id !== 'string' ||
        !session.user.id ||
        typeof session.user.email !== 'string' ||
        !session.user.email ||
        typeof session.csrf_token !== 'string' ||
        !session.csrf_token ||
        (snapshot && (!Array.isArray(session.permissions) || !session.permissions.every(isPermission)))
    )
        throw invalid()
}
function asError(error: unknown) {
    return error instanceof ApiError
        ? error
        : new ApiError({status: 0, code: 'NETWORK_ERROR', message: 'Network error'})
}

/** Session authority is memory-only. A single flight belongs to one mounted generation. */
export function AuthProvider({children}: {children: ReactNode}) {
    const [state, setState] = useState<AuthState>({...GUEST, status: 'loading'})
    const current = useRef(state)
    const mounted = useRef(false)
    const generation = useRef(0)
    const revision = useRef(0)
    const transitionSequence = useRef(0)
    const flight = useRef<{generation: number; promise: Promise<void>; controller: AbortController} | null>(
        null,
    )
    const queue = useRef<Promise<void>>(Promise.resolve())
    // Cookie transitions are serialized even when their UI generation has become obsolete.
    const wireToken = useRef<string | null>(null)
    const publish = useCallback((next: AuthState) => {
        if (!mounted.current) return
        current.current = next
        setCsrfToken(next.csrfToken)
        setState(next)
    }, [])
    const clear = useCallback(() => {
        generation.current++
        revision.current++
        wireToken.current = null
        publish({...GUEST})
    }, [publish])
    const refresh = useCallback((): Promise<void> => {
        const gen = generation.current
        if (!mounted.current || current.current.transitioning) return Promise.resolve()
        if (flight.current?.generation === gen) return flight.current.promise
        revision.current++
        publish({
            ...current.current,
            permissionsVerified: false,
            error: null,
            status: current.current.user ? 'authenticated' : 'loading',
        })
        const controller = new AbortController()
        const entry = {generation: gen, controller, promise: Promise.resolve()}
        flight.current = entry
        entry.promise = identityApi
            .me(controller.signal)
            .then((session) => {
                if (!mounted.current || generation.current !== gen) return
                validate(session, true)
                wireToken.current = session.csrf_token
                publish({
                    ...GUEST,
                    status: 'authenticated',
                    user: session.user,
                    csrfToken: session.csrf_token,
                    permissions: session.permissions!,
                    isDeveloper: session.is_developer === true,
                    permissionsVerified: true,
                })
            })
            .catch((error: unknown) => {
                if (!mounted.current || generation.current !== gen) return
                if (error instanceof ApiError && error.status === 401) {
                    clear()
                    return
                }
                publish({
                    ...current.current,
                    permissionsVerified: false,
                    error: asError(error),
                    status: current.current.user ? 'authenticated' : 'error',
                })
            })
            .finally(() => {
                if (flight.current === entry) flight.current = null
            })
        return entry.promise
    }, [clear, publish])

    useEffect(() => {
        mounted.current = true
        const cleanup = observeIdentity({
            capture: (required, path) => {
                if (current.current.transitioning && !['/auth/login', '/auth/logout'].includes(path)) {
                    throw new ApiError({
                        status: 0,
                        code: 'SESSION_TRANSITION',
                        message: 'Session transition in progress',
                    })
                }
                if (
                    required &&
                    (current.current.transitioning ||
                        !hasPermission(
                            current.current.permissionsVerified,
                            current.current.permissions,
                            required,
                        ))
                ) {
                    throw new ApiError({
                        status: 0,
                        code: 'PERMISSION_UNVERIFIED',
                        message: 'Permission is not verified',
                    })
                }
                return {generation: generation.current, revision: revision.current}
            },
            error: (stamp, path, required, error) => {
                if (
                    !mounted.current ||
                    stamp.generation !== generation.current ||
                    path === '/auth/me' ||
                    path === '/auth/login' ||
                    path === '/auth/logout'
                )
                    return
                if (error.status === 401) {
                    clear()
                    return
                }
                if (
                    stamp.revision === revision.current &&
                    required &&
                    classifyForbidden(error) === 'permission'
                )
                    void refresh()
            },
        })
        void refresh()
        return () => {
            mounted.current = false
            transitionSequence.current++
            generation.current++
            flight.current?.controller.abort()
            flight.current = null
            if (cleanup()) setCsrfToken(null)
        }
    }, [clear, refresh])

    const transition = useCallback(
        (kind: 'login' | 'logout', email = '', password = '', signal?: AbortSignal) => {
            const sequence = ++transitionSequence.current
            const gen = ++generation.current
            revision.current++
            publish({...current.current, transitioning: true, permissionsVerified: false, error: null})
            const work = queue.current.then(async () => {
                // Never abort an in-flight cookie transition. Caller cancellation only prevents dispatch.
                let failure: unknown
                try {
                    if (signal?.aborted) throw new DOMException('Aborted', 'AbortError')
                    if (kind === 'login') {
                        const session = await identityApi.login(email, password)
                        validate(session, false)
                        wireToken.current = session.csrf_token
                        if (mounted.current && generation.current === gen) {
                            publish({
                                ...GUEST,
                                status: 'authenticated',
                                user: session.user,
                                csrfToken: session.csrf_token,
                                transitioning: true,
                            })
                        }
                    } else {
                        try {
                            await identityApi.logout(wireToken.current ?? '')
                        } catch (error) {
                            if (!(error instanceof ApiError && error.status === 401)) throw error
                        }
                        wireToken.current = null
                        if (mounted.current && generation.current === gen)
                            publish({...GUEST, transitioning: true})
                    }
                } catch (error) {
                    failure = error
                }
                if (mounted.current && generation.current === gen) {
                    publish({...current.current, csrfToken: wireToken.current, transitioning: false})
                    if (kind === 'login' || failure) await refresh()
                }
                if (!mounted.current || transitionSequence.current !== sequence)
                    throw new DOMException('Obsolete session transition', 'AbortError')
                if (failure) throw failure
            })
            queue.current = work.catch(() => {})
            return work
        },
        [publish, refresh],
    )
    const login = useCallback(
        (email: string, password: string, signal?: AbortSignal) =>
            transition('login', email, password, signal),
        [transition],
    )
    const logout = useCallback(() => transition('logout'), [transition])
    const retry = useCallback(() => {
        void refresh()
    }, [refresh])
    const captureSelfRevocation = useCallback(
        (userId: string) => {
            const gen = generation.current
            const owner = current.current.user?.id
            return () => {
                if (
                    mounted.current &&
                    !current.current.transitioning &&
                    gen === generation.current &&
                    owner === userId &&
                    current.current.user?.id === userId
                )
                    clear()
            }
        },
        [clear],
    )
    const value = useMemo<AuthContextValue>(
        () => ({...state, login, logout, retry, refresh, captureSelfRevocation}),
        [state, login, logout, retry, refresh, captureSelfRevocation],
    )
    return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
