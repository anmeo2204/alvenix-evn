import {beforeEach, describe, expect, it, vi} from 'vitest'

const apiRequest = vi.fn()
vi.mock('@/lib/api', () => ({apiRequest: (...a: unknown[]) => apiRequest(...a), apiUpload: vi.fn()}))
const api = await import('./api')

describe('media trash and variants api', () => {
    beforeEach(() => apiRequest.mockReset())
    const signal = new AbortController().signal
    it.each([
        [
            'listDeletedMedia',
            () => api.listDeletedMedia(2, signal),
            '/media/deleted?page=2&per_page=20',
            {signal, requiredPermission: 'media.restore'},
        ],
        [
            'restoreMedia',
            () => api.restoreMedia('a b'),
            '/media/a%20b/restore',
            {method: 'POST', requiredPermission: 'media.restore'},
        ],
        [
            'purgeMedia',
            () => api.purgeMedia('m1'),
            '/media/m1/purge',
            {method: 'DELETE', expectedStatus: 204, requiredPermission: 'media.delete'},
        ],
        [
            'listVariants',
            () => api.listVariants('m1', signal),
            '/media/m1/variants',
            {signal, requiredPermission: 'media.read'},
        ],
    ])('%s sends the documented request', (_name, call, path, options) => {
        call()
        expect(apiRequest).toHaveBeenCalledWith(path, options)
    })
    it('builds the same-origin variant url', () => {
        expect(api.mediaVariantUrl('m1', 'webp-v1')).toBe('/api/v1/media/m1/variants/webp-v1')
    })
})
