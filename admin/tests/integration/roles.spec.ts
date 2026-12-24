import {test, expect, type APIRequestContext, type Page} from '@playwright/test'

const schema = process.env.ADMIN_INTEGRATION_SCHEMA ?? ''
const origin = `http://127.0.0.1:${process.env.ADMIN_INTEGRATION_WEB_PORT}`
type Role = {id: string; name: string; description: string; permissions: string[]; is_system: boolean}
function actor(name: string) {
    const email = process.env[`ADMIN_ROLES_${name}_EMAIL`] ?? '',
        password = process.env[`ADMIN_ROLES_${name}_PASSWORD`] ?? ''
    if (!/^admin_acceptance_[a-f0-9]{24}$/.test(schema) || !email.startsWith(`${schema}-roles-`) || !password)
        throw new Error('BLOCKED dedicated run-owned Roles actors required')
    return {email, password}
}
async function login(request: APIRequestContext, name: string) {
    const r = await request.post('/api/v1/auth/login', {headers: {Origin: origin}, data: actor(name)})
    expect(r.status()).toBe(200)
    return me(request)
}
async function me(request: APIRequestContext) {
    const r = await request.get('/api/v1/auth/me')
    expect(r.status()).toBe(200)
    return (await r.json()).data as {user: {id: string}; csrf_token: string; permissions: string[]}
}
async function roles(request: APIRequestContext): Promise<Role[]> {
    const r = await request.get('/api/v1/roles')
    expect(r.status()).toBe(200)
    return (await r.json()).data
}
async function confirm(page: Page, title: string) {
    const dialog = page.getByRole('dialog', {name: title, exact: true})
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', {name: 'Confirm', exact: true}).click()
    await expect(page.getByRole('dialog')).toHaveCount(0)
}

