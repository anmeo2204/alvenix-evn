import {fireEvent, screen, waitFor, within} from '@testing-library/react'
import {describe, expect, it, vi} from 'vitest'
import {json, renderApp, type Handler} from '@/test/renderApp'
import {ContentMedia} from '@/features/content/ContentMedia'
import {MediaLibrary} from './MediaLibrary'
import {uploadTiming} from './mediaView'
import {buildRefs, type Media, type MediaRef} from './api'
// After the pages: registration -> menu -> layout cycles back through the page modules.
import {mediaMenuItems, mediaRoutes} from './registration'

// Uploads finish instantly in tests; skip the visible-progress delay.
uploadTiming.minMs = 0

const media = (id: string, name: string, extra: Partial<Media> = {}): Media => ({
    id,
    folder_id: null,
    name,
    verified_mime: 'image/png',
    bytes: 1,
    kind: 'image',
    visibility: 'private',
    status: 'ready',
    created_at: '',
    ...extra,
})
const page = (items: Media[]) => ({
    items,
    pagination: {page: 1, per_page: 20, total: items.length, total_pages: 1},
})

describe('media registration and refs', () => {
    it('gates the route and menu with media.read', () => {
        expect(mediaRoutes.map((r) => [r.path, r.requiredPermission])).toEqual([
            ['/media', 'media.list'],
            ['/media/trash', 'media.restore'],
        ])
        expect(mediaMenuItems.map((m) => [m.to, m.requiredPermission])).toEqual([['/media', 'media.list']])
    })
    it('builds a full replacement list and keeps attachments', () => {
        const attachment: MediaRef = {media_id: 'x', role: 'attachment', position: 3}
        expect(buildRefs('f', ['g1', 'g2'], [attachment])).toEqual([
            {media_id: 'f', role: 'featured', position: 0},
            {media_id: 'g1', role: 'gallery', position: 0},
            {media_id: 'g2', role: 'gallery', position: 1},
            attachment,
        ])
        expect(buildRefs(undefined, [], [])).toEqual([])
    })
})

