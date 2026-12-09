import type {BrowserContext} from '@playwright/test'
import {test as base, expect} from './fixtures'
import {setCheckbox} from './checkbox'

const user = {
    id: 'target',
    email: 'target@example.test',
    active: true,
    management_protected: false,
    created_at: '2026-11-25T00:00:00Z',
    updated_at: '2026-11-25T00:00:00Z',
}
const roles = ['editor', 'viewer', 'developer'].map((name) => ({
    id: name,
    name,
    description: '',
    is_system: true,
    permissions: [],
    created_at: '',
    updated_at: '',
}))
const grants = [
    'users.read',
    'users.manage',
    'users.credentials.manage',
    'users.roles.read',
    'roles.read',
    'users.roles.manage',
    'roles.manage',
]
async function usersApi(context: BrowserContext) {
    const held = new Set<() => void>()
    const state = {
        user: {...user},
        assignments: [roles[0]],
        empty: false,
        error: 0,
        reads: 0,
        writes: [] as {method: string; body: unknown}[],
        queries: [] as string[],
        hold: false,
        release: () => {
            for (const resolve of held) resolve()
            held.clear()
        },
    }
    await context.route(
        (url) => url.pathname.startsWith('/api/v1/users') || url.pathname === '/api/v1/roles',
        async (route) => {
            const request = route.request(),
                url = new URL(request.url()),
                method = request.method()
            if (method === 'GET') state.reads++
            else {
                expect(request.headers()['x-csrf-token']).toBe('fixture-csrf')
                state.writes.push({method, body: request.postData() ? request.postDataJSON() : null})
            }
            if (state.hold)
                await new Promise<void>((resolve) => {
                    held.add(resolve)
                })
            if (state.error) {
                await route.fulfill({
                    status: state.error,
                    json: {
                        error: {
                            code: 'VALIDATION_ERROR',
                            message: 'Backend failure',
                            details: [{field: 'email', code: 'email'}],
                        },
                    },
                })
                return
            }
            if (method === 'GET' && url.pathname === '/api/v1/users') {
                state.queries.push(url.search)
                await route.fulfill({
                    json: {
                        data: {
                            items: state.empty ? [] : [state.user],
                            pagination: {
                                page: Number(url.searchParams.get('page')),
                                per_page: 20,
                                total: state.empty ? 0 : 21,
                                total_pages: state.empty ? 0 : 2,
                            },
                        },
                    },
                })
            } else if (url.pathname === '/api/v1/roles') await route.fulfill({json: {data: roles}})
            else if (url.pathname.endsWith('/roles')) {
                if (method === 'PUT')
                    state.assignments = roles.filter((r) => request.postDataJSON().roles.includes(r.id))
                await route.fulfill({json: {data: state.assignments}})
            } else if (method === 'DELETE' || url.pathname.endsWith('/password'))
                await route.fulfill({status: 204})
            else {
                if (method === 'PATCH') state.user = {...state.user, ...request.postDataJSON()}
                await route.fulfill({status: method === 'POST' ? 201 : 200, json: {data: state.user}})
            }
        },
    )
    return state
}

// Drain every held callback, including StrictMode requests aborted by the UI, before
// the auth fixture waits for all routes. Assertion failures still fail the test.
const test = base.extend<{users: Awaited<ReturnType<typeof usersApi>>}>({
    users: async ({context}, provide) => {
        const state = await usersApi(context)
        try {
            await provide(state)
        } finally {
            state.hold = false
            state.release()
        }
    },
})

