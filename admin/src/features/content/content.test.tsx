import {fireEvent, screen, waitFor, within} from '@testing-library/react'
import {describe, expect, it} from 'vitest'
import type {Permission} from '@/features/identity/permissions'
import {apiFailure, json, renderApp, type Handler} from '@/test/renderApp'
import {ContentList} from './ContentList'
import {ContentEdit, ContentNew} from './ContentForm'
// After the pages: registration -> menu -> layout cycles back through the page modules.
import {contentMenuItems, contentRoutes} from './registration'
import type {Content, ContentStatus} from './api'

const item = (status: ContentStatus = 'draft'): Content => ({
    id: 'c1',
    title: 'Hello',
    slug: 'hello',
    body: 'Body',
    status,
    scheduled_at: null,
    published_at: null,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
})
const page = (items: Content[]) => ({
    items,
    pagination: {page: 1, per_page: 20, total: items.length, total_pages: 1},
})
const category = {id: 'cat1', name: 'News', slug: 'news', parent_id: null, created_at: '', updated_at: ''}
const base: Permission[] = ['content.list', 'content.read']
const buttons = () => screen.queryAllByRole('button').map((b) => b.textContent)

/** Edit-page fake: one mutable content record plus empty link lists. */
function editHandler(state: {content: Content}, extra: Handler = () => undefined): Handler {
    return (path, method, body) =>
        extra(path, method, body) ??
        (path === '/contents/c1' && method === 'GET'
            ? json(state.content)
            : path === '/contents/c1' && method === 'PATCH'
              ? json((state.content = {...state.content, ...(body as object), updated_at: 'later'}))
              : path === '/contents/c1/categories' && method === 'GET'
                ? json([category])
                : path === '/contents/c1/tags'
                  ? json([])
                  : path === '/contents/c1/media'
                    ? json({media: []})
                    : undefined)
}
const edit = (permissions: Permission[], handler: Handler) =>
    renderApp(<ContentEdit />, {permissions, handler, route: '/contents/c1', pattern: '/contents/:id'})

describe('content registration', () => {
    it('gates routes and menu by the RBAC catalog', () => {
        expect(contentRoutes.map((r) => [r.path, r.requiredPermission])).toEqual([
            ['/contents', 'content.list'],
            ['/contents/new', 'content.create'],
            ['/contents/trash', 'content.restore'],
            ['/contents/:id', 'content.read'],
        ])
        expect(contentMenuItems.map((m) => [m.to, m.requiredPermission])).toEqual([
            ['/contents', 'content.list'],
        ])
    })
})

describe('ContentList', () => {
    it('lists, filters via query and hides taxonomy filters without read permission', async () => {
        const {reads} = renderApp(<ContentList />, {
            permissions: [...base, 'categories.list', 'categories.read'],
            handler: (path) =>
                path.startsWith('/contents?')
                    ? json(page([item()]))
                    : path === '/categories/tree'
                      ? json([{...category, children: []}])
                      : undefined,
        })
        expect(await screen.findByText('Hello')).toBeTruthy()
        expect(screen.queryByLabelText('Tag')).toBeNull()
        expect(screen.queryByText('New content')).toBeNull()
        expect(reads.some((r) => r.includes('/tags'))).toBe(false)
        const url = () => reads.filter((r) => r.startsWith('/contents?')).at(-1)
        expect(url()).toBe('/contents?page=1&per_page=20')
        // react-select: open the status filter and pick an option.
        fireEvent.keyDown(screen.getByLabelText('Status'), {key: 'ArrowDown'})
        fireEvent.click(await screen.findByText('Published'))
        await waitFor(() => expect(url()).toBe('/contents?page=1&per_page=20&status=published'))
        fireEvent.keyDown(screen.getByLabelText('Category'), {key: 'ArrowDown'})
        fireEvent.click(await screen.findByText('News'))
        await waitFor(() => expect(url()).toContain('category_id=cat1'))
    })
    it('shows the new link with content.create', async () => {
        renderApp(<ContentList />, {
            permissions: [...base, 'content.create'],
            handler: (path) => (path.startsWith('/contents?') ? json(page([])) : undefined),
        })
        expect(await screen.findByText('No content found.')).toBeTruthy()
        expect(screen.getByText('New content')).toBeTruthy()
    })
})

