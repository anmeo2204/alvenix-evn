import {MemoryRouter} from 'react-router-dom'
import {StrictMode, useEffect} from 'react'
import {act, render, screen, waitFor} from '@testing-library/react'
import {describe, expect, it, vi} from 'vitest'
import {Home} from 'lucide-react'
import {LayoutProvider} from '@/context/LayoutContext'
import {apiDownload, apiRequest, apiUpload} from '@/lib/api'
import {AuthProvider} from './AuthProvider'
import {useAuth} from './useAuth'
import type {AuthContextValue} from './AuthContext'
import {PermissionGate, RequirePermission} from './PermissionGate'
import {filterMenu} from './usePermissionMenu'
import {safeRedirectPath} from './redirect'

let auth: AuthContextValue
const effect = vi.fn()
function Child() {
    useEffect(() => {
        effect()
    }, [])
    return <p>Secret</p>
}
function Probe() {
    auth = useAuth()
    return (
        <>
            <p>{auth.user ? 'Known Home' : 'Guest'}</p>
            <RequirePermission requiredPermission="categories.read">
                <Child />
            </RequirePermission>
            <PermissionGate requiredPermission="categories.manage">
                <button>Manage</button>
            </PermissionGate>
        </>
    )
}
function mount(strict = false) {
    const content = (
        <LayoutProvider>
            <AuthProvider>
                <MemoryRouter>
                    <Probe />
                </MemoryRouter>
            </AuthProvider>
        </LayoutProvider>
    )
    return render(strict ? <StrictMode>{content}</StrictMode> : content)
}
function deferred() {
    let resolve!: (value: Response) => void
    let reject!: (error: unknown) => void
    const promise = new Promise<Response>((done, fail) => {
        resolve = done
        reject = fail
    })
    return {promise, resolve, reject}
}
const snapshot = (permissions: unknown = ['categories.read', 'categories.manage'], token = 'csrf') =>
    new Response(
        JSON.stringify({data: {user: {id: '1', email: 'a@example.test'}, csrf_token: token, permissions}}),
    )
const failure = (status: number, message = 'Forbidden') =>
    new Response(JSON.stringify({error: {code: 'FORBIDDEN', message}}), {status})
const ready = () => waitFor(() => expect(auth.permissionsVerified).toBe(true))

describe('authoritative snapshots and gates', () => {
    it.each([undefined, null, {}, ['unknown.permission']])(
        'rejects malformed permissions %j',
        async (value) => {
            vi.stubGlobal(
                'fetch',
                vi.fn().mockImplementation(
                    () =>
                        new Response(
                            JSON.stringify({
                                data: {
                                    user: {id: '1', email: 'a'},
                                    csrf_token: 'csrf',
                                    permissions: value,
                                },
                            }),
                        ),
                ),
            )
            mount()
            await waitFor(() => expect(auth.status).toBe('error'))
            expect(auth.permissionsVerified).toBe(false)
            expect(screen.queryByText('Secret')).toBeNull()
        },
    )
    it('allows known Home with [] and prunes nested empty menu ancestors', async () => {
        vi.stubGlobal(
            'fetch',
            vi.fn().mockImplementation(() => snapshot([])),
        )
        mount()
        await ready()
        expect(screen.getByText('Known Home')).toBeTruthy()
        expect(screen.queryByText('Secret')).toBeNull()
        const filtered = filterMenu(
            [
                {
                    key: 's',
                    heading: 'Section',
                    icon: Home,
                    items: [
                        {
                            key: 'parent',
                            label: 'Parent',
                            children: [
                                {
                                    key: 'nested',
                                    label: 'Nested',
                                    children: [
                                        {
                                            key: 'secret',
                                            label: 'Secret',
                                            requiredPermission: 'categories.read',
                                        },
                                    ],
                                },
                            ],
                        },
                        {key: 'home', label: 'Home', to: '/'},
                    ],
                },
            ],
            () => false,
        )
        expect(filtered[0].items.map((i) => i.key)).toEqual(['home'])
        expect(safeRedirectPath('//evil.test')).toBe('/')
        expect(safeRedirectPath('/allowed?x=1')).toBe('/allowed?x=1')
    })
    it('shares explicit refresh, blocks mounts on trust loss, reflects revoke and grant', async () => {
        const fetch = vi.fn().mockImplementation(() => snapshot())
        vi.stubGlobal('fetch', fetch)
        mount()
        await ready()
        const pending = deferred()
        fetch.mockReturnValueOnce(pending.promise)
        let first!: Promise<void>
        let second!: Promise<void>
        act(() => {
            first = auth.refresh()
            second = auth.refresh()
        })
        expect(first).toBe(second)
        expect(screen.getByText('Secret').closest('[hidden][inert]')).toBeTruthy()
        expect(screen.queryByText('Manage')).toBeNull()
        await act(async () => {
            pending.resolve(snapshot([]))
            await first
        })
        expect(fetch).toHaveBeenCalledTimes(2)
        expect(screen.queryByText('Secret')).toBeNull()
        await act(async () => {
            await auth.refresh()
        })
        expect(screen.getByText('Secret')).toBeTruthy()
    })
    it('does not mount forbidden children or run their effects', async () => {
        effect.mockClear()
        vi.stubGlobal(
            'fetch',
            vi.fn().mockImplementation(() => snapshot([])),
        )
        mount()
        await ready()
        expect(effect).not.toHaveBeenCalled()
        expect(screen.getByRole('alert').textContent).toContain('do not have permission')
    })
    it.each([503, 0, 200])('keeps known identity and CSRF after refresh failure %s', async (status) => {
        const fetch = vi.fn().mockImplementation(() => snapshot())
        vi.stubGlobal('fetch', fetch)
        mount()
        await ready()
        if (status === 0) fetch.mockRejectedValueOnce(new TypeError('offline'))
        else fetch.mockResolvedValueOnce(status === 200 ? snapshot(null) : failure(status))
        await act(async () => {
            await auth.refresh()
        })
        expect(auth.user?.id).toBe('1')
        expect(auth.csrfToken).toBe('csrf')
        expect(auth.permissionsVerified).toBe(false)
        expect(auth.error).toBeTruthy()
        expect(screen.getByText('Known Home')).toBeTruthy()
        expect(screen.getByText('Secret').closest('[hidden][inert]')).toBeTruthy()
        expect(fetch).toHaveBeenCalledTimes(2)
        await act(async () => {
            await auth.refresh()
        })
        await ready()
    })
})

