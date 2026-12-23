import {rmSync} from 'node:fs'
import {tmpdir} from 'node:os'
import {join} from 'node:path'
import {crc32, deflateSync} from 'node:zlib'
import {test as base, expect, type Page} from '@playwright/test'

// Real API, real DB, no mocks. Runs as the run-owned system admin; sorts before session/users specs.
const schema = process.env.ADMIN_INTEGRATION_SCHEMA ?? ''
const origin = `http://127.0.0.1:${process.env.ADMIN_INTEGRATION_WEB_PORT}`
const email = process.env.ADMIN_USERS_ADMIN_EMAIL ?? ''
const password = process.env.ADMIN_USERS_ADMIN_PASSWORD ?? ''
const run = Math.random().toString(36).slice(2, 8)
const state = join(tmpdir(), `catalog-${schema}.json`)

// `page` here is a signed-in page; the saved session exists only after beforeAll.
const test = base.extend<{page: Page}>({
    page: async ({browser}, provide) => {
        const context = await browser.newContext({baseURL: origin, locale: 'en-US', storageState: state})
        await provide(await context.newPage())
        await context.close()
    },
})

// One login for the whole file: login is rate limited per IP and shared with the other specs.
test.beforeAll(async ({browser}) => {
    if (!/^admin_acceptance_[a-f0-9]{24}$/.test(schema) || !email.startsWith(`${schema}-`) || !password)
        throw new Error('BLOCKED run-owned admin actor required')
    const context = await browser.newContext({
        baseURL: origin,
        locale: 'en-US',
        storageState: {cookies: [], origins: []},
    })
    const page = await context.newPage()
    await page.goto('/auth/login')
    await page.getByLabel('Email address').fill(email)
    await page.getByLabel('Password', {exact: true}).fill(password)
    await page.getByRole('button', {name: 'Sign in', exact: true}).click()
    await expect(page).not.toHaveURL(/\/auth\/login/)
    await context.storageState({path: state})
    await context.close()
})

// session.spec expects zero categories: never leave ours behind, even after a failure.
test.afterAll(async ({browser}) => {
    const context = await browser.newContext({baseURL: origin, storageState: state})
    const csrf = (await (await context.request.get('/api/v1/auth/me')).json()).data.csrf_token as string
    for (const kind of ['categories', 'tags'] as const) {
        const list = await (await context.request.get(`/api/v1/${kind}`)).json()
        const items = (list.data.items ?? list.data) as {id: string; name: string}[]
        for (const item of items.filter((i) => i.name.includes(run)))
            await context.request.delete(`/api/v1/${kind}/${item.id}`, {headers: {'X-CSRF-Token': csrf}})
    }
    await context.close()
    rmSync(state, {force: true})
})

/** Valid solid-colour RGB PNG (chunks with correct CRC) for the upload validator. */
function pngFile(width: number, height: number): Buffer {
    const chunk = (type: string, data: Buffer) => {
        const head = Buffer.alloc(8)
        head.writeUInt32BE(data.length)
        head.write(type, 4, 'ascii')
        const tail = Buffer.alloc(4)
        tail.writeUInt32BE(crc32(Buffer.concat([head.subarray(4), data])))
        return Buffer.concat([head, data, tail])
    }
    const ihdr = Buffer.alloc(13)
    ihdr.writeUInt32BE(width, 0)
    ihdr.writeUInt32BE(height, 4)
    ihdr.set([8, 2, 0, 0, 0], 8)
    const row = Buffer.concat([Buffer.from([0]), Buffer.alloc(width * 3, 0x80)])
    return Buffer.concat([
        Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
        chunk('IHDR', ihdr),
        chunk('IDAT', deflateSync(Buffer.concat(Array(height).fill(row)))),
        chunk('IEND', Buffer.alloc(0)),
    ])
}

async function open(page: Page, path: string) {
    await page.goto(path)
    await expect(page).toHaveURL(path)
}

test('T1 guest is redirected to login for Content, Taxonomy and Media routes', async ({browser}) => {
    const context = await browser.newContext({baseURL: origin, storageState: {cookies: [], origins: []}})
    const page = await context.newPage()
    for (const path of ['/contents', '/categories', '/tags', '/media']) {
        await page.goto(path)
        await expect(page).toHaveURL('/auth/login')
    }
    await context.close()
})

