import {randomBytes} from 'node:crypto'
import {setCheckbox} from '../checkbox'
import {test, expect, type APIRequestContext, type BrowserContext, type Page} from '@playwright/test'

const schema = process.env.ADMIN_INTEGRATION_SCHEMA ?? ''
const origin = `http://127.0.0.1:${process.env.ADMIN_INTEGRATION_WEB_PORT}`
function actor(name: string) {
    const email = process.env[`ADMIN_USERS_${name}_EMAIL`] ?? ''
    const password = process.env[`ADMIN_USERS_${name}_PASSWORD`] ?? ''
    if (!/^admin_acceptance_[a-f0-9]{24}$/.test(schema) || !email.startsWith(`${schema}-`) || !password)
        throw new Error('BLOCKED run-owned Users actors required')
    return {email, password}
}
async function login(request: APIRequestContext, email: string, password: string, expected = 200) {
    const response = await request.post('/api/v1/auth/login', {
        headers: {Origin: origin},
        data: {email, password},
    })
    expect(response.status()).toBe(expected)
    if (expected !== 200) return ''
    return (await response.json()).data.csrf_token as string
}
async function identity(request: APIRequestContext) {
    const response = await request.get('/api/v1/auth/me')
    expect(response.status()).toBe(200)
    return (await response.json()).data as {user: {id: string}; csrf_token: string}
}
async function uiLogin(page: Page, email: string, password: string) {
    await page.goto('/users')
    await expect(page).toHaveURL('/auth/login')
    await page.getByLabel('Email address').fill(email)
    await page.getByLabel('Password', {exact: true}).fill(password)
    await page.getByRole('button', {name: 'Sign in', exact: true}).click()
    await expect(page.getByLabel('Search users')).toBeVisible()
}
type ConfirmationTitle =
    'Save account changes?' | 'Reset password?' | 'Replace role assignments?' | 'Revoke all sessions?'

async function confirm(page: Page, title: ConfirmationTitle) {
    const dialog = page.getByRole('dialog', {name: title, exact: true})
    await expect(dialog).toBeVisible()
    const button = dialog.getByRole('button', {name: 'Confirm', exact: true})
    await expect(button).toBeEnabled()
    await button.click()
    // Completion includes the exit animation; no previous dialog may overlap
    // the next action. Permission loss/self-revoke may instead unmount the route.
    await expect(page.getByRole('dialog')).toHaveCount(0)
}
async function saved(page: Page, section: 'account' | 'roles') {
    const scope = section === 'roles' ? page.getByRole('region', {name: 'Roles', exact: true}) : page
    await expect(scope.getByText('Changes saved.', {exact: true})).toBeVisible()
}
async function revoked(...contexts: BrowserContext[]) {
    for (const c of contexts) expect((await c.request.get('/api/v1/auth/me')).status()).toBe(401)
}

