import {fireEvent, screen, waitFor, within} from '@testing-library/react'
import {describe, expect, it} from 'vitest'
import {apiFailure, json, renderApp} from '@/test/renderApp'
import {CategoriesPage} from './CategoriesPage'
import {TagsPage} from './TagsPage'
import {flattenTree, type CategoryNode} from './api'
// After the pages: registration -> menu -> layout cycles back through the page modules.
import {taxonomyMenuItems, taxonomyRoutes} from './registration'

const node = (
    id: string,
    name: string,
    parent_id: string | null,
    children: CategoryNode[] = [],
): CategoryNode => ({
    id,
    name,
    slug: name.toLowerCase(),
    parent_id,
    sort_order: 0,
    created_at: '',
    updated_at: '',
    children,
})
const tree = [
    node('a', 'Alpha', null, [node('b', 'Beta', 'a', [node('c', 'Gamma', 'b')])]),
    node('d', 'Delta', null),
]

describe('taxonomy', () => {
    it('registers gated routes and menu', () => {
        expect(taxonomyRoutes.map((r) => [r.path, r.requiredPermission])).toEqual([
            ['/categories', 'categories.list'],
            ['/tags', 'tags.list'],
        ])
        expect(taxonomyMenuItems.map((m) => [m.to, m.requiredPermission])).toEqual([
            ['/categories', 'categories.list'],
            ['/tags', 'tags.list'],
        ])
    })
    it('flattens the tree with depth and skips a subtree', () => {
        expect(flattenTree(tree).map((f) => [f.category.name, f.depth])).toEqual([
            ['Alpha', 0],
            ['Beta', 1],
            ['Gamma', 2],
            ['Delta', 0],
        ])
        expect(flattenTree(tree, 'b').map((f) => f.category.name)).toEqual(['Alpha', 'Delta'])
        expect(flattenTree(tree).map((f) => [f.category.name, f.first, f.last])).toEqual([
            ['Alpha', true, false],
            ['Beta', true, true],
            ['Gamma', true, true],
            ['Delta', false, true],
        ])
    })
})