describe('transport observation without replay', () => {
    it.each(['CSRF validation failed', 'Origin not allowed', 'Custom policy', 'Forbidden'])(
        'classifies %s with explicit context',
        async (message) => {
            const fetch = vi.fn().mockImplementation(() => snapshot())
            vi.stubGlobal('fetch', fetch)
            mount()
            await ready()
            fetch.mockResolvedValueOnce(failure(403, message))
            await act(async () => {
                await expect(
                    apiRequest('/categories', {requiredPermission: 'categories.read'}),
                ).rejects.toMatchObject({status: 403, message})
            })
            expect(fetch).toHaveBeenCalledTimes(message === 'Forbidden' ? 3 : 2)
        },
    )
    it('does not refresh generic 403 without permission context, or failed me', async () => {
        const fetch = vi.fn().mockImplementation(() => snapshot())
        vi.stubGlobal('fetch', fetch)
        mount()
        await ready()
        fetch.mockResolvedValueOnce(failure(403))
        await expect(apiRequest('/ordinary')).rejects.toMatchObject({status: 403})
        fetch.mockResolvedValueOnce(failure(403))
        await act(async () => {
            await auth.refresh()
        })
        expect(fetch).toHaveBeenCalledTimes(3)
        expect(auth.permissionsVerified).toBe(false)
    })
    it('bounds late 403 waves across all modes and never retries mutations', async () => {
        const fetch = vi.fn().mockImplementation(() => snapshot())
        vi.stubGlobal('fetch', fetch)
        mount()
        await ready()
        const requests = [deferred(), deferred(), deferred()]
        requests.forEach((r) => fetch.mockReturnValueOnce(r.promise))
        const options = {method: 'POST', requiredPermission: 'categories.manage' as const}
        const calls = [
            apiRequest('/categories', options),
            apiUpload('/categories', new File(['x'], 'x'), options),
            apiDownload('/categories', options),
        ]
        const results = Promise.allSettled(calls)
        await act(async () => {
            requests[0].resolve(failure(403))
            await Promise.resolve()
        })
        await ready()
        await act(async () => {
            requests[1].resolve(failure(403))
            requests[2].resolve(failure(403))
            await results
        })
        expect(fetch).toHaveBeenCalledTimes(5)
        expect(fetch.mock.calls.filter(([path]) => path === '/api/v1/categories')).toHaveLength(3)
    })
    it('current 401 clears authority and memory token', async () => {
        const fetch = vi.fn().mockImplementation(() => snapshot())
        vi.stubGlobal('fetch', fetch)
        mount()
        await ready()
        fetch.mockResolvedValueOnce(failure(401))
        await act(async () => {
            await expect(apiRequest('/ordinary')).rejects.toMatchObject({status: 401})
        })
        expect(auth.status).toBe('unauthenticated')
        expect(auth.csrfToken).toBeNull()
        fetch.mockResolvedValueOnce(new Response(null, {status: 204}))
        await apiRequest('/ordinary', {method: 'POST'})
        expect(fetch.mock.lastCall?.[1].headers.has('X-CSRF-Token')).toBe(false)
    })
})

