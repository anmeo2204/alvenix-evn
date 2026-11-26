import {test, expect} from './fixtures'

for (const path of ['/roles', '/permissions']) {
    for (const access of ['guest', 'denied', 'manage alone', 'read'] as const) {
        test(`a03 integration production ${path}: ${access}`, async ({page, context, auth}) => {
            auth.authenticated = access !== 'guest'
            auth.permissions =
                access === 'read' ? ['roles.read'] : access === 'manage alone' ? ['roles.manage'] : []
            const calls = {roles: 0, permissions: 0}
            await context.route(
                (url) => url.pathname === '/api/v1/roles' || url.pathname === '/api/v1/permissions',
                async (route) => {
                    expect(route.request().method()).toBe('GET')
                    const key = new URL(route.request().url()).pathname.endsWith('/roles')
                        ? 'roles'
                        : 'permissions'
                    calls[key]++
                    await route.fulfill({json: {data: []}})
                },
            )
            await page.goto(path)
            if (access === 'guest') {
                await expect(page).toHaveURL('/auth/login')
                await expect(page.getByLabel('Email address')).toBeVisible()
            } else if (access !== 'read') {
                await expect(page).toHaveURL(path)
                await expect(page.getByRole('alert')).toContainText('do not have permission')
            } else {
                await expect(
                    page.getByText(path === '/roles' ? 'No roles.' : 'No permissions.', {exact: true}),
                ).toBeVisible()
                const navigation = page.getByRole('navigation', {name: 'Main', exact: true})
                await expect(navigation.getByRole('link', {name: 'Home', exact: true}).first()).toBeVisible()
                for (const name of ['Roles', 'Permissions']) {
                    const link = navigation.getByRole('link', {name, exact: true})
                    await expect(link).toHaveCount(1)
                    await expect(link).toBeVisible()
                }
            }
            if (access !== 'read') {
                await expect(page.locator('.page-header')).toHaveCount(0)
                await expect(page.getByText('Read-only permission catalog', {exact: true})).toHaveCount(0)
                for (const name of ['Roles', 'Permissions']) {
                    await expect(page.getByRole('link', {name, exact: true})).toHaveCount(0)
                }
            }
            // These production routes run under Vite dev with the root StrictMode:
            // useRoleLoad aborts the first effect request before replaying it. The
            // fixture may intercept that aborted GET as well as the successful GET.
            for (const endpoint of ['roles', 'permissions'] as const) {
                const allowed = access === 'read' && (endpoint === 'permissions' || path === '/roles')
                if (allowed) {
                    await expect.poll(() => calls[endpoint]).toBeGreaterThan(0)
                    expect(calls[endpoint]).toBeLessThanOrEqual(2)
                } else {
                    await expect.poll(() => calls[endpoint]).toBe(0)
                }
            }
        })
    }
}