test('C1 guest and forbidden actual Users routes never request protected data', async ({
    page,
    users: api,
    auth,
}) => {
    await page.goto('/users')
    await expect(page).toHaveURL('/auth/login')
    expect(api.reads).toBe(0)
    auth.authenticated = true
    for (const path of ['/users', '/users/target', '/users/new']) {
        await page.goto(path)
        await expect(page.getByRole('alert')).toContainText('do not have permission')
    }
    expect(api.reads).toBe(0)
    expect(api.writes).toHaveLength(0)
})
test('C1 loading, list, query reset, empty, Backend error and detail render', async ({
    page,
    users: api,
    auth,
}) => {
    auth.authenticated = true
    auth.permissions = grants
    api.hold = true
    await page.goto('/users')
    await expect(page.getByText('Loading users…')).toBeVisible()
    api.hold = false
    api.release()
    await expect(page.getByRole('link', {name: user.email})).toBeVisible()
    expect(api.queries[0]).toBe('?page=1&per_page=20')
    await page.getByRole('button', {name: 'Next page', exact: true}).click()
    await expect.poll(() => api.queries.at(-1)).toContain('page=2')
    await page.getByLabel('Search users').fill('target')
    await expect.poll(() => api.queries.at(-1)).toBe('?page=1&per_page=20&q=target')
    await page.getByRole('link', {name: user.email}).click()
    await expect(page.getByLabel('Email', {exact: true})).toHaveValue(user.email)
    api.empty = true
    await page.goto('/users')
    await expect(page.getByText('No users found.')).toBeVisible()
    api.error = 500
    await page.reload()
    await expect(page.getByRole('alert')).toContainText('Backend failure')
})
test('C2 new draft and field error survive failure; confirmation cancel and pending write counts', async ({
    page,
    users: api,
    auth,
}) => {
    auth.authenticated = true
    auth.permissions = grants
    await page.goto('/users/new')
    await expect(page.getByText(/New users are active and have no roles/)).toBeVisible()
    await page.getByLabel('Email', {exact: true}).fill('new@example.test')
    await page.getByLabel('Password', {exact: true}).fill('fixture-password-long')
    api.error = 400
    await page.getByRole('button', {name: 'Create user', exact: true}).click()
    await expect(page.getByRole('alert')).toContainText('email: email')
    await expect(page.getByLabel('Email', {exact: true})).toHaveValue('new@example.test')
    await expect(page.getByLabel('Password', {exact: true})).toHaveValue('fixture-password-long')
    api.error = 0
    await page.goto('/users/target')
    await setCheckbox(page, 'Active', false)
    await page.getByRole('button', {name: 'Save changes', exact: true}).click()
    await page.getByRole('dialog').getByRole('button', {name: 'Cancel', exact: true}).click()
    expect(api.writes).toHaveLength(1)
    await page.getByRole('button', {name: 'Save changes', exact: true}).click()
    api.hold = true
    await page.getByRole('dialog').getByRole('button', {name: 'Confirm', exact: true}).click()
    await expect(page.getByRole('dialog').getByRole('button', {name: 'Confirm', exact: true})).toBeDisabled()
    expect(api.writes).toHaveLength(2)
    api.hold = false
    api.release()
    await expect(page.getByText('Changes saved.', {exact: true})).toBeVisible()
})
test('C3-C4 protected readonly and independent assignment/picker permissions', async ({
    page,
    users: api,
    auth,
}) => {
    auth.authenticated = true
    auth.permissions = ['users.read']
    await page.goto('/users/target')
    await expect(page.getByLabel('Email', {exact: true})).toBeDisabled()
    await expect(page.getByRole('region', {name: 'Roles', exact: true})).toHaveCount(0)
    auth.permissions = ['users.read', 'users.roles.read']
    await page.reload()
    await expect(page.getByText('Current assignments: editor', {exact: true})).toBeVisible()
    await expect(page.getByLabel('viewer', {exact: true})).toHaveCount(0)
    auth.permissions = grants
    api.user.management_protected = true
    await page.reload()
    await expect(page.getByText('This account is protected from management changes.')).toBeVisible()
    await expect(page.getByLabel('viewer', {exact: true})).toBeDisabled()
    await expect(page.getByLabel('developer', {exact: true})).toHaveCount(0)
    api.user.management_protected = false
    await page.reload()
    await setCheckbox(page, 'viewer', true)
    await page.getByRole('button', {name: 'Save roles', exact: true}).click()
    api.error = 409
    await page.getByRole('dialog').getByRole('button', {name: 'Confirm', exact: true}).click()
    await expect(page.getByRole('alert')).toContainText('Conflict')
    await expect(page.getByLabel('viewer', {exact: true})).toBeChecked()
    await expect(page.getByText('Changes saved.', {exact: true})).toHaveCount(0)
    expect(api.writes.at(-1)?.body).toEqual({roles: ['editor', 'viewer']})
})