test('a03-3 C1-C5 real lifecycle, same-session effective permissions, live denial and direct Backend protections', async ({
    page,
    context,
    browser,
}) => {
    test.setTimeout(150_000)
    const target = await browser.newContext({baseURL: origin, serviceWorkers: 'block'})
    const developer = await browser.newContext({baseURL: origin, serviceWorkers: 'block'})
    for (const current of [context, target, developer]) {
        // BrowserContext and its APIRequestContext share this finite default.
        current.setDefaultTimeout(10_000)
        current.setDefaultNavigationTimeout(10_000)
    }
    let id: string | undefined, heldId: string | undefined
    let headers: Record<string, string> = {}
    let targetId = ''
    let managerRoleId = ''
    try {
        const manager = actor('MANAGER')
        await page.goto('/roles')
        await page.getByLabel('Email address').fill(manager.email)
        await page.getByLabel('Password', {exact: true}).fill(manager.password)
        await page.getByRole('button', {name: 'Sign in', exact: true}).click()
        await expect(page.locator('.page-header > div > span').filter({hasText: /^Roles$/})).toBeVisible()
        // The harness renders filtered production menu entries and appRoutes only.
        await expect(page.getByRole('link', {name: 'Roles', exact: true})).toHaveCount(1)
        await expect(page.getByRole('link', {name: 'Permissions', exact: true})).toHaveCount(1)
        const managerMe = await me(context.request)
        managerRoleId = (await roles(context.request)).find((r) => r.name === 'roles-acceptance-manager')!.id
        headers = {Origin: origin, 'X-CSRF-Token': managerMe.csrf_token}
        // categories.read: the manager grants it below, and may only grant what it holds.
        expect([...managerMe.permissions].sort()).toEqual([
            'categories.read',
            'roles.manage',
            'roles.read',
            'users.roles.manage',
            'users.roles.read',
        ])
        const initialAssignments = await context.request.get(`/api/v1/users/${managerMe.user.id}/roles`)
        expect(initialAssignments.status()).toBe(200)
        expect((await initialAssignments.json()).data.map((r: Role) => r.id)).toEqual([managerRoleId])
        const targetMe = await login(target.request, 'TARGET')
        targetId = targetMe.user.id
        const developerMe = await login(developer.request, 'DEVELOPER')
        const devHeaders = {Origin: origin, 'X-CSRF-Token': developerMe.csrf_token}
        const catalogResponse = await developer.request.get('/api/v1/permissions')
        expect(catalogResponse.status()).toBe(200)
        const catalogNames = (await catalogResponse.json()).data.map((p: {name: string}) => p.name)
        expect([...developerMe.permissions].sort()).toEqual([...catalogNames].sort())
        expect(targetMe.permissions).toEqual([])
        // No system-admin assignments are added, removed or deactivated in this spec.
        await page.getByRole('button', {name: 'New role', exact: true}).click()
        const create = page.getByRole('region', {name: 'New role', exact: true})
        const name = `${schema}-support`
        await create.getByLabel('Name', {exact: true}).fill(name)
        await create.getByLabel('Description', {exact: true}).fill('Roles real integration')
        await create.getByRole('button', {name: 'Create role', exact: true}).click()
        const region = page.getByRole('region', {name, exact: true})
        await expect(region).toBeVisible()
        id = (await roles(context.request)).find((r) => r.name === name)!.id
        // Creating opens the role's detail page (/roles/:id), on the Permissions tab.
        await expect(page).toHaveURL(`/roles/${id}`)
        await region.getByRole('tab', {name: 'Info', exact: true}).click()
        await region.getByLabel('Description', {exact: true}).fill('Changed description')
        await region.getByRole('button', {name: 'Save role', exact: true}).click()
        await expect(region.getByText('Changes saved.', {exact: true})).toBeVisible()
        expect((await roles(context.request)).find((r) => r.id === id)?.description).toBe(
            'Changed description',
        )
        await region.getByRole('tab', {name: /^Permissions/}).click()
        const readCheckbox = region.getByRole('checkbox', {name: 'roles.read', exact: true})
        await test.step('Select custom role read permission', async () => {
            // `has` starts at each label; its inner locator must not include the region ancestor.
            await region
                .locator('label')
                .filter({has: page.getByRole('checkbox', {name: 'roles.read', exact: true})})
                .click()
            await expect(readCheckbox).toBeChecked()
        })
        await region.getByRole('button', {name: 'Save permissions', exact: true}).click()
        await confirm(page, 'Replace permissions?')
        expect((await roles(context.request)).find((r) => r.id === id)?.permissions).toEqual(['roles.read'])
        expect(
            (
                await context.request.put(`/api/v1/users/${targetId}/roles`, {headers, data: {roles: [id]}})
            ).status(),
        ).toBe(200)
        const before = await me(target.request)
        expect(before.user.id).toBe(targetMe.user.id)
        expect(before.permissions).toContain('roles.read')
        expect((await target.request.get('/api/v1/roles')).status()).toBe(200)
        const targetPage = await target.newPage()
        await targetPage.goto('/roles')
        await expect(
            targetPage.locator('.page-header > div > span').filter({hasText: /^Roles$/}),
        ).toBeVisible()
        await expect(targetPage.getByRole('button', {name: 'New role', exact: true})).toHaveCount(0)
        await targetPage.getByRole('link', {name: 'Permissions', exact: true}).click()
        await expect(targetPage.getByText('Read-only permission catalog')).toBeVisible()
        // Same existing target session gains another effective permission, then refreshes UI.
        const selected = region.getByRole('checkbox', {name: 'categories.read', exact: true})
        await test.step('Select live category grant', async () => {
            await region
                .locator('label')
                .filter({has: page.getByRole('checkbox', {name: 'categories.read', exact: true})})
                .click()
            await expect(selected).toBeChecked()
        })
        await region.getByRole('button', {name: 'Save permissions', exact: true}).click()
        await confirm(page, 'Replace permissions?')
        expect((await me(target.request)).permissions).toContain('categories.read')
        expect((await target.request.get('/api/v1/categories')).status()).toBe(200)
        await targetPage.getByRole('button', {name: 'Refresh permissions'}).click()
        await expect(targetPage.getByRole('link', {name: 'Categories menu'})).toBeVisible()
        // Direct Backend restrictions, including developer actor and legacy developer target.
        const baseline = await roles(context.request)
        const system = baseline.find((r) => r.name === 'admin')!
        const protectedRole = baseline.find((r) => r.name.toLowerCase() === 'developer')!
        expect(protectedRole.name).toBe('DeVeLoPeR')
        expect(protectedRole.is_system).toBe(false)
        for (const request of [context.request, developer.request]) {
            const h = request === context.request ? headers : devHeaders
            for (const protectedId of [system.id, protectedRole.id]) {
                for (const [method, suffix, data] of [
                    ['PATCH', '', {description: 'denied'}],
                    ['PUT', '/permissions', {permissions: []}],
                    ['DELETE', '', undefined],
                ] as const) {
                    expect(
                        (
                            await request.fetch(`/api/v1/roles/${protectedId}${suffix}`, {
                                method,
                                headers: h,
                                data,
                            })
                        ).status(),
                    ).toBe(403)
                }
            }
            expect(
                (await request.post('/api/v1/roles', {headers: h, data: {name: ' dEvElOpEr '}})).status(),
            ).toBe(409)
            expect(
                (
                    await request.patch(`/api/v1/roles/${id}`, {headers: h, data: {name: ' DeVeLoPeR '}})
                ).status(),
            ).toBe(409)
            for (const p of [
                'roles.manage',
                'users.roles.manage',
                'users.manage',
                'users.credentials.manage',
            ]) {
                const before = (await roles(request)).find((r) => r.id === id)!
                expect(
                    (
                        await request.put(`/api/v1/roles/${id}/permissions`, {
                            headers: h,
                            data: {permissions: [...before.permissions, p]},
                        })
                    ).status(),
                ).toBe(403) // only developer grants the protected permissions
                expect((await roles(request)).find((r) => r.id === id)).toEqual(before)
            }
        }
        expect(
            (await roles(context.request)).filter((r) => [system.id, protectedRole.id].includes(r.id)),
        ).toEqual(baseline.filter((r) => [system.id, protectedRole.id].includes(r.id)))
        const assignedBefore = (await roles(context.request)).find((r) => r.id === id)
        expect((await context.request.delete(`/api/v1/roles/${id}`, {headers})).status()).toBe(409)
        expect((await roles(context.request)).find((r) => r.id === id)).toEqual(assignedBefore)
        const heldResponse = await context.request.post('/api/v1/roles', {
            headers,
            data: {name: `${schema}-held`},
        })
        expect(heldResponse.status()).toBe(201)
        heldId = (await heldResponse.json()).data.id
        expect(
            (
                await developer.request.put(`/api/v1/users/${managerMe.user.id}/roles`, {
                    headers: devHeaders,
                    data: {roles: [managerRoleId, heldId]},
                })
            ).status(),
        ).toBe(200)
        const heldBefore = (await roles(context.request)).find((r) => r.id === heldId)
        expect(
            (
                await context.request.put(`/api/v1/roles/${heldId}/permissions`, {
                    headers,
                    data: {permissions: ['roles.read']},
                })
            ).status(),
        ).toBe(403)
        expect((await roles(context.request)).find((r) => r.id === heldId)).toEqual(heldBefore)
        expect(
            (
                await developer.request.put(`/api/v1/users/${managerMe.user.id}/roles`, {
                    headers: devHeaders,
                    data: {roles: [managerRoleId]},
                })
            ).status(),
        ).toBe(200)
        // Revoke read live while target retains its previous verified snapshot.
        expect(
            (
                await context.request.put(`/api/v1/roles/${id}/permissions`, {
                    headers,
                    data: {permissions: []},
                })
            ).status(),
        ).toBe(200)
        expect((await target.request.get('/api/v1/roles')).status()).toBe(403)
        expect((await target.request.get('/api/v1/permissions')).status()).toBe(403)
        expect((await me(target.request)).permissions).toEqual([])
        await targetPage.getByRole('button', {name: 'Refresh permissions'}).click()
        await expect(targetPage.getByRole('alert')).toContainText('do not have permission')
        await expect(targetPage.getByRole('link', {name: 'Roles', exact: true})).toHaveCount(0)
        await expect(targetPage.getByText('Read-only permission catalog')).toHaveCount(0)
        await targetPage.goto('/roles')
        await expect(targetPage.getByRole('alert')).toContainText('do not have permission')
        expect(
            (
                await context.request.put(`/api/v1/users/${targetId}/roles`, {headers, data: {roles: []}})
            ).status(),
        ).toBe(200)
        await region.getByRole('tab', {name: 'Info', exact: true}).click()
        await region.getByRole('button', {name: 'Delete role', exact: true}).click()
        await confirm(page, 'Delete role?')
        await expect(region).toHaveCount(0)
        await expect(page).toHaveURL('/roles')
        expect((await roles(context.request)).some((r) => r.id === id)).toBe(false)
        id = undefined
    } finally {
        for (const current of [context, target, developer]) current.setDefaultTimeout(5_000)
        try {
            // API cleanup is scoped to this test's custom IDs; runner owns full schema teardown.
            if (targetId && headers['X-CSRF-Token'])
                expect(
                    (
                        await context.request.put(`/api/v1/users/${targetId}/roles`, {
                            headers,
                            data: {roles: []},
                        })
                    ).status(),
                ).toBe(200)
            if (id)
                expect((await context.request.delete(`/api/v1/roles/${id}`, {headers})).status()).toBe(204)
            if (heldId) {
                const dm = await me(developer.request),
                    mm = await me(context.request)
                expect(
                    (
                        await developer.request.put(`/api/v1/users/${mm.user.id}/roles`, {
                            headers: {Origin: origin, 'X-CSRF-Token': dm.csrf_token},
                            data: {roles: [managerRoleId]},
                        })
                    ).status(),
                ).toBe(200)
                expect((await context.request.delete(`/api/v1/roles/${heldId}`, {headers})).status()).toBe(
                    204,
                )
            }
        } catch {
            // Record cleanup failure without replacing the original failed action/assertion.
            expect.soft(false, 'Roles API cleanup failed').toBe(true)
        } finally {
            const closed = await Promise.allSettled([target.close(), developer.close()])
            expect
                .soft(
                    closed.map((result) => result.status),
                    'Roles contexts closed',
                )
                .toEqual(['fulfilled', 'fulfilled'])
        }
    }
})