describe('ContentNew', () => {
    it('auto-fills slug, keeps a manual slug, and follows again once cleared', async () => {
        renderApp(<ContentNew />, {
            permissions: ['content.create'],
            route: '/contents/new',
            pattern: '/contents/new',
            handler: () => undefined,
        })
        const title = await screen.findByLabelText('Title')
        const slug = screen.getByLabelText('Slug') as HTMLInputElement
        fireEvent.change(title, {target: {value: 'Bài viết Đẹp'}})
        expect(slug.value).toBe('bai-viet-dep')
        fireEvent.change(slug, {target: {value: 'mine'}})
        fireEvent.change(title, {target: {value: 'Khác'}})
        expect(slug.value).toBe('mine')
        fireEvent.change(slug, {target: {value: ''}})
        fireEvent.change(title, {target: {value: 'Khác nữa'}})
        expect(slug.value).toBe('khac-nua')
    })
    it('creates with CSRF and navigates to the detail route', async () => {
        const {writes} = renderApp(<ContentNew />, {
            permissions: ['content.create'],
            route: '/contents/new',
            pattern: '/contents/new',
            handler: (path, method) =>
                path === '/contents' && method === 'POST' ? json(item(), 201) : undefined,
        })
        fireEvent.change(await screen.findByLabelText('Title'), {target: {value: 'Hello'}})
        fireEvent.change(screen.getByLabelText('Slug'), {target: {value: 'hello'}})
        fireEvent.click(screen.getByRole('button', {name: 'Create content'}))
        expect(await screen.findByText('detail route')).toBeTruthy()
        expect(writes[0].body).toEqual({title: 'Hello', slug: 'hello', body: ''})
        expect(writes[0].headers.get('X-CSRF-Token')).toBe('csrf')
    })
    it('shows field errors from ApiError details', async () => {
        renderApp(<ContentNew />, {
            permissions: ['content.create'],
            route: '/contents/new',
            pattern: '/contents/new',
            handler: () =>
                new Response(
                    JSON.stringify({
                        error: {
                            code: 'VALIDATION_ERROR',
                            message: 'Invalid',
                            details: [{field: 'slug', code: 'slug'}],
                        },
                    }),
                    {status: 400},
                ),
        })
        fireEvent.change(await screen.findByLabelText('Title'), {target: {value: 'x'}})
        fireEvent.change(screen.getByLabelText('Slug'), {target: {value: 'X'}})
        fireEvent.click(screen.getByRole('button', {name: 'Create content'}))
        expect(await screen.findByText('slug: slug')).toBeTruthy()
    })
})

