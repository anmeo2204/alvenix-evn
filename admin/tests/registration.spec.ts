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
            const expectedRoles = access === 'read' && path === '/roles' ? 1 : 0
            await expect.poll(() => calls.roles).toBe(expectedRoles)
            await expect.poll(() => calls.permissions).toBe(access === 'read' ? 1 : 0)
        })
    }
}