describe('MediaLibrary', () => {
    const library =
        (items: Media[], extra: Handler = () => undefined): Handler =>
        (path, method, body) =>
            extra(path, method, body) ?? (path.startsWith('/media?') ? json(page(items)) : undefined)

    it('hides upload, folders and item actions with read only', async () => {
        const {reads} = renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read'],
            handler: library([media('m1', 'a.png')]),
        })
        expect(await screen.findByText('a.png')).toBeTruthy()
        expect(screen.queryByLabelText('Upload file')).toBeNull()
        expect(screen.queryByText('Folders')).toBeNull()
        expect(screen.queryByRole('button', {name: 'Drag files here, or click to choose'})).toBeNull()
        fireEvent.click(screen.getByLabelText('Select a.png'))
        const bar = within(screen.getByRole('region', {name: 'Selected files'}))
        expect(bar.getByRole('button', {name: 'Download'})).toBeTruthy()
        expect(bar.queryByRole('button', {name: /^Delete|Move to/})).toBeNull()
        fireEvent.click(screen.getByRole('button', {name: 'Open details of a.png'}))
        const dialog = within(await screen.findByRole('dialog'))
        expect(dialog.getByRole('button', {name: 'Download'})).toBeTruthy()
        expect(dialog.queryByRole('button', {name: /Delete|Publish|Unpublish/})).toBeNull()
        expect(reads.some((r) => r.startsWith('/media/folders'))).toBe(false)
    })
    it('uploads one multipart file and reloads the library', async () => {
        const items = [media('m1', 'a.png')]
        const {writes, reads} = renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read', 'media.create'],
            handler: library(items, (path, method) => {
                if (path === '/media' && method === 'POST') {
                    items.unshift(media('m2', 'new.png'))
                    return json(items[0], 201)
                }
            }),
        })
        await screen.findByText('a.png')
        const file = new File(['x'], 'new.png', {type: 'image/png'})
        fireEvent.change(screen.getByLabelText('Upload file'), {target: {files: [file]}})
        await waitFor(() => expect(reads.filter((r) => r.startsWith('/media?'))).toHaveLength(2))
        expect(await screen.findByRole('button', {name: 'Open details of new.png'})).toBeTruthy()
        expect(screen.queryByRole('progressbar')).toBeNull()
        expect(writes[0].headers.get('X-CSRF-Token')).toBe('csrf')
        expect((writes[0].body as FormData).get('file')).toBeInstanceOf(File)
        expect(reads.filter((r) => r.startsWith('/media?'))).toHaveLength(2)
    })
    it('polls while an image is processing and shows its thumbnail once ready', async () => {
        const item = media('m1', 'a.png', {status: 'processing'})
        const {reads} = renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read'],
            handler: library([item], (path) => {
                if (path.startsWith('/media?') && reads.length >= 2) item.status = 'ready'
                return undefined
            }),
        })
        expect(await screen.findByText('a.png')).toBeTruthy()
        expect(screen.queryByRole('img', {name: 'a.png'})).toBeNull()
        expect(await screen.findByRole('img', {name: 'a.png'}, {timeout: 8000})).toBeTruthy()
        const polled = reads.filter((r) => r.startsWith('/media?')).length
        await new Promise((resolve) => setTimeout(resolve, 3500))
        expect(reads.filter((r) => r.startsWith('/media?'))).toHaveLength(polled)
    }, 15_000)
    it('uploads several files and keeps going after one fails', async () => {
        const {writes} = renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read', 'media.create'],
            handler: library([], (path, method, body) =>
                path === '/media' && method === 'POST'
                    ? (body as FormData).get('file') instanceof File &&
                      ((body as FormData).get('file') as File).name === 'bad.png'
                        ? new Response(
                              JSON.stringify({error: {code: 'VALIDATION_ERROR', message: 'Too big'}}),
                              {
                                  status: 400,
                              },
                          )
                        : json(media('m9', 'ok.png'), 201)
                    : undefined,
            ),
        })
        await screen.findByText('No files yet.')
        fireEvent.change(screen.getByLabelText('Upload file'), {
            target: {files: [new File(['x'], 'bad.png'), new File(['y'], 'ok.png')]},
        })
        expect(await screen.findByText('Too big')).toBeTruthy()
        await waitFor(() => expect(writes).toHaveLength(2))
        // The finished file's placeholder goes away after the reload; the failed one stays with its reason.
        await waitFor(() =>
            expect(screen.queryByRole('progressbar', {name: 'Upload progress of ok.png'})).toBeNull(),
        )
        expect(screen.getByRole('progressbar', {name: 'Upload progress of bad.png'})).toBeTruthy()
        fireEvent.click(screen.getByRole('button', {name: 'Close bad.png'}))
        expect(screen.queryByText('Too big')).toBeNull()
    })
    it('opens the detail modal with copy link, navigation and a private-file hint', async () => {
        const writeText = vi.fn().mockResolvedValue(undefined)
        Object.assign(navigator, {clipboard: {writeText}})
        renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read', 'media.publish'],
            handler: library([media('m1', 'a.png', {visibility: 'public'}), media('m2', 'b.png')]),
        })
        fireEvent.click(await screen.findByRole('button', {name: 'Open details of a.png'}))
        let dialog = within(await screen.findByRole('dialog'))
        expect(dialog.getByText('1 / 2')).toBeTruthy()
        expect((dialog.getByRole('button', {name: 'Previous file'}) as HTMLButtonElement).disabled).toBe(true)
        fireEvent.click(dialog.getByRole('button', {name: 'Copy link'}))
        await waitFor(() => expect(dialog.getByText('Copied')).toBeTruthy())
        expect(writeText).toHaveBeenCalledWith(`${window.location.origin}/api/v1/public/media/m1/file`)
        fireEvent.click(dialog.getByRole('button', {name: 'Next file'}))
        dialog = within(await screen.findByRole('dialog'))
        expect(await dialog.findByText('2 / 2')).toBeTruthy()
        expect(dialog.getByText(/Publish it to get a public link/)).toBeTruthy()
        expect(dialog.queryByRole('button', {name: 'Copy link'})).toBeNull()
    })
    it('deletes the selection per file, reports failures and keeps them selected', async () => {
        const {writes} = renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read', 'media.delete'],
            handler: library([media('m1', 'a.png'), media('m2', 'b.png')], (path, method) =>
                method === 'DELETE'
                    ? path === '/media/m2'
                        ? new Response(JSON.stringify({error: {code: 'CONFLICT', message: 'busy'}}), {
                              status: 409,
                          })
                        : new Response(null, {status: 204})
                    : undefined,
            ),
        })
        fireEvent.click(await screen.findByLabelText('Select a.png'))
        fireEvent.click(screen.getByLabelText('Select b.png'))
        expect(screen.getByText('2 files selected')).toBeTruthy()
        fireEvent.click(screen.getByRole('button', {name: 'Delete'}))
        fireEvent.click(await screen.findByRole('button', {name: 'Confirm'}))
        expect(await screen.findByText('1 of 2 files failed. They stay selected.')).toBeTruthy()
        expect(writes.map((w) => `${w.method} ${w.url}`)).toEqual(['DELETE /media/m1', 'DELETE /media/m2'])
        expect(screen.getByText('1 files selected')).toBeTruthy()
        expect((screen.getByLabelText('Select b.png') as HTMLInputElement).checked).toBe(true)
        fireEvent.click(screen.getByRole('button', {name: 'Clear selection'}))
        expect(screen.queryByRole('region', {name: 'Selected files'})).toBeNull()
    })
    it('clears the selection on Escape and when the filter changes', async () => {
        renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read'],
            handler: library([media('m1', 'a.png')]),
        })
        const box = await screen.findByLabelText('Select a.png')
        fireEvent.click(box)
        expect(screen.getByText('1 files selected')).toBeTruthy()
        fireEvent.keyDown(box, {key: 'Escape'})
        expect(screen.queryByRole('region', {name: 'Selected files'})).toBeNull()
        fireEvent.click(box)
        fireEvent.click(screen.getByRole('button', {name: 'PDF'}))
        expect(screen.queryByRole('region', {name: 'Selected files'})).toBeNull()
    })
    it('shows a loading thumbnail with its own progress bar in the grid while uploading', async () => {
        renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read', 'media.create'],
            handler: library([], (path, method) =>
                path === '/media' && method === 'POST' ? json(media('m9', 'ok.png'), 201) : undefined,
            ),
        })
        await screen.findByText('No files yet.')
        fireEvent.change(screen.getByLabelText('Upload file'), {
            target: {files: [new File(['xx'], 'ok.png'), new File(['yyyy'], 'two.png')]},
        })
        const bar = await screen.findByRole('progressbar', {name: 'Upload progress of ok.png'})
        expect(bar.closest('li')?.closest('ul')).toBeTruthy()
        expect(screen.getByRole('progressbar', {name: 'Upload progress of two.png'})).toBeTruthy()
        expect(screen.queryByRole('progressbar', {name: 'Total upload progress'})).toBeNull()
        await waitFor(() => expect(screen.queryByRole('progressbar')).toBeNull())
    })
    it('opens on a frame click when nothing is selected, toggles while selecting, and the name always opens', async () => {
        renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read'],
            handler: library([media('m1', 'a.png'), media('m2', 'b.png')]),
        })
        const frame = async (name: string) =>
            (await screen.findByRole('button', {name: `Open details of ${name}`})).closest(
                'li',
            ) as HTMLElement
        fireEvent.click(await frame('a.png'))
        expect(await screen.findByRole('dialog')).toBeTruthy()
        fireEvent.keyDown(screen.getByRole('dialog'), {key: 'Escape'})
        await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull())
        fireEvent.click(screen.getByLabelText('Select a.png'))
        fireEvent.click(await frame('b.png'))
        expect(screen.queryByRole('dialog')).toBeNull()
        expect((screen.getByLabelText('Select b.png') as HTMLInputElement).checked).toBe(true)
        fireEvent.click(await frame('b.png'))
        expect((screen.getByLabelText('Select b.png') as HTMLInputElement).checked).toBe(false)
        fireEvent.click(screen.getByRole('button', {name: 'Open details of b.png'}))
        expect(await screen.findByRole('dialog')).toBeTruthy()
        expect((screen.getByLabelText('Select a.png') as HTMLInputElement).checked).toBe(true)
    })
    it('renders the selection bar inside the list card, above the pagination', async () => {
        renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read'],
            handler: library([media('m1', 'a.png')]),
        })
        fireEvent.click(await screen.findByLabelText('Select a.png'))
        const bar = screen.getByRole('region', {name: 'Selected files'})
        const total = screen.getByText('1 files')
        expect(bar.closest('.shadow-sm')).toBe(total.closest('.shadow-sm'))
        expect(bar.compareDocumentPosition(total) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
        expect(bar.className).toContain('sticky')
    })
    it('shows an upload error', async () => {
        renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read', 'media.create'],
            handler: library([], (path, method) =>
                path === '/media' && method === 'POST'
                    ? new Response(
                          JSON.stringify({error: {code: 'VALIDATION_ERROR', message: 'File too large'}}),
                          {status: 400},
                      )
                    : undefined,
            ),
        })
        await screen.findByText('No files yet.')
        fireEvent.change(screen.getByLabelText('Upload file'), {
            target: {files: [new File(['x'], 'big.png')]},
        })
        expect(await screen.findByText('File too large')).toBeTruthy()
    })
    it('manages folders with media_folders permissions', async () => {
        const {writes} = renderApp(<MediaLibrary />, {
            permissions: [
                'media.list',
                'media.read',
                'media_folders.list',
                'media_folders.create',
                'media_folders.update',
                'media_folders.delete',
            ],
            handler: library([], (path, method) =>
                path === '/media/folders'
                    ? method === 'GET'
                        ? json([{id: 'f1', parent_id: null, name: 'Docs', created_at: '', updated_at: ''}])
                        : json({}, 201)
                    : path === '/media/folders/f1' && method === 'DELETE'
                      ? new Response(null, {status: 204})
                      : undefined,
            ),
        })
        fireEvent.click(await screen.findByRole('button', {name: 'Folder actions Docs'}))
        expect(await screen.findByRole('menuitem', {name: 'Rename Docs'})).toBeTruthy()
        fireEvent.keyDown(screen.getByRole('menuitem', {name: 'Rename Docs'}), {key: 'Escape'})
        await waitFor(() => expect(document.activeElement).toBe(screen.getByLabelText('Folder actions Docs')))
        fireEvent.click(screen.getByRole('button', {name: 'New folder'}))
        fireEvent.change(await screen.findByLabelText('Folder name'), {target: {value: 'Photos'}})
        fireEvent.click(screen.getByRole('button', {name: 'Create folder'}))
        await waitFor(() => expect(writes).toHaveLength(1))
        expect(writes[0].body).toEqual({name: 'Photos'})
        fireEvent.click(screen.getByRole('button', {name: 'Folder actions Docs'}))
        fireEvent.click(await screen.findByRole('menuitem', {name: 'Delete Docs'}))
        await waitFor(() => expect(writes).toHaveLength(2))
        expect(writes[1].method).toBe('DELETE')
    })
    it('publishes media with media.publish', async () => {
        const {writes} = renderApp(<MediaLibrary />, {
            permissions: ['media.list', 'media.read', 'media.publish'],
            handler: library([media('m1', 'a.png')], (path, method) =>
                path === '/media/m1/publish' && method === 'POST' ? json(media('m1', 'a.png')) : undefined,
            ),
        })
        fireEvent.click(await screen.findByRole('button', {name: 'Open details of a.png'}))
        fireEvent.click(await screen.findByRole('button', {name: 'Publish'}))
        await waitFor(() => expect(writes).toHaveLength(1))
    })
})

