import {fireEvent, screen, waitFor} from '@testing-library/react'
import {describe, expect, it} from 'vitest'
import type {Permission} from '@/features/identity/permissions'
import {apiFailure, json, renderApp, type Handler} from '@/test/renderApp'
import {ContentList} from './ContentList'
import {ContentTrash} from './ContentTrash'
import {contentRoutes} from './registration'
import type {DeletedContent} from './api'

const del = (id = 'c1', title = 'Old post'): DeletedContent => ({
    id,
    title,
    slug: id,
    body: '',
    status: 'draft',
    scheduled_at: null,
    published_at: null,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    deleted_at: '2026-02-01T00:00:00Z',
})
const page = (items: DeletedContent[], p = 1, pages = 1) =>
    json({items, pagination: {page: p, per_page: 20, total: items.length, total_pages: pages}})
const admin: Permission[] = ['content.list', 'content.read', 'content.restore', 'content.purge']
const trash = (handler: Handler, permissions: Permission[] = admin) =>
    renderApp(<ContentTrash />, {permissions, handler})

describe('trash permissions', () => {
    it('registers the route under content.restore', () => {
        expect(contentRoutes.find((r) => r.path === '/contents/trash')?.requiredPermission).toBe(
            'content.restore',
        )
    })
    it('shows the Trash link in ContentList only with content.restore', async () => {
        const handler: Handler = (path) =>
            path.startsWith('/contents?')
                ? json({items: [], pagination: {page: 1, per_page: 20, total: 0, total_pages: 1}})
                : undefined
        renderApp(<ContentList />, {permissions: ['content.list', 'content.read'], handler})
        expect(await screen.findByText('No content found.')).toBeTruthy()
        expect(screen.queryByText('Trash')).toBeNull()
    })
    it('shows the Trash link with content.restore', async () => {
        const handler: Handler = (path) =>
            path.startsWith('/contents?')
                ? json({items: [], pagination: {page: 1, per_page: 20, total: 0, total_pages: 1}})
                : undefined
        renderApp(<ContentList />, {permissions: admin, handler})
        expect((await screen.findByText('Trash')).closest('a')?.getAttribute('href')).toBe('/contents/trash')
    })
    it('does not load or show actions without content.restore', async () => {
        const {reads} = trash(() => undefined, ['content.list', 'content.read'])
        expect(await screen.findByText('Trash')).toBeTruthy()
        expect(reads.some((r) => r.startsWith('/contents/deleted'))).toBe(false)
        expect(screen.queryByText('Restore')).toBeNull()
    })
})

describe('ContentTrash', () => {
    it('lists, and shows the empty state', async () => {
        const {reads} = trash((path) => (path.startsWith('/contents/deleted') ? page([del()]) : undefined))
        expect(await screen.findByText('Old post')).toBeTruthy()
        expect(reads[reads.length - 1]).toBe('/contents/deleted?page=1&per_page=20')
        expect(screen.getByText('1 items')).toBeTruthy()
    })
    it('shows the empty state', async () => {
        trash((path) => (path.startsWith('/contents/deleted') ? page([]) : undefined))
        expect(await screen.findByText('Trash is empty.')).toBeTruthy()
    })
    it('restores without a modal', async () => {
        const state = {items: [del()]}
        const {writes} = trash((path, method) =>
            path.startsWith('/contents/deleted')
                ? page(state.items)
                : path === '/contents/c1/undelete' && method === 'POST'
                  ? ((state.items = []), json(del()))
                  : undefined,
        )
        fireEvent.click(await screen.findByRole('button', {name: 'Restore Old post'}))
        expect(await screen.findByText('Trash is empty.')).toBeTruthy()
        expect(screen.queryByRole('dialog')).toBeNull()
        expect(writes.map((w) => `${w.method} ${w.url}`)).toEqual(['POST /contents/c1/undelete'])
    })
    it('purges only after Confirm; Cancel does nothing', async () => {
        const state = {items: [del()]}
        const {writes} = trash((path, method) =>
            path.startsWith('/contents/deleted')
                ? page(state.items)
                : path === '/contents/c1/purge' && method === 'DELETE'
                  ? ((state.items = []), new Response(null, {status: 204}))
                  : undefined,
        )
        fireEvent.click(await screen.findByRole('button', {name: 'Delete permanently Old post'}))
        expect(await screen.findByRole('dialog')).toBeTruthy()
        expect(writes).toHaveLength(0)
        fireEvent.click(screen.getByRole('button', {name: 'Cancel'}))
        await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
        expect(writes).toHaveLength(0)
        fireEvent.click(screen.getByRole('button', {name: 'Delete permanently Old post'}))
        fireEvent.click(await screen.findByRole('button', {name: 'Confirm'}))
        expect(await screen.findByText('Trash is empty.')).toBeTruthy()
        expect(writes.map((w) => `${w.method} ${w.url}`)).toEqual(['DELETE /contents/c1/purge'])
    })
    it('shows a fixed message on 409 and keeps the row', async () => {
        trash((path, method) =>
            path.startsWith('/contents/deleted')
                ? page([del()])
                : method === 'DELETE'
                  ? apiFailure(409, 'media attached')
                  : undefined,
        )
        fireEvent.click(await screen.findByRole('button', {name: 'Delete permanently Old post'}))
        fireEvent.click(await screen.findByRole('button', {name: 'Confirm'}))
        expect(await screen.findByText(/still has media attached/)).toBeTruthy()
        expect(screen.getByText('Old post')).toBeTruthy()
    })
    it('reloads on 404', async () => {
        const {reads} = trash((path, method) =>
            path.startsWith('/contents/deleted')
                ? page([del()])
                : method === 'DELETE'
                  ? apiFailure(404, 'not found', 'NOT_FOUND')
                  : undefined,
        )
        fireEvent.click(await screen.findByRole('button', {name: 'Delete permanently Old post'}))
        fireEvent.click(await screen.findByRole('button', {name: 'Confirm'}))
        await waitFor(() => expect(reads.filter((r) => r.startsWith('/contents/deleted'))).toHaveLength(2))
    })
    it('steps back a page when the last row of page 2 is purged', async () => {
        const state = {purged: false}
        const {reads} = trash((path, method) =>
            method === 'DELETE'
                ? ((state.purged = true), new Response(null, {status: 204}))
                : path === '/contents/deleted?page=2&per_page=20'
                  ? page(state.purged ? [] : [del('c2', 'Last')], 2, 2)
                  : path.startsWith('/contents/deleted')
                    ? page([del()], 1, 2)
                    : undefined,
        )
        await screen.findByText('Old post')
        fireEvent.click(screen.getAllByRole('button', {name: /next/i})[0])
        fireEvent.click(await screen.findByRole('button', {name: 'Delete permanently Last'}))
        fireEvent.click(await screen.findByRole('button', {name: 'Confirm'}))
        expect(await screen.findByText('Old post')).toBeTruthy()
        expect(reads.at(-1)).toBe('/contents/deleted?page=1&per_page=20')
    })
})
