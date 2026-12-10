import {act, fireEvent, render, screen, waitFor, within} from '@testing-library/react'
import {MemoryRouter, Routes, Route, useNavigate} from 'react-router-dom'
import {describe, expect, it, vi} from 'vitest'
import {LayoutProvider} from '@/context/LayoutContext'
import {AuthProvider} from '@/features/identity/AuthProvider'
import {useAuth} from '@/features/identity/useAuth'
import type {AuthContextValue} from '@/features/identity/AuthContext'
import {RequireAuth} from '@/features/identity/RequireAuth'
import {RequirePermission} from '@/features/identity/PermissionGate'
import type {Permission} from '@/features/identity/permissions'
import {appRoutes} from '@/routes'
import {apiRequest} from '@/lib/api'
import {patchUser, validPassword, type User, type Role} from './api'

const target: User = {
    id: 'target',
    email: 'target@example.test',
    active: true,
    management_protected: false,
    created_at: '2026-01-01',
    updated_at: '2026-01-01',
}
const role = (id: string, name = id): Role => ({
    id,
    name,
    description: '',
    permissions: [],
    is_system: false,
    created_at: '',
    updated_at: '',
})
const all: Permission[] = [
    'users.read',
    'users.manage',
    'users.credentials.manage',
    'users.roles.read',
    'roles.read',
    'users.roles.manage',
    'roles.manage',
]
const json = (data: unknown, status = 200) => new Response(JSON.stringify({data}), {status})
const failure = (status: number) =>
    new Response(
        JSON.stringify({
            error: {
                code: status === 400 ? 'VALIDATION_ERROR' : 'FORBIDDEN',
                message: status === 403 ? 'Forbidden' : 'Backend failure',
                details: [{field: 'email', code: 'email'}],
            },
        }),
        {status},
    )
function deferred() {
    let resolve!: (r: Response) => void
    const promise = new Promise<Response>((r) => {
        resolve = r
    })
    return {promise, resolve}
}
let auth: AuthContextValue
let go: ReturnType<typeof useNavigate>
function Probe() {
    auth = useAuth()
    go = useNavigate()
    return null
}
function setup({
    permissions = all,
    user = target,
    path = '/users/target',
    assignments = [role('hidden')],
    roles = [role('editor'), role('dev', 'DeVeLoPeR')],
    guest = false,
}: {
    permissions?: Permission[]
    user?: User
    path?: string
    assignments?: Role[]
    roles?: Role[]
    guest?: boolean
} = {}) {
    const fetchMock = vi.fn((url: string, options?: RequestInit): Promise<Response> => {
        if (guest && url === '/api/v1/auth/me') return Promise.resolve(failure(401))
        if (url === '/api/v1/auth/me' || url === '/api/v1/auth/login')
            return Promise.resolve(
                json({user: {id: 'actor', email: 'actor@example.test'}, csrf_token: 'csrf', permissions}),
            )
        if (url === '/api/v1/roles') return Promise.resolve(json(roles))
        if (url.endsWith('/roles')) return Promise.resolve(json(assignments))
        if (url.startsWith('/api/v1/users?'))
            return Promise.resolve(
                json({items: [user], pagination: {page: 1, per_page: 20, total: 21, total_pages: 2}}),
            )
        if (options?.method === 'DELETE') return Promise.resolve(new Response(null, {status: 204}))
        return Promise.resolve(json(user))
    })
    vi.stubGlobal('fetch', fetchMock)
    render(
        <MemoryRouter initialEntries={[path]}>
            <LayoutProvider>
                <AuthProvider>
                    <Probe />
                    <Routes>
                        <Route path="/auth/login" element={<p>Login required</p>} />
                        <Route element={<RequireAuth />}>
                            {appRoutes.map((r) => (
                                <Route
                                    key={r.path}
                                    path={r.path}
                                    element={
                                        <RequirePermission requiredPermission={r.requiredPermission}>
                                            {r.element}
                                        </RequirePermission>
                                    }
                                />
                            ))}
                        </Route>
                    </Routes>
                </AuthProvider>
            </LayoutProvider>
        </MemoryRouter>,
    )
    return fetchMock
}
const ready = () => waitFor(() => expect(auth.permissionsVerified).toBe(true))
const emailInput = () => screen.getByLabelText('Email') as HTMLInputElement
const confirm = async () => {
    const dialog = await screen.findByRole('dialog')
    fireEvent.click(within(dialog).getByRole('button', {name: /^Confirm$/}))
}
const writes = (fetchMock: ReturnType<typeof setup>) =>
    fetchMock.mock.calls.filter(([, o]) => ['POST', 'PATCH', 'PUT', 'DELETE'].includes(o?.method ?? 'GET'))

