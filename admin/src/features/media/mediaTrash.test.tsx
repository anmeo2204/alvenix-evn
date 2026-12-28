import {cleanup, fireEvent, screen, waitFor} from '@testing-library/react'
import {describe, expect, it} from 'vitest'
import type {Permission} from '@/features/identity/permissions'
import {apiFailure, json, renderApp, type Handler} from '@/test/renderApp'
import {MediaLibrary} from './MediaLibrary'
import {MediaTrash} from './MediaTrash'
import type {DeletedMedia, Media} from './api'

const future = '2999-01-01T00:00:00Z'
const del = (id = 'm1', name = 'old.png', retention_until: string | null = future): DeletedMedia => ({
    id,
    folder_id: null,
    name,
    verified_mime: 'image/png',
    bytes: 1,
    kind: 'image',
    visibility: 'private',
    status: 'ready',
    created_at: '',
    deleted_at: '2026-02-01T00:00:00Z',
    retention_until,
})
const page = (items: DeletedMedia[], p = 1, pages = 1) =>
    json({items, pagination: {page: p, per_page: 20, total: items.length, total_pages: pages}})
const admin: Permission[] = ['media.list', 'media.read', 'media.restore', 'media.purge']
const trash = (handler: Handler, permissions: Permission[] = admin) =>
    renderApp(<MediaTrash />, {permissions, handler})
/** Opens the card's "..." menu and returns the named item. */
async function menuItem(item: string, owner = 'old.png') {
    fireEvent.click(await screen.findByRole('button', {name: `Actions ${owner}`}))
    return screen.findByRole('menuitem', {name: `${item} ${owner}`})
}
const isList = (path: string) => path.startsWith('/media/deleted')

describe('permission gating', () => {
    it('shows the Trash link only with media.restore', async () => {
        const handler: Handler = (path) =>
            path.startsWith('/media?')
                ? json({items: [], pagination: {page: 1, per_page: 20, total: 0, total_pages: 1}})
                : undefined
        renderApp(<MediaLibrary />, {permissions: ['media.list', 'media.read'], handler})
        expect(await screen.findByText('No files yet.')).toBeTruthy()
        expect(screen.queryByText('Trash')).toBeNull()
        cleanup()
        renderApp(<MediaLibrary />, {permissions: admin, handler})
        expect((await screen.findByText('Trash')).closest('a')?.getAttribute('href')).toBe('/media/trash')
    })
    it('does not load the list without media.restore', async () => {
        const {reads} = trash(() => undefined, ['media.list', 'media.read'])
        expect(await screen.findByText('Media trash')).toBeTruthy()
        expect(reads.some(isList)).toBe(false)
    })
    it('shows Delete permanently only with media.purge', async () => {
        trash(
            (path) => (isList(path) ? page([del()]) : undefined),
            ['media.list', 'media.read', 'media.restore'],
        )
        expect(await menuItem('Restore')).toBeTruthy()
        expect(screen.queryByRole('menuitem', {name: /Delete permanently/})).toBeNull()
    })
    it('shows Variants only for ready images with media.read', async () => {
        const img: Media = {...del(), status: 'ready'}
        const doc: Media = {...del('m2', 'a.pdf'), kind: 'pdf'}
        const proc: Media = {...del('m3', 'p.png'), status: 'processing'}
        const list: Handler = (path) =>
            path.startsWith('/media?')
                ? json({
                      items: [img, doc, proc],
                      pagination: {page: 1, per_page: 20, total: 3, total_pages: 1},
                  })
                : undefined
        renderApp(<MediaLibrary />, {permissions: ['media.list', 'media.read'], handler: list})
        await screen.findByText('a.pdf')
        fireEvent.click(screen.getByRole('button', {name: 'Open details of old.png'}))
        expect(await screen.findByRole('region', {name: 'Variants'})).toBeTruthy()
        cleanup()
        renderApp(<MediaLibrary />, {permissions: ['media.list', 'media.read'], handler: list})
        fireEvent.click(await screen.findByRole('button', {name: 'Open details of a.pdf'}))
        await screen.findByRole('dialog')
        expect(screen.queryByRole('region', {name: 'Variants'})).toBeNull()
    })
})