describe('CategoriesPage', () => {
    it('is read-only without category write permissions', async () => {
        renderApp(<CategoriesPage />, {
            permissions: ['categories.list', 'categories.read'],
            handler: (path) => (path === '/categories/tree' ? json(tree) : undefined),
        })
        expect(await screen.findByText('Gamma')).toBeTruthy()
        expect(screen.queryAllByRole('button')).toHaveLength(0)
    })
    it('auto-fills slug from name until edited by hand', async () => {
        renderApp(<CategoriesPage />, {
            permissions: [
                'categories.list',
                'categories.read',
                'categories.create',
                'categories.update',
                'categories.delete',
                'categories.reorder',
            ],
            handler: (path) => (path === '/categories/tree' ? json(tree) : undefined),
        })
        await screen.findByRole('button', {name: 'Delete Delta'})
        fireEvent.click(screen.getByRole('button', {name: 'New category'}))
        const form = within(await screen.findByRole('form', {name: 'New category'}))
        const slug = form.getByLabelText('Slug') as HTMLInputElement
        fireEvent.change(form.getByLabelText('Name'), {target: {value: 'Tin Tức'}})
        expect(slug.value).toBe('tin-tuc')
        fireEvent.change(slug, {target: {value: 'x'}})
        fireEvent.change(form.getByLabelText('Name'), {target: {value: 'Tin Tức 2'}})
        expect(slug.value).toBe('x')
    })
    it('creates a child category with parent_id and CSRF', async () => {
        const {writes} = renderApp(<CategoriesPage />, {
            permissions: [
                'categories.list',
                'categories.read',
                'categories.create',
                'categories.update',
                'categories.delete',
                'categories.reorder',
            ],
            handler: (path, method) =>
                path === '/categories/tree' ? json(tree) : method === 'POST' ? json(tree[0], 201) : undefined,
        })
        await screen.findByRole('button', {name: 'Delete Delta'})
        fireEvent.click(screen.getByRole('button', {name: 'New category'}))
        const form = within(await screen.findByRole('form', {name: 'New category'}))
        fireEvent.change(form.getByLabelText('Name'), {target: {value: 'Kid'}})
        fireEvent.change(form.getByLabelText('Slug'), {target: {value: 'kid'}})
        fireEvent.keyDown(form.getByLabelText('Parent category'), {key: 'ArrowDown'})
        fireEvent.click(await screen.findByText('— Beta'))
        fireEvent.click(form.getByRole('button', {name: 'Save'}))
        await waitFor(() => expect(writes).toHaveLength(1))
        expect(writes[0].body).toEqual({name: 'Kid', slug: 'kid', parent_id: 'b'})
        expect(writes[0].headers.get('X-CSRF-Token')).toBe('csrf')
    })
    it('excludes the edited category and its descendants from parent options', async () => {
        renderApp(<CategoriesPage />, {
            permissions: [
                'categories.list',
                'categories.read',
                'categories.create',
                'categories.update',
                'categories.delete',
                'categories.reorder',
            ],
            handler: (path) => (path === '/categories/tree' ? json(tree) : undefined),
        })
        await screen.findByRole('button', {name: 'Delete Delta'})
        fireEvent.click(screen.getByRole('button', {name: 'Edit Beta'}))
        const form = within(await screen.findByRole('form', {name: 'Edit category'}))
        fireEvent.keyDown(form.getByLabelText('Parent category'), {key: 'ArrowDown'})
        const listbox = await screen.findByRole('listbox')
        const labels = within(listbox)
            .getAllByRole('option')
            .map((o) => o.textContent)
        expect(labels).toEqual(['No parent', 'Alpha', 'Delta'])
    })
    it('has no move buttons without category write permissions', async () => {
        renderApp(<CategoriesPage />, {
            permissions: ['categories.list', 'categories.read'],
            handler: (path) => (path === '/categories/tree' ? json(tree) : undefined),
        })
        await screen.findByText('Gamma')
        expect(screen.queryByRole('button', {name: /Move/})).toBeNull()
    })
    it('disables Up on the first and Down on the last sibling only', async () => {
        renderApp(<CategoriesPage />, {
            permissions: [
                'categories.list',
                'categories.read',
                'categories.create',
                'categories.update',
                'categories.delete',
                'categories.reorder',
            ],
            handler: (path) => (path === '/categories/tree' ? json(tree) : undefined),
        })
        const up = (name: string) =>
            screen.getByRole('button', {name: `Move ${name} up`}) as HTMLButtonElement
        const down = (name: string) =>
            screen.getByRole('button', {name: `Move ${name} down`}) as HTMLButtonElement
        await screen.findByRole('button', {name: 'Delete Delta'})
        expect([up('Alpha').disabled, down('Alpha').disabled]).toEqual([true, false])
        expect([up('Delta').disabled, down('Delta').disabled]).toEqual([false, true])
        // Beta and Gamma are only children, so both of their buttons are disabled.
        expect([up('Beta').disabled, down('Beta').disabled]).toEqual([true, true])
    })
    it('moves a category with CSRF, announces it and keeps focus on a usable button', async () => {
        let moved = false
        const swapped = [tree[1], tree[0]]
        const {writes} = renderApp(<CategoriesPage />, {
            permissions: [
                'categories.list',
                'categories.read',
                'categories.create',
                'categories.update',
                'categories.delete',
                'categories.reorder',
            ],
            handler: (path, method) =>
                path === '/categories/tree'
                    ? json(moved ? swapped : tree)
                    : method === 'POST'
                      ? ((moved = true), json(tree[1]))
                      : undefined,
        })
        const button = await screen.findByRole('button', {name: 'Move Delta up'})
        button.focus()
        fireEvent.click(button)
        await waitFor(() => expect(writes).toHaveLength(1))
        expect(writes[0].url).toBe('/categories/d/move')
        expect(writes[0].body).toEqual({direction: 'up'})
        expect(writes[0].headers.get('X-CSRF-Token')).toBe('csrf')
        expect(await screen.findByText('Order updated')).toBeTruthy()
        // Delta is now first: its Up button is disabled and focus moves to Down.
        await waitFor(() =>
            expect(document.activeElement).toBe(screen.getByRole('button', {name: 'Move Delta down'})),
        )
        expect(screen.getAllByRole('row').map((r) => r.textContent)[1]).toContain('Delta')
    })
    it('keeps the order and shows an error when the move fails', async () => {
        renderApp(<CategoriesPage />, {
            permissions: [
                'categories.list',
                'categories.read',
                'categories.create',
                'categories.update',
                'categories.delete',
                'categories.reorder',
            ],
            handler: (path, method) =>
                path === '/categories/tree'
                    ? json(tree)
                    : method === 'POST'
                      ? apiFailure(500, 'boom')
                      : undefined,
        })
        fireEvent.click(await screen.findByRole('button', {name: 'Move Delta up'}))
        expect(await screen.findByText('Could not change order')).toBeTruthy()
        expect(screen.getAllByRole('row').map((r) => r.textContent)[1]).toContain('Alpha')
    })
    it('shows the 409 message on delete', async () => {
        renderApp(<CategoriesPage />, {
            permissions: [
                'categories.list',
                'categories.read',
                'categories.create',
                'categories.update',
                'categories.delete',
                'categories.reorder',
            ],
            handler: (path, method) =>
                path === '/categories/tree'
                    ? json(tree)
                    : method === 'DELETE'
                      ? apiFailure(409, 'Category has children')
                      : undefined,
        })
        await screen.findByRole('button', {name: 'Delete Delta'})
        fireEvent.click(screen.getByRole('button', {name: 'Delete Alpha'}))
        fireEvent.click(within(await screen.findByRole('dialog')).getByRole('button', {name: 'Confirm'}))
        expect(await screen.findByText('Category has children')).toBeTruthy()
    })
})

