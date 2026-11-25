import {test, expect} from './fixtures'
import {setCheckbox} from './checkbox'

test('a03-3 production routes/menu, lossless confirmation, retained conflict and catalog', async ({
    page,
    context,
    auth,
}) => {
    auth.authenticated = true
    auth.permissions = ['roles.read', 'roles.manage']
    const role = {
        id: 'custom',
        name: 'Support',
        description: 'Original',
        permissions: ['legacy.read'],
        is_system: false,
        created_at: 'created',
        updated_at: 'updated',
    }
    const writes: {method: string; body: unknown}[] = []
    let error = 409
    await context.route(
        (url) =>
            url.pathname === '/api/v1/roles' ||
            url.pathname.startsWith('/api/v1/roles/') ||
            url.pathname === '/api/v1/permissions',
        async (route) => {
            const request = route.request(),
                method = request.method()
            if (method === 'GET') {
                await route.fulfill({
                    json: {
                        data: request.url().endsWith('/permissions')
                            ? [{name: 'content.read', description: 'Read content'}]
                            : [role],
                    },
                })
                return
            }
            writes.push({method, body: request.postDataJSON()})
            expect(request.headers()['x-csrf-token']).toBe('fixture-csrf')
            if (error)
                await route.fulfill({
                    status: error,
                    json: {error: {code: 'VALIDATION_ERROR', message: 'Backend failure'}},
                })
            else {
                Object.assign(role, request.postDataJSON())
                await route.fulfill({json: {data: role}})
            }
        },
    )
    await page.goto('/roles')
    await expect(page.locator('.page-header > div > span').filter({hasText: /^Roles$/})).toBeVisible()
    await expect(page.getByRole('link', {name: 'Roles', exact: true}).first()).toBeVisible()
    const region = page.getByRole('region', {name: 'Support', exact: true})
    await region.getByLabel('Description').fill('Retained draft')
    await region.getByRole('button', {name: 'Save role', exact: true}).click()
    await expect(region.getByRole('alert')).toContainText('Conflict')
    await expect(region.getByLabel('Description')).toHaveValue('Retained draft')
    await setCheckbox(page, 'legacy.read (absent from current catalog)', false)
    await region.getByRole('button', {name: 'Save permissions', exact: true}).click()
    const dialog = page.getByRole('dialog', {name: 'Replace permissions?'})
    await expect(dialog).toContainText('Full replacement: (empty set)')
    await expect(dialog).toContainText('Removals: legacy.read')
    await dialog.getByRole('button', {name: 'Cancel'}).click()
    expect(writes).toHaveLength(1)
    error = 0
    await region.getByRole('button', {name: 'Save permissions', exact: true}).click()
    await page.getByRole('dialog').getByRole('button', {name: 'Confirm', exact: true}).click()
    await expect(region.getByText(/Permissions saved/)).toBeVisible()
    expect(writes[1]).toEqual({method: 'PUT', body: {permissions: []}})
    await page.getByRole('link', {name: 'Permissions', exact: true}).first().click()
    await expect(page.getByText('Read-only permission catalog')).toBeVisible()
    await expect(page.getByText('Read content', {exact: true})).toBeVisible()
    await expect(page.getByRole('button', {name: /Create permission|Delete permission/})).toHaveCount(0)
    auth.permissions = []
    await page.goto('/roles')
    await expect(page.getByRole('alert')).toContainText('do not have permission')
    await expect(page.getByRole('region')).toHaveCount(0)
})