it('uses server pagination, q/active values and atomic page reset; ignores late abort-ignoring response', async () => {
    const fetchMock = setup({path: '/users', permissions: ['users.read']})
    await screen.findByText('target@example.test')
    expect(fetchMock.mock.calls[1][0]).toBe('/api/v1/users?page=1&per_page=20')
    fireEvent.click(screen.getByRole('button', {name: 'Next page'}))
    await waitFor(() => expect(fetchMock.mock.calls.at(-1)?.[0]).toContain('page=2'))
    expect((screen.getByRole('button', {name: 'Next page'}) as HTMLButtonElement).disabled).toBe(true)
    const stale = deferred()
    fetchMock.mockReturnValueOnce(stale.promise)
    fireEvent.change(screen.getByLabelText('Search users'), {target: {value: 'old'}})
    await waitFor(() => expect(fetchMock.mock.calls.at(-1)?.[0]).toContain('q=old'))
    fireEvent.change(screen.getByLabelText('Search users'), {target: {value: 'new'}})
    await waitFor(() =>
        expect(fetchMock.mock.calls.at(-1)?.[0]).toBe('/api/v1/users?page=1&per_page=20&q=new'),
    )
    await act(async () =>
        stale.resolve(
            json({items: [{...target, email: 'stale@example.test'}], pagination: {total: 0, total_pages: 0}}),
        ),
    )
    expect(screen.queryByText('stale@example.test')).toBeNull()
    expect(fetchMock.mock.calls.find(([u]) => u.includes('q=old'))?.[1]?.signal?.aborted).toBe(true)
    fireEvent.keyDown(screen.getByRole('combobox', {name: 'Status'}), {key: 'ArrowDown'})
    fireEvent.click(await screen.findByText('Inactive', {selector: '[role="option"]'}))
    await waitFor(() => expect(fetchMock.mock.calls.at(-1)?.[0]).toContain('active=false'))
})

it.each(
    ([[], ['users.roles.read'], ['users.roles.manage', 'roles.read']] as Permission[][]).map(
        (permissions) => [permissions],
    ),
)('does not mount forbidden user content or request user/role data: %j', async (permissions) => {
    const fetchMock = setup({permissions})
    await screen.findByRole('alert')
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(screen.queryByLabelText('Email')).toBeNull()
})
it('guest issues only /me and redirects to login', async () => {
    const fetchMock = setup({guest: true})
    await screen.findByText('Login required')
    expect(fetchMock.mock.calls.every(([u]) => u === '/api/v1/auth/me')).toBe(true)
})

it.each(
    (
        [
            ['users.manage'],
            ['users.credentials.manage'],
            ['users.manage', 'users.credentials.manage'],
        ] as Permission[][]
    ).map((permissions) => [permissions]),
)('locally gates every supplied PATCH field for %j', async (permissions) => {
    const fetchMock = setup({permissions: ['users.read', ...permissions]})
    await screen.findByLabelText('Email')
    const can = (p: Permission) => permissions.includes(p)
    for (const body of [
        {email: 'a@example.test'},
        {active: false},
        {email: 'a@example.test', active: false},
    ]) {
        const allowed =
            (!('email' in body) || can('users.credentials.manage')) &&
            (!('active' in body) || can('users.manage'))
        if (allowed) await patchUser(target.id, body, can)
        else expect(() => patchUser(target.id, body, can)).toThrow('Permission denied')
    }
    expect(writes(fetchMock)).toHaveLength(permissions.length === 2 ? 3 : 1)
})
it('checks Unicode character minimum and UTF8 byte maximum without normalization', () => {
    expect(validPassword('😀'.repeat(7))).toBe(false)
    expect(validPassword('😀'.repeat(8))).toBe(true)
    expect(validPassword('😀'.repeat(32))).toBe(true)
    expect(validPassword('😀'.repeat(32) + 'a')).toBe(false)
    expect(validPassword('a'.repeat(128))).toBe(true)
    expect(validPassword('a'.repeat(129))).toBe(false)
})