describe('TagsPage', () => {
    const tag = {id: 't1', name: 'Go', slug: 'go', created_at: '', updated_at: ''}
    const list = {items: [tag], pagination: {page: 1, per_page: 20, total: 1, total_pages: 1}}
    it('hides write controls without tag write permissions', async () => {
        renderApp(<TagsPage />, {
            permissions: ['tags.list', 'tags.read'],
            handler: (path) => (path.startsWith('/tags?') ? json(list) : undefined),
        })
        expect(await screen.findByText('Go')).toBeTruthy()
        expect(screen.queryByRole('button', {name: 'New tag'})).toBeNull()
        expect(screen.queryByRole('button', {name: /Edit|Delete/})).toBeNull()
    })
    it('auto-fills slug on create and saves it untouched', async () => {
        const {writes} = renderApp(<TagsPage />, {
            permissions: ['tags.list', 'tags.read', 'tags.create', 'tags.update', 'tags.delete'],
            handler: (path, method) =>
                path.startsWith('/tags?') ? json(list) : method === 'POST' ? json(tag, 201) : undefined,
        })
        await screen.findByRole('button', {name: 'Delete Go'})
        fireEvent.click(screen.getByRole('button', {name: 'New tag'}))
        const form = within(await screen.findByRole('form', {name: 'New tag'}))
        fireEvent.change(form.getByLabelText('Name'), {target: {value: 'Lập Trình'}})
        fireEvent.click(form.getByRole('button', {name: 'Save'}))
        await waitFor(() => expect(writes).toHaveLength(1))
        expect(writes[0].body).toEqual({name: 'Lập Trình', slug: 'lap-trinh'})
    })
    it('does not change slug when renaming an existing tag', async () => {
        renderApp(<TagsPage />, {
            permissions: ['tags.list', 'tags.read', 'tags.create', 'tags.update', 'tags.delete'],
            handler: (path) => (path.startsWith('/tags?') ? json(list) : undefined),
        })
        fireEvent.click(await screen.findByRole('button', {name: 'Edit Go'}))
        const form = within(await screen.findByRole('form', {name: 'Edit tag'}))
        fireEvent.change(form.getByLabelText('Name'), {target: {value: 'Golang'}})
        expect((form.getByLabelText('Slug') as HTMLInputElement).value).toBe('go')
    })
    it('creates, shows a duplicate-slug 409, and deletes', async () => {
        let conflict = true
        const {writes} = renderApp(<TagsPage />, {
            permissions: ['tags.list', 'tags.read', 'tags.create', 'tags.update', 'tags.delete'],
            handler: (path, method) =>
                path.startsWith('/tags?')
                    ? json(list)
                    : method === 'POST'
                      ? conflict
                          ? apiFailure(409, 'Slug already exists')
                          : json(tag, 201)
                      : method === 'DELETE'
                        ? new Response(null, {status: 204})
                        : undefined,
        })
        await screen.findByRole('button', {name: 'Delete Go'})
        fireEvent.click(screen.getByRole('button', {name: 'New tag'}))
        const form = within(await screen.findByRole('form', {name: 'New tag'}))
        fireEvent.change(form.getByLabelText('Name'), {target: {value: 'Go'}})
        fireEvent.change(form.getByLabelText('Slug'), {target: {value: 'go'}})
        fireEvent.click(form.getByRole('button', {name: 'Save'}))
        expect(await screen.findByText('Slug already exists')).toBeTruthy()
        conflict = false
        fireEvent.click(form.getByRole('button', {name: 'Save'}))
        await waitFor(() => expect(screen.queryByRole('form', {name: 'New tag'})).toBeNull())
        fireEvent.click(screen.getByRole('button', {name: 'Delete Go'}))
        fireEvent.click(within(await screen.findByRole('dialog')).getByRole('button', {name: 'Confirm'}))
        await waitFor(() => expect(writes.at(-1)?.method).toBe('DELETE'))
        expect(writes[0].body).toEqual({name: 'Go', slug: 'go'})
    })
})