it.each([200, 401, 403, 503, 0])(
    'ignores old ordinary response %s after logout/new login',
    async (status) => {
        const fetch = vi.fn().mockImplementation(() => snapshot())
        vi.stubGlobal('fetch', fetch)
        mount()
        await ready()
        const old = deferred()
        fetch.mockReturnValueOnce(old.promise)
        const request = apiRequest('/categories', {requiredPermission: 'categories.read'}).catch(() => {})
        fetch.mockResolvedValueOnce(new Response(null, {status: 204}))
        await act(async () => {
            await auth.logout()
            await auth.login('new@example.test', 'password')
        })
        const count = fetch.mock.calls.length
        await act(async () => {
            if (status === 0) old.reject(new TypeError('offline'))
            else old.resolve(status === 200 ? snapshot([], 'old') : failure(status))
            await request
        })
        expect(auth.permissionsVerified).toBe(true)
        expect(auth.csrfToken).toBe('csrf')
        expect(fetch).toHaveBeenCalledTimes(count)
    },
)

it('serializes login/logout HTTP and uses queued login CSRF without publishing obsolete login', async () => {
    const fetch = vi.fn().mockResolvedValueOnce(failure(401))
    vi.stubGlobal('fetch', fetch)
    mount()
    await waitFor(() => expect(auth.status).toBe('unauthenticated'))
    const login = deferred()
    fetch.mockReturnValueOnce(login.promise).mockResolvedValueOnce(new Response(null, {status: 204}))
    let first!: Promise<void>
    let second!: Promise<void>
    act(() => {
        first = auth.login('a@example.test', 'password')
        second = auth.logout()
    })
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2))
    await act(async () => {
        login.resolve(snapshot([], 'queued-token'))
        await Promise.allSettled([first, second])
    })
    expect(fetch).toHaveBeenCalledTimes(3)
    expect(fetch.mock.calls[2][1].headers.get('X-CSRF-Token')).toBe('queued-token')
    expect(auth.status).toBe('unauthenticated')
})

it('fences StrictMode obsolete flight cleanup and unmount completions', async () => {
    const old = deferred()
    const newer = deferred()
    const fetch = vi.fn().mockReturnValueOnce(old.promise).mockReturnValueOnce(newer.promise)
    vi.stubGlobal('fetch', fetch)
    const view = mount(true)
    await act(async () => {
        old.resolve(snapshot([], 'old'))
        await Promise.resolve()
    })
    let shared!: Promise<void>
    act(() => {
        shared = auth.refresh()
    })
    expect(fetch).toHaveBeenCalledTimes(2)
    view.unmount()
    await act(async () => {
        newer.resolve(snapshot([], 'obsolete'))
        await shared
    })
    fetch.mockResolvedValueOnce(new Response(null, {status: 204}))
    await apiRequest('/ordinary', {method: 'POST'})
    expect(fetch.mock.lastCall?.[1].headers.has('X-CSRF-Token')).toBe(false)
})

it('shares bootstrap flight with simultaneous retry and explicit refresh', async () => {
    const pending = deferred()
    const fetch = vi.fn().mockReturnValueOnce(pending.promise)
    vi.stubGlobal('fetch', fetch)
    mount()
    let shared!: Promise<void>
    act(() => {
        auth.retry()
        shared = auth.refresh()
        auth.retry()
    })
    expect(fetch).toHaveBeenCalledTimes(1)
    await act(async () => {
        pending.resolve(snapshot([]))
        await shared
    })
    expect(auth.permissionsVerified).toBe(true)
})

it('login is provisional until the shared follow-up me snapshot validates', async () => {
    const pending = deferred()
    const fetch = vi
        .fn()
        .mockResolvedValueOnce(failure(401))
        .mockResolvedValueOnce(snapshot())
        .mockReturnValueOnce(pending.promise)
    vi.stubGlobal('fetch', fetch)
    mount()
    await waitFor(() => expect(auth.status).toBe('unauthenticated'))
    let login!: Promise<void>
    act(() => {
        login = auth.login('a@example.test', 'password')
    })
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(3))
    expect(auth.user?.id).toBe('1')
    expect(auth.permissionsVerified).toBe(false)
    expect(screen.queryByText('Secret')).toBeNull()
    let shared!: Promise<void>
    act(() => {
        shared = auth.refresh()
        auth.retry()
    })
    expect(fetch).toHaveBeenCalledTimes(3)
    await act(async () => {
        pending.resolve(snapshot([]))
        await Promise.all([login, shared])
    })
    expect(auth.permissionsVerified).toBe(true)
    expect(screen.queryByText('Secret')).toBeNull()
})