test('T2 categories and tags: create, edit, delete through the UI', async ({page}) => {
    await open(page, '/categories')
    await page.getByRole('button', {name: 'New category'}).click()
    const form = page.getByRole('form', {name: 'New category'})
    await form.getByLabel('Name').fill(`Cat ${run}`)
    await form.getByLabel('Slug').fill(`cat-${run}`)
    await form.getByRole('button', {name: 'Save'}).click()
    await expect(page.getByRole('cell', {name: `Cat ${run}`, exact: true})).toBeVisible()

    await page.getByRole('button', {name: `Edit Cat ${run}`}).click()
    const edit = page.getByRole('form', {name: 'Edit category'})
    await edit.getByLabel('Name').fill(`Cat ${run} v2`)
    await edit.getByRole('button', {name: 'Save'}).click()
    await expect(page.getByRole('cell', {name: `Cat ${run} v2`, exact: true})).toBeVisible()

    await page.getByRole('button', {name: `Delete Cat ${run} v2`}).click()
    await page.getByRole('dialog', {name: 'Delete category?'}).getByRole('button', {name: 'Confirm'}).click()
    await expect(page.getByRole('cell', {name: `Cat ${run} v2`, exact: true})).toHaveCount(0)

    await open(page, '/tags')
    await page.getByRole('button', {name: 'New tag'}).click()
    const tag = page.getByRole('form', {name: 'New tag'})
    await tag.getByLabel('Name').fill(`Tag ${run}`)
    await tag.getByLabel('Slug').fill(`tag-${run}`)
    await tag.getByRole('button', {name: 'Save'}).click()
    await expect(page.getByRole('cell', {name: `Tag ${run}`, exact: true})).toBeVisible()
    await page.getByRole('button', {name: `Delete Tag ${run}`}).click()
    await page.getByRole('dialog', {name: 'Delete tag?'}).getByRole('button', {name: 'Confirm'}).click()
    await expect(page.getByRole('cell', {name: `Tag ${run}`, exact: true})).toHaveCount(0)
})

test('T3 content lifecycle: create, publish (public 200), unpublish (public 404), trash, restore', async ({
    page,
    request,
}) => {
    const slug = `post-${run}`
    await open(page, '/contents/new')
    await page.getByLabel('Title').fill(`Post ${run}`)
    await page.getByLabel('Slug').fill(slug)
    await page.getByRole('button', {name: 'Create content'}).click()
    await expect(page).toHaveURL(/\/contents\/[0-9a-f-]{36}$/)
    expect((await request.get(`/api/v1/public/contents/${slug}`)).status()).toBe(404)

    const lifecycle = page.getByRole('region', {name: 'Lifecycle'})
    await lifecycle.getByRole('button', {name: 'Publish', exact: true}).click()
    await expect(lifecycle.getByRole('button', {name: 'Unpublish'})).toBeVisible()
    await expect.poll(async () => (await request.get(`/api/v1/public/contents/${slug}`)).status()).toBe(200)

    await lifecycle.getByRole('button', {name: 'Unpublish'}).click()
    await expect(lifecycle.getByRole('button', {name: 'Publish', exact: true})).toBeVisible()
    expect((await request.get(`/api/v1/public/contents/${slug}`)).status()).toBe(404)

    await page.getByRole('button', {name: 'Delete', exact: true}).click()
    await page.getByRole('dialog', {name: 'Delete content?'}).getByRole('button', {name: 'Confirm'}).click()
    await open(page, '/contents/trash')
    await page.getByRole('button', {name: `Restore Post ${run}`}).click()
    await expect(page.getByText(`Restored Post ${run}.`)).toBeVisible()

    await open(page, '/contents')
    await expect(page.getByRole('link', {name: `Post ${run}`})).toBeVisible()
})

test('T4 media: upload, publish (public 200), unpublish (public 404), delete to trash', async ({
    page,
    request,
}) => {
    const png = pngFile(8, 8)
    const name = `img-${run}.png`
    await open(page, '/media')
    await page.getByLabel('Upload file').setInputFiles({name, mimeType: 'image/png', buffer: png})
    await expect(page.getByText(name).first()).toBeVisible()

    const row = page.getByRole('listitem').filter({hasText: name})
    const find = async () => {
        const listed = await (await page.request.get('/api/v1/media?per_page=100')).json()
        return (listed.data.items as {id: string; name: string; status: string}[]).find(
            (m) => m.name === name,
        )
    }
    // Publishing is refused (409) until the image worker marks the media ready.
    await expect.poll(async () => (await find())?.status, {timeout: 30_000}).toBe('ready')
    const id = (await find())!.id
    await page.reload()

    await row.getByRole('button', {name: `Publish ${name}`}).click()
    await expect(row.getByRole('button', {name: `Unpublish ${name}`})).toBeVisible()
    expect((await request.get(`/api/v1/public/media/${id}/file`)).status()).toBe(200)

    await row.getByRole('button', {name: `Unpublish ${name}`}).click()
    await expect(row.getByRole('button', {name: `Publish ${name}`})).toBeVisible()
    expect((await request.get(`/api/v1/public/media/${id}/file`)).status()).toBe(404)

    await row.getByRole('button', {name: `Delete ${name}`}).click()
    await expect(row).toHaveCount(0)
})