test('C1-C5 real Users lifecycle, two-session revocation, assignment and independent Backend authority', async ({
    page,
    context,
    browser,
}) => {
    test.setTimeout(150_000)
    const admin = actor('ADMIN')
    const developer = actor('DEVELOPER')
    const sessions: BrowserContext[] = []
    async function session() {
        const c = await browser.newContext({baseURL: origin, serviceWorkers: 'block'})
        sessions.push(c)
        return c
    }
    const email = `${schema}-created@example.test`
    const changedEmail = `${schema}-changed@example.test`
    const statusEmail = `${schema}-status@example.test`
    const password = randomBytes(24).toString('base64url')
    const replacement = randomBytes(24).toString('base64url')
    try {
        await uiLogin(page, admin.email, admin.password)
        await page.goto('/users/new')
        await page.getByLabel('Email', {exact: true}).fill(email)
        await page.getByLabel('Password', {exact: true}).fill(password)
        await page.getByRole('button', {name: 'Create user', exact: true}).click()
        await expect(page).toHaveURL(/\/users\/[a-f0-9-]+$/)
        const targetId = new URL(page.url()).pathname.split('/').at(-1)!
        await expect(page.getByText('Current assignments: None', {exact: true})).toBeVisible()
        const first = await session(),
            second = await session()
        await login(first.request, email, password)
        await login(second.request, email, password)
        await page.getByLabel('Email', {exact: true}).fill(changedEmail)
        await page.getByRole('button', {name: 'Save changes', exact: true}).click()
        await confirm(page, 'Save account changes?')
        await saved(page, 'account')
        await revoked(first, second)
        await login(first.request, email, password, 401)
        await login(first.request, changedEmail, password)
        await login(second.request, changedEmail, password)
        await page.getByLabel('Password', {exact: true}).fill(replacement)
        await page.getByRole('button', {name: 'Reset password', exact: true}).click()
        await confirm(page, 'Reset password?')
        await saved(page, 'account')
        await revoked(first, second)
        await login(first.request, changedEmail, password, 401)
        // The real limiter counts all attempts: changedEmail has used 3 of 5
        // (two sessions and old-password denial). Give the status phase its own
        // run-owned email on this same target; no extra logins/IP budget needed.
        // Password-reset revocation and old-password denial were proved above.
        await page.getByLabel('Email', {exact: true}).fill(statusEmail)
        await page.getByRole('button', {name: 'Save changes', exact: true}).click()
        await confirm(page, 'Save account changes?')
        await saved(page, 'account')
        await revoked(first, second)
        await login(first.request, statusEmail, replacement)
        await login(second.request, statusEmail, replacement)
        await setCheckbox(page, 'Active', false)
        await page.getByRole('button', {name: 'Save changes', exact: true}).click()
        await confirm(page, 'Save account changes?')
        await saved(page, 'account')
        await revoked(first, second)
        await login(first.request, statusEmail, replacement, 401)
        await setCheckbox(page, 'Active', true)
        await page.getByRole('button', {name: 'Save changes', exact: true}).click()
        await confirm(page, 'Save account changes?')
        await saved(page, 'account')
        await revoked(first, second)
        await login(first.request, statusEmail, replacement)
        // Full replacement through the actual picker then live readback.
        await setCheckbox(page, 'viewer', true)
        await page.getByRole('button', {name: 'Save roles', exact: true}).click()
        await confirm(page, 'Replace role assignments?')
        await saved(page, 'roles')
        await setCheckbox(page, 'editor', true)
        await page.getByRole('button', {name: 'Save roles', exact: true}).click()
        await confirm(page, 'Replace role assignments?')
        await saved(page, 'roles')
        const roles = await (await context.request.get(`/api/v1/users/${targetId}/roles`)).json()
        expect(roles.data.map((r: {name: string}) => r.name).sort()).toEqual(['editor', 'viewer'])
        // Backend denies independently of UI controls, DTO flags and snapshot permissions.
        const adminMe = await identity(context.request)
        const headers = {Origin: origin, 'X-CSRF-Token': adminMe.csrf_token}
        expect(
            (
                await context.request.patch(`/api/v1/users/${adminMe.user.id}`, {
                    headers,
                    data: {email: changedEmail},
                })
            ).status(),
        ).toBe(403)
        expect(
            (
                await context.request.put(`/api/v1/users/${adminMe.user.id}/password`, {
                    headers,
                    data: {password: replacement},
                })
            ).status(),
        ).toBe(403)
        expect(
            (
                await context.request.patch(`/api/v1/users/${adminMe.user.id}`, {
                    headers,
                    data: {active: false},
                })
            ).status(),
        ).toBe(403)
        expect(
            (
                await context.request.put(`/api/v1/users/${adminMe.user.id}/roles`, {
                    headers,
                    data: {roles: []},
                })
            ).status(),
        ).toBe(403)
        const protectedContext = await session()
        await login(protectedContext.request, developer.email, developer.password)
        const protectedId = (await identity(protectedContext.request)).user.id
        for (const [suffix, method, data] of [
            ['', 'PATCH', {active: false}],
            ['', 'PATCH', {email: changedEmail}],
            ['/password', 'PUT', {password: replacement}],
            ['/sessions', 'DELETE', undefined],
            ['/roles', 'PUT', {roles: []}],
        ] as const) {
            expect(
                (
                    await context.request.fetch(`/api/v1/users/${protectedId}${suffix}`, {
                        method,
                        headers,
                        data,
                    })
                ).status(),
            ).toBe(403)
        }
        expect(
            (
                await context.request.patch(`/api/v1/users/${targetId}`, {
                    headers: {Origin: origin},
                    data: {active: false},
                })
            ).status(),
        ).toBe(403)
        expect(
            (
                await context.request.patch(`/api/v1/users/${targetId}`, {
                    headers: {...headers, Origin: 'http://127.0.0.1:1'},
                    data: {active: false},
                })
            ).status(),
        ).toBe(403)
        const catalog = (await (await context.request.get('/api/v1/roles')).json()).data as {
            id: string
            name: string
        }[]
        const developerRole = catalog.find((r) => r.name.toLowerCase() === 'developer')
        expect(developerRole).toBeDefined()
        expect(
            (
                await context.request.put(`/api/v1/users/${targetId}/roles`, {
                    headers,
                    data: {roles: [developerRole!.id]},
                })
            ).status(),
        ).toBe(403)
        const unprivileged = await session()
        const categoryEmail = process.env.ADMIN_INTEGRATION_EMAIL ?? ''
        const categoryPassword = process.env.ADMIN_INTEGRATION_PASSWORD ?? ''
        const unprivilegedToken = await login(unprivileged.request, categoryEmail, categoryPassword)
        expect((await unprivileged.request.get('/api/v1/users')).status()).toBe(403)
        expect(
            (
                await unprivileged.request.patch(`/api/v1/users/${targetId}`, {
                    headers: {Origin: origin, 'X-CSRF-Token': unprivilegedToken},
                    data: {active: false},
                })
            ).status(),
        ).toBe(403)
        // Real stale permission snapshot: remove actor assignment using the developer API.
        const devMe = await identity(protectedContext.request)
        const devHeaders = {Origin: origin, 'X-CSRF-Token': devMe.csrf_token}
        const actorRoles = (
            await (await context.request.get(`/api/v1/users/${adminMe.user.id}/roles`)).json()
        ).data as {id: string}[]
        expect(
            (
                await protectedContext.request.put(`/api/v1/users/${adminMe.user.id}/roles`, {
                    headers: devHeaders,
                    data: {roles: []},
                })
            ).status(),
        ).toBe(200)
        let writes = 0
        const countWrites = (request: import('@playwright/test').Request) => {
            if (request.method() === 'PUT' && request.url().endsWith(`/users/${targetId}/roles`)) writes++
        }
        page.on('request', countWrites)
        await setCheckbox(page, 'viewer', false)
        await page.getByRole('button', {name: 'Save roles', exact: true}).click()
        await confirm(page, 'Replace role assignments?')
        await expect(page.getByRole('alert')).toContainText('do not have permission')
        expect(writes).toBe(1)
        page.off('request', countWrites)
        expect(
            (
                await protectedContext.request.put(`/api/v1/users/${adminMe.user.id}/roles`, {
                    headers: devHeaders,
                    data: {roles: actorRoles.map((r) => r.id)},
                })
            ).status(),
        ).toBe(200)
        await page.reload()
        await expect(page.getByLabel('Email', {exact: true})).toBeVisible()
        const otherAdmin = await session()
        await login(otherAdmin.request, admin.email, admin.password)
        await page.goto(`/users/${adminMe.user.id}`)
        await page.getByRole('button', {name: 'Revoke all sessions', exact: true}).click()
        await confirm(page, 'Revoke all sessions?')
        await expect(page).toHaveURL('/auth/login')
        await revoked(context, otherAdmin)
    } finally {
        await Promise.all(sessions.map((c) => c.close()))
    }
})