it.each([400, 409, 500, 0])(
    'create preserves drafts on failure %i, starts active/no roles, pending submits once',
    async (status) => {
        const fetchMock = setup({path: '/users/new', permissions: ['users.manage']})
        await screen.findByText(/New users are active/)
        fireEvent.change(emailInput(), {target: {value: 'new@example.test'}})
        fireEvent.change(screen.getByLabelText('Password'), {target: {value: 'a'.repeat(15)}})
        const pending = deferred()
        fetchMock.mockReturnValueOnce(
            status === 0 ? Promise.reject(new TypeError('offline')) : pending.promise,
        )
        const form = emailInput().closest('form')!
        fireEvent.submit(form)
        fireEvent.submit(form)
        expect(writes(fetchMock)).toHaveLength(1)
        expect(JSON.parse(String(writes(fetchMock)[0][1]?.body))).toEqual({
            email: 'new@example.test',
            password: 'a'.repeat(15),
        })
        await act(async () => pending.resolve(status === 0 ? failure(500) : failure(status)))
        await screen.findByRole('alert')
        expect(emailInput().value).toBe('new@example.test')
        expect((screen.getByLabelText('Password') as HTMLInputElement).value).toBe('a'.repeat(15))
        if (status === 400) expect(screen.getByText('email: email')).toBeTruthy()
    },
)

it.each(['status', 'password', 'revoke'])(
    '%s confirmation cancellation dispatches nothing and pending confirms dispatch once',
    async (action) => {
        const fetchMock = setup({permissions: ['users.read', 'users.manage', 'users.credentials.manage']})
        await screen.findByLabelText('Email')
        function open() {
            if (action === 'status') {
                fireEvent.click(screen.getByLabelText('Active'))
                fireEvent.submit(emailInput().closest('form')!)
            } else if (action === 'password') {
                fireEvent.change(screen.getByLabelText('Password'), {target: {value: 'a'.repeat(15)}})
                fireEvent.click(screen.getByRole('button', {name: 'Reset password'}))
            } else fireEvent.click(screen.getByRole('button', {name: 'Revoke all sessions'}))
        }
        open()
        fireEvent.click(within(await screen.findByRole('dialog')).getByRole('button', {name: 'Cancel'}))
        expect(writes(fetchMock)).toHaveLength(0)
        if (action === 'status') fireEvent.click(screen.getByLabelText('Active'))
        open()
        const pending = deferred()
        fetchMock.mockReturnValueOnce(pending.promise)
        await confirm()
        await confirm()
        expect(writes(fetchMock)).toHaveLength(1)
        await act(async () =>
            pending.resolve(
                action === 'status' ? json({...target, active: false}) : new Response(null, {status: 204}),
            ),
        )
        await screen.findByText('Changes saved.')
        if (action === 'password')
            expect((screen.getByLabelText('Password') as HTMLInputElement).value).toBe('')
    },
)

it.each([
    {protected: true, self: false},
    {protected: false, self: true},
    {protected: true, self: true},
])('uses DTO/self protection %j without assignment authority', async ({protected: protectedUser, self}) => {
    const fetchMock = setup({
        user: {...target, management_protected: protectedUser, id: self ? 'actor' : target.id},
        permissions: ['users.read', 'users.manage', 'users.credentials.manage'],
    })
    await screen.findByLabelText('Email')
    expect(emailInput().disabled).toBe(true)
    expect((screen.getByLabelText('Active') as HTMLInputElement).disabled).toBe(true)
    expect(screen.queryByLabelText('Password')).toBeNull()
    expect(screen.queryByRole('button', {name: 'Revoke all sessions'}) !== null).toBe(!protectedUser)
    expect(fetchMock.mock.calls.some(([u]) => u.endsWith('/roles'))).toBe(false)
})