test('a03-3 production same-identity403 retention and forbidden portal removal', async ({
    page,
    context,
    auth,
}) => {
    auth.authenticated = true
    auth.permissions = ['roles.read', 'roles.manage']
    const role = {
        id: 'custom',
        name: 'Support',
        description: 'Original',
        permissions: [],
        is_system: false,
        created_at: '',
        updated_at: '',
    }
    let writes = 0
    await context.route(
        (url) => url.pathname === '/api/v1/permissions' || url.pathname.startsWith('/api/v1/roles'),
        async (route) => {
            const method = route.request().method()
            if (method === 'GET')
                await route.fulfill({
                    json: {
                        data: route.request().url().endsWith('/permissions')
                            ? [{name: 'content.read', description: 'Read content'}]
                            : [role],
                    },
                })
            else {
                writes++
                await route.fulfill({status: 403, json: {error: {code: 'FORBIDDEN', message: 'Forbidden'}}})
            }
        },
    )
    await page.goto('/roles')
    const region = page.getByRole('region', {name: 'Support', exact: true})
    await region.getByLabel('Description').fill('Retain after revalidation')
    await region.getByRole('button', {name: 'Save role', exact: true}).click()
    await expect(region.getByRole('alert')).toContainText('draft is retained')
    await expect(region.getByLabel('Description')).toHaveValue('Retain after revalidation')
    expect(writes).toBe(1)
    await region.getByRole('button', {name: 'Delete role', exact: true}).click()
    await expect(page.getByRole('dialog')).toBeVisible()
    auth.permissions = []
    await page.goto('/roles')
    await expect(page.getByRole('alert')).toContainText('do not have permission')
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await expect(page.getByRole('region')).toHaveCount(0)
})

test('a03-3 production guest, empty list and custom role create/rename/delete lifecycle', async ({
    page,
    context,
    auth,
}) => {
    type Role = {
        id: string
        name: string
        description: string
        is_system: boolean
        permissions: string[]
        created_at: string
        updated_at: string
    }
    let roles: Role[] = []
    const writes: {method: string; body: unknown}[] = []
    let reads = 0
    await context.route(
        (url) => url.pathname === '/api/v1/permissions' || url.pathname.startsWith('/api/v1/roles'),
        async (route) => {
            const request = route.request(),
                method = request.method()
            if (method === 'GET') {
                reads++
                await route.fulfill({json: {data: request.url().endsWith('/permissions') ? [] : roles}})
                return
            }
            expect(request.headers()['x-csrf-token']).toBe('fixture-csrf')
            const body = request.postData() ? request.postDataJSON() : undefined
            writes.push({method, body})
            if (method === 'POST') {
                const created = {
                    id: 'created',
                    name: body.name,
                    description: body.description ?? '',
                    is_system: false,
                    permissions: [],
                    created_at: 'created',
                    updated_at: 'updated',
                }
                roles.push(created)
                await route.fulfill({status: 201, json: {data: created}})
            } else if (method === 'PATCH') {
                Object.assign(roles[0], body)
                await route.fulfill({json: {data: roles[0]}})
            } else if (method === 'DELETE') {
                roles = []
                await route.fulfill({status: 204})
            } else throw new Error('Unexpected lifecycle mutation')
        },
    )
    await page.goto('/roles')
    await expect(page).toHaveURL('/auth/login')
    expect(reads).toBe(0)
    auth.authenticated = true
    auth.permissions = ['roles.read', 'roles.manage']
    await page.goto('/roles')
    await expect(page.getByText('No roles.', {exact: true})).toBeVisible()
    await page.getByRole('button', {name: 'New role', exact: true}).click()
    const create = page.getByRole('region', {name: 'New role', exact: true})
    await create.getByLabel('Name', {exact: true}).fill('Support')
    await create.getByRole('button', {name: 'Create role', exact: true}).click()
    const region = page.getByRole('region', {name: 'Support', exact: true})
    await expect(region).toBeVisible()
    expect(writes[0]).toEqual({method: 'POST', body: {name: 'Support'}})
    await region.getByLabel('Name', {exact: true}).fill('Renamed')
    await region.getByRole('button', {name: 'Save role', exact: true}).click()
    const renamed = page.getByRole('region', {name: 'Renamed', exact: true})
    await expect(renamed.getByText('Changes saved.', {exact: true})).toBeVisible()
    expect(writes[1]).toEqual({method: 'PATCH', body: {name: 'Renamed'}})
    await renamed.getByRole('button', {name: 'Delete role', exact: true}).click()
    const dialog = page.getByRole('dialog', {name: 'Delete role?', exact: true})
    await expect(dialog).toContainText('Delete Renamed?')
    await dialog.getByRole('button', {name: 'Confirm', exact: true}).click()
    await expect(page.getByText('No roles.', {exact: true})).toBeVisible()
    expect(writes[2]).toEqual({method: 'DELETE', body: undefined})
})
