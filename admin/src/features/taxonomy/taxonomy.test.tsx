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
            ['/categories', 'categories.read'],
            ['/tags', 'tags.read'],
        ])
        expect(taxonomyMenuItems.map((m) => [m.to, m.requiredPermission])).toEqual([
            ['/categories', 'categories.read'],
            ['/tags', 'tags.read'],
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
    })
})

describe('CategoriesPage', () => {
    it('is read-only without categories.manage', async () => {
        renderApp(<CategoriesPage />, {
            permissions: ['categories.read'],
            handler: (path) => (path === '/categories/tree' ? json(tree) : undefined),
        })
        expect(await screen.findByText('Gamma')).toBeTruthy()
        expect(screen.queryAllByRole('button')).toHaveLength(0)
    })
    it('creates a child category with parent_id and CSRF', async () => {
        const {writes} = renderApp(<CategoriesPage />, {
            permissions: ['categories.read', 'categories.manage'],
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
            permissions: ['categories.read', 'categories.manage'],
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
    it('shows the 409 message on delete', async () => {
        renderApp(<CategoriesPage />, {
            permissions: ['categories.read', 'categories.manage'],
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
    it('hides write controls without tags.manage', async () => {
        renderApp(<TagsPage />, {
            permissions: ['tags.read'],
            handler: (path) => (path.startsWith('/tags?') ? json(list) : undefined),
        })
        expect(await screen.findByText('Go')).toBeTruthy()
        expect(screen.queryByRole('button', {name: 'New tag'})).toBeNull()
        expect(screen.queryByRole('button', {name: /Edit|Delete/})).toBeNull()
    })
    it('creates, shows a duplicate-slug 409, and deletes', async () => {
        let conflict = true
        const {writes} = renderApp(<TagsPage />, {
            permissions: ['tags.read', 'tags.manage'],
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