describe('ContentEdit lifecycle', () => {
    const expected: Record<ContentStatus, string[]> = {
        draft: ['Publish', 'Schedule', 'Archive'],
        scheduled: ['Publish', 'Reschedule', 'Cancel schedule', 'Archive'],
        published: ['Unpublish', 'Archive'],
        archived: ['Restore'],
    }
    it.each(Object.entries(expected))(
        'shows the %s buttons only with content.publish',
        async (status, names) => {
            edit([...base, 'content.publish'], editHandler({content: item(status as ContentStatus)}))
            await screen.findByRole('region', {name: 'Lifecycle'})
            const region = within(screen.getByRole('region', {name: 'Lifecycle'}))
            expect(region.getAllByRole('button').map((b) => b.textContent)).toEqual(names)
        },
    )
    it('hides lifecycle, save and delete without write permissions', async () => {
        edit(base, editHandler({content: item()}))
        await screen.findByDisplayValue('Hello')
        expect(screen.queryByRole('region', {name: 'Lifecycle'})).toBeNull()
        expect(buttons()).not.toContain('Save content')
        expect(buttons()).not.toContain('Delete')
        expect((screen.getByLabelText('Title') as HTMLInputElement).disabled).toBe(true)
    })
    it('publishes with CSRF and replaces state with the response', async () => {
        const state = {content: item()}
        const {writes} = edit(
            [...base, 'content.publish'],
            editHandler(state, (path, method) =>
                path === '/contents/c1/publish' && method === 'POST'
                    ? json((state.content = {...state.content, status: 'published'}))
                    : undefined,
            ),
        )
        fireEvent.click(await screen.findByRole('button', {name: 'Publish'}))
        expect(await screen.findByRole('button', {name: 'Unpublish'})).toBeTruthy()
        expect(writes[0].headers.get('X-CSRF-Token')).toBe('csrf')
        expect(writes[0].body).toBeUndefined()
    })
    it('schedules with an RFC 3339 scheduled_at', async () => {
        const state = {content: item()}
        const {writes} = edit(
            [...base, 'content.publish'],
            editHandler(state, (path) =>
                path === '/contents/c1/schedule'
                    ? json(
                          (state.content = {
                              ...state.content,
                              status: 'scheduled',
                              scheduled_at: '2030-01-01T00:00:00Z',
                          }),
                      )
                    : undefined,
            ),
        )
        const schedule = await screen.findByRole('button', {name: 'Schedule'})
        expect((schedule as HTMLButtonElement).disabled).toBe(true)
        fireEvent.change(screen.getByLabelText('Scheduled at'), {target: {value: '2030-01-01T10:00'}})
        fireEvent.click(schedule)
        expect(await screen.findByRole('button', {name: 'Cancel schedule'})).toBeTruthy()
        expect((writes[0].body as {scheduled_at: string}).scheduled_at).toBe(
            new Date('2030-01-01T10:00').toISOString(),
        )
    })
    it('shows a 409 and reloads the record', async () => {
        const state = {content: item()}
        const {reads} = edit(
            [...base, 'content.publish'],
            editHandler(state, (path) =>
                path === '/contents/c1/publish'
                    ? apiFailure(409, 'Content cannot make this change')
                    : undefined,
            ),
        )
        fireEvent.click(await screen.findByRole('button', {name: 'Publish'}))
        expect(await screen.findByText('Content cannot make this change')).toBeTruthy()
        await waitFor(() => expect(reads.filter((r) => r === '/contents/c1')).toHaveLength(2))
    })
})

describe('ContentEdit write actions', () => {
    it('saves with PATCH that omits status', async () => {
        const {writes} = edit([...base, 'content.update'], editHandler({content: item()}))
        fireEvent.change(await screen.findByLabelText('Title'), {target: {value: 'Renamed'}})
        fireEvent.click(screen.getByRole('button', {name: 'Save content'}))
        await waitFor(() => expect(writes).toHaveLength(1))
        expect(writes[0].method).toBe('PATCH')
        expect(writes[0].body).toEqual({title: 'Renamed', slug: 'hello', body: '<p>Body</p>'})
        expect(await screen.findByDisplayValue('Renamed')).toBeTruthy()
    })
    it('deletes after confirmation and returns to the list', async () => {
        const {writes} = edit(
            [...base, 'content.delete'],
            editHandler({content: item()}, (path, method) =>
                path === '/contents/c1' && method === 'DELETE'
                    ? new Response(null, {status: 204})
                    : undefined,
            ),
        )
        fireEvent.click(await screen.findByRole('button', {name: 'Delete'}))
        fireEvent.click(within(await screen.findByRole('dialog')).getByRole('button', {name: 'Confirm'}))
        expect(await screen.findByText('list route')).toBeTruthy()
        expect(writes[0].method).toBe('DELETE')
    })
    it('replaces category links with PUT and hides candidates without categories.read', async () => {
        const handler = editHandler({content: item()}, (path, method, body) =>
            path === '/contents/c1/categories' && method === 'PUT' ? json(body && [category]) : undefined,
        )
        const first = edit(
            [...base, 'content.update', 'categories.list', 'categories.read'],
            (path, method, body) =>
                path === '/categories/tree'
                    ? json([{...category, children: []}])
                    : handler(path, method, body),
        )
        const box = await screen.findByLabelText('News')
        expect((box as HTMLInputElement).checked).toBe(true)
        fireEvent.click(box)
        fireEvent.click(screen.getByRole('button', {name: 'Save Categories'}))
        await waitFor(() => expect(first.writes).toHaveLength(1))
        expect(first.writes[0].body).toEqual({categories: []})
    })
    it('without categories.read only the current labels show and no 403-prone call is made', async () => {
        const {reads} = edit([...base, 'content.update'], editHandler({content: item()}))
        expect(await screen.findByText('News')).toBeTruthy()
        expect(screen.queryByLabelText('News')).toBeNull()
        expect(reads).not.toContain('/categories/tree')
    })
})