describe('independent roles authority', () => {
    for (let mask = 0; mask < 8; mask++) {
        const bits: Permission[] = ['users.roles.read', 'roles.read', 'users.roles.manage']
        const permissions = bits.filter((_, i) => mask & (1 << i))
        it(`permission matrix ${mask}: ${permissions.join(',')}`, async () => {
            const fetchMock = setup({permissions: ['users.read', ...permissions]})
            await screen.findByLabelText('Email')
            await act(async () => {})
            expect(fetchMock.mock.calls.some(([u]) => u === '/api/v1/users/target/roles')).toBe(!!(mask & 1))
            expect(fetchMock.mock.calls.some(([u]) => u === '/api/v1/roles')).toBe(!!(mask & 2))
            expect(screen.queryByRole('button', {name: 'Save roles'}) !== null).toBe(mask === 7)
            expect(screen.queryByLabelText('DeVeLoPeR')).toBeNull()
        })
    }
})
it.each([200, 403, 409])(
    'full role replacement retains unseen assignment; %i never replays or loses failed draft',
    async (status) => {
        const fetchMock = setup()
        fireEvent.click(await screen.findByLabelText('editor'))
        fireEvent.click(screen.getByRole('button', {name: 'Save roles'}))
        fetchMock.mockResolvedValueOnce(
            status === 200 ? json([role('hidden'), role('editor')]) : failure(status),
        )
        await confirm()
        await waitFor(() => expect(writes(fetchMock)).toHaveLength(1))
        expect(JSON.parse(String(writes(fetchMock)[0][1]?.body))).toEqual({roles: ['hidden', 'editor']})
        if (status === 200) await screen.findByText('Changes saved.')
        else {
            await screen.findByRole('alert')
            await waitFor(() =>
                expect((screen.getByLabelText('editor') as HTMLInputElement).checked).toBe(true),
            )
            expect(screen.queryByText('Changes saved.')).toBeNull()
        }
        expect(writes(fetchMock)).toHaveLength(1)
    },
)

it('retains failed email draft hidden/inert during same-identity 403 refresh and restores without replay', async () => {
    const fetchMock = setup({permissions: ['users.read', 'users.credentials.manage']})
    await screen.findByLabelText('Email')
    fireEvent.change(emailInput(), {target: {value: 'draft@example.test'}})
    fireEvent.submit(emailInput().closest('form')!)
    const refresh = deferred()
    fetchMock.mockResolvedValueOnce(failure(403)).mockReturnValueOnce(refresh.promise)
    await confirm()
    await screen.findByText('Verifying permissions')
    const retained = document.querySelector('[hidden][inert]')!
    expect(retained).toBeTruthy()
    expect((retained.querySelector('input[type=email]') as HTMLInputElement).value).toBe('draft@example.test')
    const count = fetchMock.mock.calls.length
    await expect(apiRequest('/users', {requiredPermission: 'users.read'})).rejects.toMatchObject({
        code: 'PERMISSION_UNVERIFIED',
    })
    expect(fetchMock).toHaveBeenCalledTimes(count)
    await act(async () =>
        refresh.resolve(
            json({
                user: {id: 'actor', email: 'actor@example.test'},
                csrf_token: 'new',
                permissions: ['users.read', 'users.credentials.manage'],
            }),
        ),
    )
    await waitFor(() => expect(emailInput().value).toBe('draft@example.test'))
    expect(writes(fetchMock)).toHaveLength(1)
})
it.each(['denial', 'identity', 'transition', 'route', 'logout'])(
    'discards retained drafts on %s',
    async (kind) => {
        const fetchMock = setup({permissions: ['users.read', 'users.credentials.manage']})
        await screen.findByLabelText('Email')
        fireEvent.change(emailInput(), {target: {value: 'discard@example.test'}})
        if (kind === 'route') act(() => go('/users/new'))
        else if (kind === 'transition' || kind === 'logout') {
            const pending = deferred()
            fetchMock.mockReturnValueOnce(pending.promise)
            act(() => {
                void (kind === 'logout' ? auth.logout() : auth.login('new@example.test', 'password'))
            })
        } else {
            fetchMock.mockResolvedValueOnce(
                json({
                    user: {id: kind === 'identity' ? 'new' : 'actor', email: 'new@example.test'},
                    csrf_token: 'csrf',
                    permissions: kind === 'denial' ? [] : ['users.read', 'users.credentials.manage'],
                }),
            )
            await act(async () => auth.refresh())
        }
        await waitFor(() => expect(document.querySelector('input[value="discard@example.test"]')).toBeNull())
    },
)