describe('MediaTrash', () => {
    it('lists and shows the empty state', async () => {
        const {reads} = trash((path) => (isList(path) ? page([del()]) : undefined))
        expect(await screen.findByText('old.png')).toBeTruthy()
        expect(reads[reads.length - 1]).toBe('/media/deleted?page=1&per_page=20')
    })
    it('shows the empty state', async () => {
        trash((path) => (isList(path) ? page([]) : undefined))
        expect(await screen.findByText('Trash is empty.')).toBeTruthy()
    })
    it('restores without a modal', async () => {
        const state = {items: [del()]}
        const {writes} = trash((path, method) =>
            isList(path)
                ? page(state.items)
                : path === '/media/m1/restore' && method === 'POST'
                  ? ((state.items = []), json(del()))
                  : undefined,
        )
        fireEvent.click(await menuItem('Restore'))
        expect(await screen.findByText('Trash is empty.')).toBeTruthy()
        expect(screen.getByText('Restored old.png as private.')).toBeTruthy()
        expect(screen.queryByRole('dialog')).toBeNull()
        expect(writes.map((w) => `${w.method} ${w.url}`)).toEqual(['POST /media/m1/restore'])
    })
    it('purges only after Confirm; Cancel does not call the API', async () => {
        const state = {items: [del()]}
        const {writes} = trash((path, method) =>
            isList(path)
                ? page(state.items)
                : path === '/media/m1/purge' && method === 'DELETE'
                  ? ((state.items = []), new Response(null, {status: 204}))
                  : undefined,
        )
        fireEvent.click(await menuItem('Delete permanently'))
        expect(await screen.findByRole('dialog')).toBeTruthy()
        expect(writes).toHaveLength(0)
        fireEvent.click(screen.getByRole('button', {name: 'Cancel'}))
        await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
        expect(writes).toHaveLength(0)
        fireEvent.click(await menuItem('Delete permanently'))
        fireEvent.click(await screen.findByRole('button', {name: 'Confirm'}))
        expect(await screen.findByText('Trash is empty.')).toBeTruthy()
        expect(writes.map((w) => `${w.method} ${w.url}`)).toEqual(['DELETE /media/m1/purge'])
    })
    it('shows a fixed message on purge 409 and keeps the row', async () => {
        trash((path, method) =>
            isList(path) ? page([del()]) : method === 'DELETE' ? apiFailure(409, 'in use') : undefined,
        )
        fireEvent.click(await menuItem('Delete permanently'))
        fireEvent.click(await screen.findByRole('button', {name: 'Confirm'}))
        expect(await screen.findByText(/still used by content/)).toBeTruthy()
        expect(screen.getByText('old.png')).toBeTruthy()
    })
    it('reloads on purge 404', async () => {
        const {reads} = trash((path, method) =>
            isList(path)
                ? page([del()])
                : method === 'DELETE'
                  ? apiFailure(404, 'gone', 'NOT_FOUND')
                  : undefined,
        )
        fireEvent.click(await menuItem('Delete permanently'))
        fireEvent.click(await screen.findByRole('button', {name: 'Confirm'}))
        await waitFor(() => expect(reads.filter(isList).length).toBeGreaterThan(1))
    })
    it('steps back a page when the last row of page 2 is purged', async () => {
        const state = {purged: false}
        const {reads} = trash((path, method) => {
            if (method === 'DELETE') return ((state.purged = true), new Response(null, {status: 204}))
            if (!isList(path)) return undefined
            if (path.includes('page=2')) return page(state.purged ? [] : [del()], 2, 2)
            return page([del('m0', 'first.png')], 1, 2)
        })
        fireEvent.click(await screen.findByRole('button', {name: '2'}))
        fireEvent.click(await menuItem('Delete permanently'))
        fireEvent.click(await screen.findByRole('button', {name: 'Confirm'}))
        await waitFor(() => expect(reads[reads.length - 1]).toBe('/media/deleted?page=1&per_page=20'))
    })
    it('treats a null retention as expired', async () => {
        trash((path) => (isList(path) ? page([del('m1', 'old.png', null)]) : undefined))
        expect(await screen.findByText('Expired')).toBeTruthy()
        expect(((await menuItem('Restore')) as HTMLButtonElement).disabled).toBe(true)
    })
    it('disables Restore for expired items but keeps Delete permanently', async () => {
        trash((path) => (isList(path) ? page([del('m1', 'old.png', '2020-01-01T00:00:00Z')]) : undefined))
        expect(await screen.findByText('Expired')).toBeTruthy()
        expect(((await menuItem('Restore')) as HTMLButtonElement).disabled).toBe(true)
        expect(
            (screen.getByRole('menuitem', {name: 'Delete permanently old.png'}) as HTMLButtonElement)
                .disabled,
        ).toBe(false)
    })
})

describe('MediaVariants', () => {
    const img: Media = {...del(), status: 'ready'}
    const lib =
        (variants: unknown): Handler =>
        (path) =>
            path.startsWith('/media?')
                ? json({items: [img], pagination: {page: 1, per_page: 20, total: 1, total_pages: 1}})
                : path === '/media/m1/variants'
                  ? json(variants)
                  : undefined
    it('loads and lists variants in a modal', async () => {
        const {reads} = renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read'],
            handler: lib([{variant: 'webp-v1', mime: 'image/webp', bytes: 2048}]),
        })
        fireEvent.click(await screen.findByRole('button', {name: 'Open details of old.png'}))
        expect(await screen.findByText('webp-v1', {selector: 'span'})).toBeTruthy()
        expect(screen.getByRole('img', {name: 'webp-v1'}).getAttribute('src')).toBe(
            '/api/v1/media/m1/variants/webp-v1',
        )
        expect(reads).toContain('/media/m1/variants')
    })
    it('shows the empty state', async () => {
        renderApp(<MediaLibrary />, {permissions: ['media.list', 'media.read'], handler: lib([])})
        fireEvent.click(await screen.findByRole('button', {name: 'Open details of old.png'}))
        expect(await screen.findByText('No variants yet.')).toBeTruthy()
    })
})
