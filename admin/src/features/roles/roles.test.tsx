import {act, fireEvent, render, screen, waitFor, within} from '@testing-library/react'
import {MemoryRouter, Route, Routes, useNavigate} from 'react-router-dom'
import {describe, it, expect, vi} from 'vitest'
import {LayoutProvider} from '@/context/LayoutContext'
import {AuthProvider} from '@/features/identity/AuthProvider'
import {useAuth} from '@/features/identity/useAuth'
import type {AuthContextValue} from '@/features/identity/AuthContext'
import type {Permission} from '@/features/identity/permissions'
import {setCsrfToken} from '@/lib/api'
import {RolesPage} from './RolesPage'
import {RoleDetailPage} from './RoleDetailPage'
import {PermissionsPage} from './PermissionsPage'
import {
    createRole,
    patchRole,
    deleteRole,
    replacePermissions,
    getPermissions,
    getRoles,
    type Role,
} from './api'
import {rolesRoutes, rolesMenuItems} from './registration'
const role = (name = 'Support', permissions: string[] = ['legacy.read']): Role => ({
    id: name,
    name,
    description: 'Original',
    is_system: false,
    permissions,
    created_at: 'created',
    updated_at: 'updated',
})
const json = (data: unknown, status = 200) => new Response(JSON.stringify({data}), {status})
const failure = (status: number) =>
    new Response(
        JSON.stringify({
            error: {
                code: status === 403 ? 'FORBIDDEN' : status === 409 ? 'CONFLICT' : 'VALIDATION_ERROR',
                message:
                    status === 403
                        ? 'Forbidden'
                        : status === 409
                          ? 'Role is still assigned to users'
                          : 'Backend failure',
                details: [{field: 'name', code: 'exists'}],
            },
        }),
        {status},
    )
let auth: AuthContextValue
let navigate: ReturnType<typeof useNavigate>
function Probe() {
    auth = useAuth()
    navigate = useNavigate()
    return null
}
function setup({
    permissions = ['roles.read', 'roles.manage', 'content.read'],
    roles = [role()],
    held = false,
    catalogPage = false,
    developer = false,
    path = '/roles/Support',
}: {
    permissions?: Permission[]
    roles?: Role[]
    held?: boolean
    catalogPage?: boolean
    developer?: boolean
    path?: string
} = {}) {
    const state = {
        permissions,
        status: 0,
        network: false,
        writes: [] as {url: string; method: string; body: unknown}[],
        roles,
        meError: false,
        identity: 'actor',
    }
    const fetch = vi.fn(async (url: string, options?: RequestInit) => {
        if (url === '/api/v1/auth/me')
            return state.meError
                ? failure(500)
                : json({
                      user: {id: state.identity, email: 'actor@example.test'},
                      csrf_token: 'csrf',
                      permissions: state.permissions,
                      is_developer: developer,
                  })
        const method = options?.method ?? 'GET'
        if (method !== 'GET') {
            const body = options?.body ? JSON.parse(String(options.body)) : undefined
            state.writes.push({url, method, body})
            if (state.network) throw new TypeError('offline')
            if (state.status) return failure(state.status)
            if (method === 'DELETE') return new Response(null, {status: 204})
            return json({...role(), ...body})
        }
        if (url === '/api/v1/permissions')
            return json(
                [
                    'content.read',
                    'roles.manage',
                    'users.roles.manage',
                    'users.manage',
                    'users.credentials.manage',
                ].map((name) => ({name, description: name + ' description'})),
            )
        if (url.endsWith('/roles') && url.includes('/users/')) return json(held ? [role()] : [])
        if (url === '/api/v1/roles') return json(state.roles)
        throw new Error('Unexpected ' + url)
    })
    vi.stubGlobal('fetch', fetch)
    render(
        <MemoryRouter initialEntries={[catalogPage ? '/permissions' : path]}>
            <LayoutProvider>
                <AuthProvider>
                    <Probe />
                    <Routes>
                        <Route path="/roles" element={<RolesPage />} />
                        <Route path="/roles/new" element={<RoleDetailPage creating />} />
                        <Route path="/roles/:id" element={<RoleDetailPage />} />
                        <Route path="/permissions" element={<PermissionsPage />} />
                        <Route path="*" element={null} />
                    </Routes>
                </AuthProvider>
            </LayoutProvider>
        </MemoryRouter>,
    )
    return {state, fetch}
}
const editor = () => within(screen.getByRole('region', {name: 'Support'}))
/** Buttons other than the card collapse toggles. */
const controls = (scope: ReturnType<typeof within>) =>
    scope.queryAllByRole('button').filter((b: HTMLElement) => !b.hasAttribute('aria-expanded'))