describe('ContentMedia picker', () => {
    const attachment: MediaRef = {media_id: 'att', role: 'attachment', position: 0}
    const linked: MediaRef[] = [{media_id: 'm1', role: 'gallery', position: 0}, attachment]
    const handler =
        (extra: Handler): Handler =>
        (path, method, body) =>
            extra(path, method, body) ??
            (path === '/contents/c1/media' && method === 'GET'
                ? json({media: linked})
                : path.startsWith('/media?')
                  ? json(page([media('m1', 'one.png'), media('m2', 'two.png')]))
                  : undefined)

    it('saves featured and ordered gallery with PUT and keeps attachments', async () => {
        const {writes, reads} = renderApp(<ContentMedia contentId="c1" />, {
            permissions: ['content.list', 'content.read', 'content.update', 'media.list', 'media.read'],
            handler: handler((path, method, body) =>
                path === '/contents/c1/media' && method === 'PUT' ? json(body) : undefined,
            ),
        })
        fireEvent.click(await screen.findByRole('button', {name: 'Choose media'}))
        const dialog = within(await screen.findByRole('dialog'))
        expect(reads.find((r) => r.startsWith('/media?'))).toBe(
            '/media?page=1&per_page=20&kind=image&status=ready',
        )
        fireEvent.click(await dialog.findByRole('button', {name: 'Set featured two.png'}))
        fireEvent.click(dialog.getByRole('button', {name: 'Add to gallery two.png'}))
        // Gallery is now [m1, m2]; move m2 above m1.
        fireEvent.click(dialog.getByRole('button', {name: 'Move up two.png'}))
        fireEvent.click(dialog.getByRole('button', {name: 'Save media'}))
        await waitFor(() => expect(writes).toHaveLength(1))
        expect(writes[0].method).toBe('PUT')
        expect(writes[0].headers.get('X-CSRF-Token')).toBe('csrf')
        expect(writes[0].body).toEqual({
            media: [
                {media_id: 'm2', role: 'featured', position: 0},
                {media_id: 'm2', role: 'gallery', position: 0},
                {media_id: 'm1', role: 'gallery', position: 1},
                attachment,
            ],
        })
    })
    it('without media.read or content.update only shows ids and no picker', async () => {
        const {reads} = renderApp(<ContentMedia contentId="c1" />, {
            permissions: ['content.list', 'content.read'],
            handler: handler(() => undefined),
        })
        expect(await screen.findByText(/gallery #0 · m1/)).toBeTruthy()
        expect(screen.queryByRole('button', {name: 'Choose media'})).toBeNull()
        expect(reads.some((r) => r.startsWith('/media?'))).toBe(false)
    })
})
