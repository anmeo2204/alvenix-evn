import {spawnSync} from 'node:child_process'
import {test, expect} from '@playwright/test'

const schema = process.env.ADMIN_INTEGRATION_SCHEMA ?? ''
const email = process.env.ADMIN_INTEGRATION_EMAIL ?? ''
const password = process.env.ADMIN_INTEGRATION_PASSWORD ?? ''
const user = process.env.ADMIN_INTEGRATION_DB_USER ?? ''
function sql(statement: string): string {
    if (!/^admin_acceptance_[a-f0-9]{24}$/.test(schema) || email !== `${schema}@example.test` || !user) {
        throw new Error('BLOCKED run-owned database inputs required')
    }
    function execute(input: string) {
        const result = spawnSync('psql', ['-X', '-w', '-qAt', '-v', 'ON_ERROR_STOP=1'], {
            env: process.env,
            input,
            encoding: 'utf8',
            timeout: 15_000,
        })
        if (result.status !== 0) throw new Error('Run SQL failed (output hidden)')
        return result.stdout.trim()
    }
    if (
        execute(
            "SELECT current_schema() || ':' || current_setting('search_path') || ':' || " +
                '(SELECT pg_get_userbyid(nspowner) FROM pg_namespace WHERE nspname=current_schema())',
        ) !== `${schema}:${schema}:${user}`
    ) {
        throw new Error('BLOCKED schema ownership/search_path mismatch')
    }
    return execute(statement)
}
function permissions(granted: boolean) {
    sql(
        "DELETE FROM role_permissions WHERE role_id=(SELECT id FROM roles WHERE name='acceptance');" +
            (granted
                ? "INSERT INTO role_permissions SELECT r.id,p.id FROM roles r CROSS JOIN permissions p WHERE r.name='acceptance' AND p.name IN ('categories.read','categories.create')"
                : ''),
    )
}

test('C1-C7 real login/reload/permissions/CSRF/Origin/logout/expiry; zero API mocks', async ({
    page,
    context,
}) => {
    let meRequests = 0
    page.on('request', (request) => {
        if (new URL(request.url()).pathname === '/api/v1/auth/me') meRequests++
    })
    await page.goto('/__acceptance/categories')
    await expect(page).toHaveURL('/auth/login')
    async function login() {
        await page.getByLabel('Email address').fill(email)
        await page.getByLabel('Password', {exact: true}).fill(password)
        await page.getByRole('button', {name: 'Sign in', exact: true}).click()
    }
    await login()
    await expect(page.getByRole('alert')).toContainText('do not have permission')
    const initial = meRequests
    await page.reload()
    await expect(page.getByRole('alert')).toContainText('do not have permission')
    expect(meRequests).toBeGreaterThan(initial)
    // Direct browser request bypasses the UI gate; Backend must independently refuse it.
    expect(await page.evaluate(async () => (await fetch('/api/v1/categories')).status)).toBe(403)
    expect(sql('SELECT count(*) FROM categories')).toBe('0')
    permissions(true)
    await page.getByRole('button', {name: 'Refresh permissions'}).click()
    await expect(page.getByText('Categories loaded')).toBeVisible()
    await expect(page.getByText('Categories menu')).toBeVisible()
    // Normal successful mutation uses the real client and browser-managed Origin/cookies/CSRF.
    await page.getByRole('button', {name: 'Create category'}).click()
    await expect(page.getByText('Category created')).toBeVisible()
    expect(sql("SELECT count(*) FROM categories WHERE slug='acceptance-category'")).toBe('1')
    const csrf = await page.evaluate(
        async () =>
            ((await (await fetch('/api/v1/auth/me')).json()) as {data: {csrf_token: string}}).data.csrf_token,
    )
    for (const token of [null, 'incorrect']) {
        const result = await page.evaluate(async (token) => {
            const response = await fetch('/api/v1/categories', {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                    ...(token === null ? {} : {'X-CSRF-Token': token}),
                },
                body: JSON.stringify({name: 'Rejected', slug: 'rejected'}),
            })
            return {
                status: response.status,
                error: ((await response.json()) as {error: {code: string; message: string}}).error,
            }
        }, token)
        expect(result).toEqual({status: 403, error: {code: 'FORBIDDEN', message: 'CSRF validation failed'}})
        expect(sql('SELECT count(*) FROM categories')).toBe('1')
    }
    // context.request shares browser cookies and can send an intentionally forged Origin.
    const wrongOrigin = await context.request.post('/api/v1/categories', {
        headers: {Origin: 'http://127.0.0.1:1', 'X-CSRF-Token': csrf},
        data: {name: 'Rejected origin', slug: 'rejected-origin'},
    })
    expect(wrongOrigin.status()).toBe(403)
    expect((await wrongOrigin.json()).error).toEqual({code: 'FORBIDDEN', message: 'Origin not allowed'})
    expect(sql('SELECT count(*) FROM categories')).toBe('1')
    // Exercise classified CSRF through the real client by rotating only the run session's token.
    sql(
        "UPDATE sessions SET csrf_token=repeat('x',43) WHERE user_id=(SELECT id FROM users WHERE email='" +
            email +
            "')",
    )
    const beforeCsrf = meRequests
    await page.getByRole('button', {name: 'Create category'}).click()
    await expect(page.getByText('csrf: CSRF validation failed')).toBeVisible()
    expect(meRequests).toBe(beforeCsrf)
    expect(sql('SELECT count(*) FROM categories')).toBe('1')
    await page.getByRole('button', {name: 'Refresh permissions'}).click()
    await expect(page.getByText('Categories loaded')).toBeVisible()
    permissions(false)
    // Permission-related 403 refreshes live authority without replaying this POST.
    const beforeRevoke = meRequests
    await page.getByRole('button', {name: 'Create category'}).click()
    await expect(page.getByRole('alert')).toContainText('do not have permission')
    expect(meRequests).toBe(beforeRevoke + 1)
    await expect(page.getByText('Categories menu')).toHaveCount(0)
    await expect(page.getByRole('button', {name: 'Create category'})).toHaveCount(0)
    expect(sql('SELECT count(*) FROM categories')).toBe('1')
    expect(await page.evaluate(async () => (await fetch('/api/v1/categories')).status)).toBe(403)
    permissions(true)
    await page.getByRole('button', {name: 'Refresh permissions'}).click()
    await expect(page.getByText('Categories loaded')).toBeVisible()
    await page.getByRole('button', {name: 'Logout', exact: true}).click()
    await expect(page).toHaveURL('/auth/login')
    expect(await page.evaluate(async () => (await fetch('/api/v1/auth/me')).status)).toBe(401)
    await login()
    await expect(page.getByText('Categories loaded')).toBeVisible()
    sql(
        "UPDATE sessions SET created_at=now()-interval '2 hours', expires_at=now()-interval '1 hour' " +
            "WHERE user_id=(SELECT id FROM users WHERE email='" +
            email +
            "')",
    )
    // Current-session 401 from an ordinary protected request causes the login requirement.
    await page.getByRole('button', {name: 'Create category'}).click()
    await expect(page).toHaveURL('/auth/login')
    await expect(page.getByRole('heading', {name: 'Protected categories'})).toHaveCount(0)
})