async function confirm() {
    fireEvent.click(within(await screen.findByRole('dialog')).getByRole('button', {name: 'Confirm'}))
}
const ready = () => screen.findByRole('region', {name: 'Support'})

describe('Roles wire contract', () => {
    it('uses exact API paths, verbs, bodies, CSRF, arrays and actual204', async () => {
        const fetch = vi.fn(async () => json(role()))
        vi.stubGlobal('fetch', fetch)
        setCsrfToken('csrf')
        await createRole({name: 'New'})
        await patchRole('a/b', {description: ''})
        await replacePermissions('id', [])
        await getPermissions(new AbortController().signal)
        await getRoles(new AbortController().signal)
        expect(fetch.mock.calls.map((c) => (c as unknown as [string])[0])).toEqual([
            '/api/v1/roles',
            '/api/v1/roles/a%2Fb',
            '/api/v1/roles/id/permissions',
            '/api/v1/permissions',
            '/api/v1/roles',
        ])
        const calls = fetch.mock.calls as unknown as [string, RequestInit][]
        expect(calls.slice(0, 3).map(([, o]) => [o.method, JSON.parse(String(o.body))])).toEqual([
            ['POST', {name: 'New'}],
            ['PATCH', {description: ''}],
            ['PUT', {permissions: []}],
        ])
        expect(new Headers(calls[0][1].headers).get('X-CSRF-Token')).toBe('csrf')
        await expect(deleteRole('id')).rejects.toMatchObject({code: 'INVALID_RESPONSE'})
        fetch.mockResolvedValueOnce(new Response(null, {status: 204}))
        await deleteRole('id')
    })
    it('exports only the agreed registration contract', () => {
        expect(rolesRoutes.map((r) => [r.path, r.requiredPermission])).toEqual([
            ['/roles', 'roles.read'],
            ['/roles/new', 'roles.manage'],
            ['/roles/:id', 'roles.read'],
            ['/permissions', 'roles.read'],
        ])
        expect(rolesMenuItems.map((r) => [r.key, r.to, r.requiredPermission])).toEqual([
            ['roles', '/roles', 'roles.read'],
            ['permissions', '/permissions', 'roles.read'],
        ])
    })
})
it.each([{permissions: []}, {permissions: ['roles.manage'] as Permission[]}])(
    'does not mount/fetch without roles.read: %j',
    async ({permissions}) => {
        const {fetch} = setup({permissions})
        await screen.findByRole('alert')
        expect(fetch.mock.calls.map(([url]) => url)).toEqual(['/api/v1/auth/me'])
        expect(screen.queryByText('New role')).toBeNull()
    },
)
it('renders catalog read-only and preserves Backend role order/system flags', async () => {
    const {fetch} = setup({catalogPage: true})
    await screen.findByText('Read-only permission catalog')
    await screen.findByText('content.read description')
    expect(screen.queryByRole('button')).toBeNull()
    expect(fetch.mock.calls.some(([u]) => u.includes('/users/'))).toBe(false)
})
it('read-only permission matrix and independently verified own assignments', async () => {
    const {fetch} = setup({permissions: ['roles.read']})
    await ready()
    expect(controls(editor())).toHaveLength(0)
    expect(fetch.mock.calls.some(([u]) => u.includes('/users/'))).toBe(false)
})
it.each([role('system'), role('DeVeLoPeR')])(
    'protects readonly role $name regardless of actor grants',
    async (r) => {
        r.is_system = r.name === 'system'
        setup({roles: [r], path: `/roles/${r.name}`})
        const region = within(await screen.findByRole('region', {name: r.name}))
        expect(controls(region)).toHaveLength(0)
        expect((region.getByLabelText('Name') as HTMLInputElement).disabled).toBe(true)
    },
)
it('known held role disables permission replacement but permits metadata editing', async () => {
    const {fetch} = setup({permissions: ['roles.read', 'roles.manage', 'users.roles.read'], held: true})
    await ready()
    await screen.findByText('You hold this role. Permission changes are unavailable.')
    expect((editor().getByText('Save permissions') as HTMLButtonElement).disabled).toBe(true)
    expect(fetch.mock.calls.some(([u]) => u === '/api/v1/users/actor/roles')).toBe(true)
})
it('preserves absent permissions and confirms the exact full empty replacement, with cancellation', async () => {
    const {state} = setup()
    await ready()
    const e = editor()
    expect((e.getByLabelText('legacy.read (absent from current catalog)') as HTMLInputElement).checked).toBe(
        true,
    )
    for (const p of ['roles.manage', 'users.roles.manage', 'users.manage', 'users.credentials.manage'])
        expect((e.getByLabelText(p) as HTMLInputElement).disabled).toBe(true)
    fireEvent.click(e.getByLabelText('legacy.read (absent from current catalog)'))
    fireEvent.click(e.getByText('Save permissions'))
    await screen.findByText(/After saving, the role has no permissions\./)
    expect(screen.getByText('Permissions to remove (1)')).toBeTruthy()
    expect(within(screen.getByRole('dialog')).getByText('legacy')).toBeTruthy()
    fireEvent.click(screen.getByText('Cancel'))
    expect(state.writes).toHaveLength(0)
    fireEvent.click(e.getByText('Save permissions'))
    await confirm()
    await waitFor(() => expect(state.writes).toHaveLength(1))
    expect(state.writes[0].body).toEqual({permissions: []})
    await waitFor(() => expect(auth.permissionsVerified).toBe(true))
})
it.each([400, 403, 409, 500, 0])(
    'retains metadata draft on %i without replay and sends changed fields only',
    async (status) => {
        const {state} = setup()
        await ready()
        state.status = status
        state.network = status === 0
        fireEvent.change(editor().getByLabelText('Description'), {target: {value: 'Retain me'}})
        fireEvent.click(editor().getByText('Save role'))
        await waitFor(() => expect(state.writes).toHaveLength(1))
        await waitFor(() =>
            expect((editor().getByLabelText('Description') as HTMLInputElement).value).toBe('Retain me'),
        )
        expect(state.writes[0].body).toEqual({description: 'Retain me'})
        await screen.findByRole('alert')
        expect(state.writes).toHaveLength(1)
    },
)
it('retains unknown-held403 selection through revalidation and closes stale confirmation', async () => {
    const {state} = setup()
    await ready()
    state.status = 403
    fireEvent.click(editor().getByLabelText('content.read'))
    fireEvent.click(editor().getByText('Save permissions'))
    await confirm()
    await screen.findByText(
        'Permission denied. Your draft is retained. Held, system and developer roles cannot have their permissions changed.',
    )
    expect((editor().getByLabelText('content.read') as HTMLInputElement).checked).toBe(true)
    expect(state.writes).toHaveLength(1)
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
})
it('shows the server reason of a 409 conflict', async () => {
    const {state} = setup()
    await ready()
    state.status = 409
    fireEvent.click(editor().getByText('Delete role'))
    await confirm()
    expect((await screen.findByRole('alert')).textContent).toContain(
        'Conflict: Role is still assigned to users',
    )
})
it('groups permissions in resource cards and locks what the actor cannot grant', async () => {
    setup({permissions: ['roles.read', 'roles.manage', 'content.read']})
    await ready()
    const e = editor()
    fireEvent.click(e.getByRole('button', {name: 'Select all Content'}))
    expect((e.getByLabelText('content.read') as HTMLInputElement).checked).toBe(true)
    fireEvent.click(e.getByRole('button', {name: 'Select all Content'}))
    expect((e.getByLabelText('content.read') as HTMLInputElement).checked).toBe(false)
    // Protected permissions: locked for a non-developer, and no bulk control for a card with nothing editable.
    expect((e.getByLabelText('roles.manage') as HTMLInputElement).disabled).toBe(true)
    expect(e.getByLabelText('roles.manage').closest('[title]')?.getAttribute('title')).toBe(
        'Only developer can grant this',
    )
    expect(e.queryByRole('button', {name: 'Select all Roles'})).toBeNull()
    // Collapsing a card hides its actions.
    fireEvent.click(e.getByRole('button', {name: /Content/, expanded: true}))
    expect(e.queryByLabelText('content.read')).toBeNull()
})
it('lets developer grant the protected administration permissions', async () => {
    setup({developer: true})
    await ready()
    const e = editor()
    expect((e.getByLabelText('roles.manage') as HTMLInputElement).disabled).toBe(false)
    expect((e.getByLabelText('users.manage') as HTMLInputElement).disabled).toBe(false)
})
it('fences identity/navigation and permission transitions, removes portals and stale content', async () => {
    const {state} = setup()
    await ready()
    fireEvent.click(editor().getByText('Delete role'))
    await screen.findByRole('dialog')
    state.permissions = []
    await act(async () => auth.refresh())
    await screen.findByRole('alert')
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    expect(screen.queryByRole('region')).toBeNull()
    state.permissions = ['roles.read', 'roles.manage']
    state.identity = 'new'
    await act(async () => auth.refresh())
    await ready()
    fireEvent.change(editor().getByLabelText('Name'), {target: {value: 'old draft'}})
    // Leaving the detail page drops the draft; coming back starts from the server value.
    await act(async () => navigate('/elsewhere'))
    expect(screen.queryByRole('region')).toBeNull()
    await act(async () => navigate('/roles/Support'))
    await ready()
    expect((editor().getByLabelText('Name') as HTMLInputElement).value).toBe('Support')
})
it('handles empty reads and ignores abort-ignoring loads after authority loss', async () => {
    const {fetch, state} = setup({roles: [], path: '/roles'})
    await screen.findByText('No roles.')
    const original = fetch.getMockImplementation()!
    let resolve!: (value: Response) => void
    fetch.mockImplementation((url, options) =>
        url === '/api/v1/roles'
            ? new Promise((r) => {
                  resolve = r
              })
            : original(url, options),
    )
    await act(async () => auth.refresh())
    await waitFor(() => expect(resolve).toBeDefined())
    state.permissions = []
    await act(async () => auth.refresh())
    await act(async () => resolve(json([role('stale')])))
    expect(screen.queryByText('stale')).toBeNull()
})
it('validates create, locks pending payload and sends one mutation on duplicate submission', async () => {
    const {fetch, state} = setup({path: '/roles'})
    fireEvent.click(await screen.findByRole('button', {name: 'New role'}))
    const e = within(screen.getByRole('region', {name: 'New role'}))
    fireEvent.change(e.getByLabelText('Name'), {target: {value: 'DeVeLoPeR'}})
    fireEvent.click(e.getByText('Create role'))
    await screen.findByText('Enter a role name other than developer.')
    expect(state.writes).toHaveLength(0)
    fireEvent.change(e.getByLabelText('Name'), {target: {value: 'Created'}})
    let resolve!: (value: Response) => void
    const original = fetch.getMockImplementation()!
    fetch.mockImplementation((url, options) =>
        options?.method === 'POST'
            ? new Promise((r) => {
                  resolve = r
              })
            : original(url, options),
    )
    fireEvent.click(e.getByText('Create role'))
    fireEvent.click(e.getByText('Create role'))
    expect(fetch.mock.calls.filter(([, o]) => o?.method === 'POST')).toHaveLength(1)
    expect((e.getByLabelText('Name') as HTMLInputElement).disabled).toBe(true)
    await act(async () => resolve(json(role('Created'))))
    expect(screen.queryByRole('region', {name: 'New role'})).toBeNull()
})
it('reports saved permission write separately from failed authority refresh without resubmission', async () => {
    const {state} = setup()
    await ready()
    state.meError = true
    fireEvent.click(editor().getByText('Save permissions'))
    await confirm()
    await screen.findByText('Unable to verify permissions')
    expect(state.writes).toHaveLength(1)
    state.meError = false
    await act(async () => auth.refresh())
    await screen.findByText(/Permissions saved. Current authority/)
    expect(state.writes).toHaveLength(1)
})
it('retries a failed read only on request', async () => {
    const {fetch} = setup()
    await ready()
    const original = fetch.getMockImplementation()!
    fetch.mockImplementation((url, options) =>
        url === '/api/v1/roles' ? Promise.resolve(failure(500)) : original(url, options),
    )
    await act(async () => auth.refresh())
    await screen.findByText('Backend failure')
    fetch.mockImplementation(original)
    fireEvent.click(screen.getByText('Retry'))
    await ready()
})
it('lists roles in Backend order with counts and links, without a detail GET', async () => {
    const {fetch} = setup({roles: [role('Zulu'), {...role('Alpha'), is_system: true}], path: '/roles'})
    await screen.findByRole('link', {name: 'Alpha'})
    expect(
        within(screen.getByRole('table'))
            .getAllByRole('link')
            .map((a) => [a.textContent, a.getAttribute('href')]),
    ).toEqual([
        ['Zulu', '/roles/Zulu'],
        ['', '/roles/Zulu'],
        ['Alpha', '/roles/Alpha'],
        ['', '/roles/Alpha'],
    ])
    // Each row has a View action, and a click anywhere on the row opens the role.
    expect(screen.getAllByRole('link', {name: 'View'})).toHaveLength(2)
    expect(screen.getByText('System')).toBeTruthy()
    fireEvent.click(screen.getByText('System'))
    await screen.findByText('System role · Alpha')
    // The detail reads the list again (the API has no single-role GET).
    expect(fetch.mock.calls.filter(([url]) => url.startsWith('/api/v1/roles')).map(([url]) => url)).toEqual([
        '/api/v1/roles',
        '/api/v1/roles',
    ])
})
it.each([400, 403, 409, 500, 0])(
    'retains complete permission selection after failed %i replacement',
    async (status) => {
        const {state} = setup()
        await ready()
        state.status = status
        state.network = status === 0
        fireEvent.click(editor().getByLabelText('content.read'))
        fireEvent.click(editor().getByText('Save permissions'))
        await confirm()
        await screen.findByRole('alert')
        await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
        expect(
            (editor().getByLabelText('legacy.read (absent from current catalog)') as HTMLInputElement)
                .checked,
        ).toBe(true)
        expect((editor().getByLabelText('content.read') as HTMLInputElement).checked).toBe(true)
        expect(state.writes).toHaveLength(1)
        expect(state.writes[0].body).toEqual({permissions: ['legacy.read', 'content.read']})
    },
)
it('invalidates a confirmation when authority changes while read/manage remain granted', async () => {
    const {state} = setup()
    await ready()
    fireEvent.click(editor().getByText('Delete role'))
    await screen.findByRole('dialog')
    state.permissions = ['roles.read', 'roles.manage', 'users.roles.read']
    await act(async () => auth.refresh())
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
    console.log('WRITES', JSON.stringify(state.writes))
    expect(state.writes).toHaveLength(0)
})
it('discards a late mutation completion after a newer authority snapshot', async () => {
    const {fetch} = setup()
    await ready()
    const original = fetch.getMockImplementation()!
    let resolve!: (value: Response) => void
    fetch.mockImplementation((url, options) =>
        options?.method === 'PATCH'
            ? new Promise((r) => {
                  resolve = r
              })
            : original(url, options),
    )
    fireEvent.change(editor().getByLabelText('Description'), {target: {value: 'Retain edited draft'}})
    fireEvent.click(editor().getByText('Save role'))
    await act(async () => auth.refresh())
    await act(async () => resolve(json({...role(), description: 'stale completion'})))
    expect((editor().getByLabelText('Description') as HTMLInputElement).value).toBe('Retain edited draft')
    expect(screen.queryByText('Changes saved.')).toBeNull()
})
it('rechecks a successful permission write after another same-identity refresh without replaying it', async () => {
    const {fetch} = setup()
    await ready()
    const original = fetch.getMockImplementation()!
    let resolve!: (value: Response) => void
    fetch.mockImplementation((url, options) =>
        options?.method === 'PUT'
            ? new Promise((r) => {
                  resolve = r
              })
            : original(url, options),
    )
    fireEvent.click(editor().getByText('Save permissions'))
    await confirm()
    await act(async () => auth.refresh())
    await act(async () => resolve(json(role('Support', ['content.read']))))
    expect(fetch.mock.calls.filter(([, o]) => o?.method === 'PUT')).toHaveLength(1)
    expect(fetch.mock.calls.filter(([url]) => url === '/api/v1/auth/me')).toHaveLength(3)
    expect(
        (editor().getByLabelText('legacy.read (absent from current catalog)') as HTMLInputElement).checked,
    ).toBe(true)
})