it.each([200, 401, 403, 503, 0])(
    'old me %s cannot overwrite new login or clear its token',
    async (status) => {
        const old = deferred()
        const fetch = vi
            .fn()
            .mockReturnValueOnce(old.promise)
            .mockImplementation(() => snapshot(['categories.read'], 'new'))
        vi.stubGlobal('fetch', fetch)
        mount()
        await act(async () => {
            await auth.login('a@example.test', 'password')
        })
        await act(async () => {
            if (status === 0) old.reject(new TypeError('offline'))
            else old.resolve(status === 200 ? snapshot([], 'old') : failure(status))
            await Promise.resolve()
        })
        expect(auth.csrfToken).toBe('new')
        expect(auth.permissionsVerified).toBe(true)
        expect(auth.permissions).toEqual(['categories.read'])
    },
)

it('queued newer login waits for old logout HTTP and old logout cannot clear the new snapshot', async () => {
    const fetch = vi.fn().mockImplementation(() => snapshot())
    vi.stubGlobal('fetch', fetch)
    mount()
    await ready()
    const pending = deferred()
    fetch.mockReturnValueOnce(pending.promise)
    let logout!: Promise<void>
    let login!: Promise<void>
    act(() => {
        logout = auth.logout()
        login = auth.login('new@example.test', 'password')
    })
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2))
    await act(async () => {
        pending.resolve(new Response(null, {status: 204}))
        await Promise.allSettled([logout, login])
    })
    expect(fetch.mock.calls.map(([path]) => path)).toEqual([
        '/api/v1/auth/me',
        '/api/v1/auth/logout',
        '/api/v1/auth/login',
        '/api/v1/auth/me',
    ])
    expect(auth.permissionsVerified).toBe(true)
    expect(auth.csrfToken).toBe('csrf')
})

it('keeps known identity/logout CSRF on failed refresh while blocking protected transport', async () => {
    const fetch = vi.fn().mockImplementation(() => snapshot())
    vi.stubGlobal('fetch', fetch)
    mount()
    await ready()
    fetch.mockRejectedValueOnce(new TypeError('offline'))
    await act(async () => {
        await auth.refresh()
    })
    await expect(apiRequest('/categories', {requiredPermission: 'categories.read'})).rejects.toMatchObject({
        code: 'PERMISSION_UNVERIFIED',
    })
    expect(fetch).toHaveBeenCalledTimes(2)
    fetch.mockResolvedValueOnce(new Response(null, {status: 204}))
    await act(async () => {
        await auth.logout()
    })
    expect(fetch.mock.calls[2][1].headers.get('X-CSRF-Token')).toBe('csrf')
    expect(auth.status).toBe('unauthenticated')
})

it('failed permission refresh is not retried by an overlapping or late 403 wave', async () => {
    const fetch = vi.fn().mockImplementation(() => snapshot())
    vi.stubGlobal('fetch', fetch)
    mount()
    await ready()
    const first = deferred()
    const late = deferred()
    fetch
        .mockReturnValueOnce(first.promise)
        .mockReturnValueOnce(late.promise)
        .mockResolvedValueOnce(failure(503))
    const calls = [
        apiRequest('/categories', {requiredPermission: 'categories.read'}),
        apiRequest('/categories', {requiredPermission: 'categories.read'}),
    ]
    const result = Promise.allSettled(calls)
    await act(async () => {
        first.resolve(failure(403))
        await Promise.resolve()
    })
    await waitFor(() => expect(auth.error?.status).toBe(503))
    await act(async () => {
        late.resolve(failure(403))
        await result
    })
    expect(fetch).toHaveBeenCalledTimes(4)
    expect(auth.permissionsVerified).toBe(false)
})

it.each(['login', 'logout'] as const)(
    'obsolete %s failures never change a queued newer login',
    async (kind) => {
        const fetch = vi.fn().mockImplementation(() => snapshot(['categories.read'], 'new'))
        vi.stubGlobal('fetch', fetch)
        mount()
        await ready()
        const old = deferred()
        fetch.mockReturnValueOnce(old.promise)
        let first!: Promise<void>
        let newer!: Promise<void>
        act(() => {
            first = kind === 'login' ? auth.login('old@example.test', 'wrong') : auth.logout()
            newer = auth.login('new@example.test', 'password')
        })
        await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2))
        await act(async () => {
            const results = Promise.allSettled([first, newer])
            old.reject(new TypeError('offline'))
            const [obsolete, current] = await results
            expect(obsolete.status).toBe('rejected')
            expect(current.status).toBe('fulfilled')
        })
        expect(auth.csrfToken).toBe('new')
        expect(auth.error).toBeNull()
        expect(auth.permissionsVerified).toBe(true)
    },
)