test('C4-C5 isolated final developer actor cannot deactivate or unassign the sole active system admin', async ({
    page,
    context,
    browser,
}) => {
    const developer = actor('DEVELOPER'),
        admin = actor('ADMIN'),
        sole = actor('SOLE')
    const target = await browser.newContext({baseURL: origin, serviceWorkers: 'block'})
    const ordinary = await browser.newContext({baseURL: origin, serviceWorkers: 'block'})
    try {
        await login(target.request, sole.email, sole.password)
        const soleId = (await identity(target.request)).user.id
        await login(ordinary.request, admin.email, admin.password)
        const adminId = (await identity(ordinary.request)).user.id
        await uiLogin(page, developer.email, developer.password)
        const me = await identity(context.request)
        expect(
            (
                await context.request.patch(`/api/v1/users/${adminId}`, {
                    headers: {Origin: origin, 'X-CSRF-Token': me.csrf_token},
                    data: {active: false},
                })
            ).status(),
        ).toBe(200)
        await page.goto(`/users/${soleId}`)
        await setCheckbox(page, 'Active', false)
        await page.getByRole('button', {name: 'Save changes', exact: true}).click()
        await confirm(page, 'Save account changes?')
        await expect(page.getByRole('alert')).toContainText('Conflict')
        expect((await (await context.request.get(`/api/v1/users/${soleId}`)).json()).data.active).toBe(true)
        expect((await target.request.get('/api/v1/auth/me')).status()).toBe(200)
        await page.reload()
        await setCheckbox(page, 'admin', false)
        await page.getByRole('button', {name: 'Save roles', exact: true}).click()
        await confirm(page, 'Replace role assignments?')
        await expect(page.getByRole('alert')).toContainText('Conflict')
        await expect(page.getByText('Changes saved.', {exact: true})).toHaveCount(0)
        expect(
            (await (await context.request.get(`/api/v1/users/${soleId}/roles`)).json()).data.map(
                (r: {name: string}) => r.name,
            ),
        ).toContain('admin')
        expect((await context.request.get('/api/v1/auth/me')).status()).toBe(200)
        expect((await target.request.get('/api/v1/auth/me')).status()).toBe(200)
    } finally {
        await target.close()
        await ordinary.close()
    }
})