it.each([204, 200, 500])(
    'self revoke actual status %i: only 204 clears authority and redirects',
    async (status) => {
        const fetchMock = setup({
            user: {...target, id: 'actor'},
            permissions: ['users.read', 'users.credentials.manage'],
        })
        fireEvent.click(await screen.findByRole('button', {name: 'Revoke all sessions'}))
        fetchMock.mockResolvedValueOnce(
            status === 204 ? new Response(null, {status}) : status === 200 ? json(null) : failure(status),
        )
        await confirm()
        if (status === 204) {
            await screen.findByText('Login required')
            expect(auth.user).toBeNull()
            expect(auth.permissions).toEqual([])
            expect(auth.csrfToken).toBeNull()
        } else {
            await screen.findByRole('alert')
            expect(auth.user?.id).toBe('actor')
            expect(screen.queryByText('Changes saved.')).toBeNull()
        }
        expect(writes(fetchMock)).toHaveLength(1)
    },
)
it('captured self revoke ignores late 204 after newer login; current revoke fences delayed /me', async () => {
    const fetchMock = setup({permissions: ['users.read', 'users.credentials.manage']})
    await ready()
    const old = auth.captureSelfRevocation('actor')
    await act(async () => auth.login('actor@example.test', 'password'))
    act(() => old())
    expect(auth.status).toBe('authenticated')
    const current = auth.captureSelfRevocation('actor')
    const delayed = deferred()
    fetchMock.mockReturnValueOnce(delayed.promise)
    let refresh!: Promise<void>
    act(() => {
        refresh = auth.refresh()
    })
    act(() => current())
    await act(async () => {
        delayed.resolve(
            json({
                user: {id: 'actor', email: 'actor@example.test'},
                csrf_token: 'obsolete',
                permissions: all,
            }),
        )
        await refresh
    })
    expect(auth.user).toBeNull()
    expect(auth.csrfToken).toBeNull()
    expect(auth.permissionsVerified).toBe(false)
})

const header = () => document.querySelector('.page-header')!.textContent

it('page title follows the saved email, and a different user never inherits it', async () => {
    const fetchMock = setup({permissions: ['users.read', 'users.credentials.manage']})
    await screen.findByLabelText('Email')
    expect(header()).toContain('target@example.test')
    fireEvent.change(emailInput(), {target: {value: 'renamed@example.test'}})
    fireEvent.submit(emailInput().closest('form')!)
    fetchMock.mockResolvedValueOnce(json({...target, email: 'renamed@example.test'}))
    await confirm()
    await screen.findByText('Changes saved.')
    expect(header()).toContain('renamed@example.test')
    expect(header()).not.toContain('target@example.test')
    expect(document.title).toContain('renamed@example.test')
    fetchMock.mockResolvedValueOnce(json({...target, id: 'other', email: 'other@example.test'}))
    act(() => go('/users/other'))
    await waitFor(() => expect(emailInput().value).toBe('other@example.test'))
    expect(header()).toContain('other@example.test')
    expect(header()).not.toContain('renamed@example.test')
})

it('late old detail and assignment loads cannot replace a newly navigated user', async () => {
    const fetchMock = setup()
    await screen.findByLabelText('editor')
    const oldDetail = deferred(),
        oldAssignments = deferred()
    fetchMock.mockImplementation((url) => {
        if (url === '/api/v1/users/old') return oldDetail.promise
        if (url === '/api/v1/users/middle/roles') return oldAssignments.promise
        if (url === '/api/v1/roles') return Promise.resolve(json([role('editor')]))
        if (url.endsWith('/roles')) return Promise.resolve(json([role('current')]))
        return Promise.resolve(json({...target, id: url.split('/').at(-1), email: 'current@example.test'}))
    })
    act(() => go('/users/old'))
    await waitFor(() => expect(fetchMock.mock.calls.at(-1)?.[0]).toBe('/api/v1/users/old'))
    act(() => go('/users/middle'))
    await waitFor(() =>
        expect(fetchMock.mock.calls.some(([url]) => url === '/api/v1/users/middle/roles')).toBe(true),
    )
    act(() => go('/users/current'))
    await screen.findByText('Current assignments: current')
    await act(async () => {
        oldDetail.resolve(json({...target, email: 'obsolete@example.test'}))
        oldAssignments.resolve(json([role('obsolete')]))
    })
    expect(emailInput().value).toBe('current@example.test')
    expect(screen.queryByText('Current assignments: obsolete')).toBeNull()
    expect(fetchMock.mock.calls.find(([url]) => url === '/api/v1/users/old')?.[1]?.signal?.aborted).toBe(true)
    expect(
        fetchMock.mock.calls.find(([url]) => url === '/api/v1/users/middle/roles')?.[1]?.signal?.aborted,
    ).toBe(true)
})

it('an actual late self-revoke 204 cannot invalidate a newer login generation', async () => {
    const fetchMock = setup({
        user: {...target, id: 'actor'},
        permissions: ['users.read', 'users.credentials.manage'],
    })
    fireEvent.click(await screen.findByRole('button', {name: 'Revoke all sessions'}))
    const pending = deferred()
    fetchMock.mockReturnValueOnce(pending.promise)
    await confirm()
    await act(async () => auth.login('actor@example.test', 'password'))
    await act(async () => pending.resolve(new Response(null, {status: 204})))
    expect(auth.status).toBe('authenticated')
    expect(auth.csrfToken).toBe('csrf')
    expect(auth.permissionsVerified).toBe(true)
    expect(screen.queryByText('Login required')).toBeNull()
})

it.each([
    {self: true, protectedUser: false},
    {self: false, protectedUser: true},
])('assignment controls are readonly for %j even with every role grant', async ({self, protectedUser}) => {
    const fetchMock = setup({
        user: {...target, id: self ? 'actor' : target.id, management_protected: protectedUser},
    })
    const checkbox = (await screen.findByLabelText('editor')) as HTMLInputElement
    expect(checkbox.disabled).toBe(true)
    expect(screen.queryByRole('button', {name: 'Save roles'})).toBeNull()
    expect(writes(fetchMock)).toHaveLength(0)
})

it('applies protection from the latest User response while keeping a failed edit draft', async () => {
    const fetchMock = setup({permissions: ['users.read', 'users.credentials.manage']})
    await screen.findByLabelText('Email')
    fireEvent.change(emailInput(), {target: {value: 'draft@example.test'}})
    const original = fetchMock.getMockImplementation()!
    fetchMock.mockImplementation((url, options) =>
        url === '/api/v1/users/target'
            ? Promise.resolve(json({...target, management_protected: true}))
            : original(url, options),
    )
    const snapshot = deferred()
    fetchMock.mockReturnValueOnce(snapshot.promise)
    let refresh!: Promise<void>
    act(() => {
        refresh = auth.refresh()
    })
    expect(document.querySelector('[hidden][inert]')).toBeTruthy()
    await act(async () => {
        snapshot.resolve(
            json({
                user: {id: 'actor', email: 'actor@example.test'},
                csrf_token: 'csrf',
                permissions: ['users.read', 'users.credentials.manage'],
            }),
        )
        await refresh
    })
    await screen.findByText('This account is protected from management changes.')
    expect(emailInput().value).toBe('draft@example.test')
    expect(emailInput().disabled).toBe(true)
    expect(screen.queryByRole('button', {name: 'Revoke all sessions'})).toBeNull()
})

it('password draft survives failed credential write and successful same-identity 403 refresh', async () => {
    const fetchMock = setup({permissions: ['users.read', 'users.credentials.manage']})
    await screen.findByLabelText('Password')
    fireEvent.change(screen.getByLabelText('Password'), {target: {value: 'private-draft-password'}})
    fireEvent.click(screen.getByRole('button', {name: 'Reset password'}))
    fetchMock.mockResolvedValueOnce(failure(403))
    await confirm()
    await screen.findByRole('alert')
    await waitFor(() =>
        expect((screen.getByLabelText('Password') as HTMLInputElement).value).toBe('private-draft-password'),
    )
    expect(writes(fetchMock)).toHaveLength(1)
    expect(screen.queryByText('Changes saved.')).toBeNull()
})

it('successful create clears the password and never persists credentials', async () => {
    const fetchMock = setup({path: '/users/new'})
    await screen.findByLabelText('Email')
    fireEvent.change(emailInput(), {target: {value: 'new@example.test'}})
    fireEvent.change(screen.getByLabelText('Password'), {target: {value: 'private-new-password'}})
    fireEvent.submit(emailInput().closest('form')!)
    await screen.findByLabelText('Active')
    expect((screen.getByLabelText('Password') as HTMLInputElement).value).toBe('')
    expect(JSON.stringify(localStorage)).not.toContain('private-new-password')
    expect(JSON.stringify(sessionStorage)).not.toContain('private-new-password')
    expect(writes(fetchMock)).toHaveLength(1)
})

it('removes cached assignment names/selections when assignment-read authority is denied', async () => {
    const fetchMock = setup({assignments: [role('editor')]})
    await screen.findByText('Current assignments: editor')
    fetchMock.mockResolvedValueOnce(
        json({
            user: {id: 'actor', email: 'actor@example.test'},
            csrf_token: 'csrf',
            permissions: ['users.read', 'roles.read'],
        }),
    )
    await act(async () => auth.refresh())
    expect(screen.queryByText('Current assignments: editor')).toBeNull()
    const choice = screen.getByLabelText('editor') as HTMLInputElement
    expect(choice.checked).toBe(false)
    expect(choice.disabled).toBe(true)
    expect(screen.queryByRole('button', {name: 'Save roles'})).toBeNull()
})
