import {afterEach, describe, expect, it, vi} from 'vitest'
import {apiDownload, apiRequest, apiUpload, setCsrfToken} from './index'

const file = () => new File([new Uint8Array([0, 255, 128])], 'original.bin')
const helpers = {
    json: () => apiRequest('/items', {method: 'POST', body: {name: 'item'}}),
    upload: () => apiUpload('/items', file()),
    binary: () => apiDownload('/items', {method: 'POST'}),
}
const ok = () => new Response('{"data":{"id":1}}')
afterEach(() => setCsrfToken(null))

it('uses same-origin JSON and the current memory token, overriding stale caller casing', async () => {
    const fetchMock = vi.fn().mockImplementation(() => Promise.resolve(ok()))
    vi.stubGlobal('fetch', fetchMock)
    setCsrfToken('current')
    await apiRequest('/items', {
        method: 'POST',
        body: {name: 'item'},
        headers: {'x-csrf-token': 'stale'},
    })
    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toBe('/api/v1/items')
    expect(init).toMatchObject({credentials: 'same-origin', body: '{"name":"item"}'})
    expect(init.headers.get('Content-Type')).toBe('application/json')
    expect(init.headers.get('X-CSRF-Token')).toBe('current')
    await apiRequest('/auth/login', {method: 'POST', headers: {'X-CSRF-Token': 'stale'}})
    expect(fetchMock.mock.calls[1][1].headers.has('X-CSRF-Token')).toBe(false)
    setCsrfToken(null)
    await apiRequest('/items', {method: 'DELETE', headers: {'X-CSRF-Token': 'stale'}})
    expect(fetchMock.mock.calls[2][1].headers.has('X-CSRF-Token')).toBe(false)
})

it('uploads one original file without any caller Content-Type', async () => {
    const fetchMock = vi.fn().mockResolvedValue(ok())
    vi.stubGlobal('fetch', fetchMock)
    const original = file()
    await apiUpload('/files', original, {headers: {'cOnTeNt-TyPe': 'application/json'}})
    const init = fetchMock.mock.calls[0][1]
    expect(init.method).toBe('POST')
    expect(init.headers.has('Content-Type')).toBe(false)
    const entries = [...init.body.entries()]
    expect(entries).toHaveLength(1)
    expect(entries[0][0]).toBe('file')
    const uploaded = entries[0][1] as File
    expect(uploaded.name).toBe(original.name)
    const read = (value: Blob) =>
        new Promise((resolve) => {
            const reader = new FileReader()
            reader.onload = () => resolve(Array.from(new Uint8Array(reader.result as ArrayBuffer)))
            reader.readAsArrayBuffer(value)
        })
    expect(await read(uploaded)).toEqual([0, 255, 128])
})

it.each([{values: []}, {values: [0, 255, 128, 254]}])(
    'returns binary bytes unchanged: %j',
    async ({values}) => {
        const bytes = new Uint8Array(values)
        const response = new Response(bytes)
        const text = vi.spyOn(response, 'text')
        const json = vi.spyOn(response, 'json')
        vi.stubGlobal('fetch', vi.fn().mockResolvedValue(response))
        expect(Array.from(new Uint8Array(await apiDownload('/files')))).toEqual(Array.from(bytes))
        expect(text).not.toHaveBeenCalled()
        expect(json).not.toHaveBeenCalled()
    },
)

for (const [name, request] of Object.entries(helpers)) {
    describe(name, () => {
        it.each([401, 403, 409, 429, 500, 503])(
            'preserves HTTP %i metadata in one dispatch',
            async (status) => {
                const fetchMock = vi.fn().mockResolvedValue(
                    new Response(
                        JSON.stringify({
                            error: {
                                code: 'TEST',
                                message: 'Rejected',
                                details: [{field: 'file', code: 'invalid'}],
                            },
                            request_id: 'request-1',
                        }),
                        {status, headers: {'Retry-After': '12'}},
                    ),
                )
                vi.stubGlobal('fetch', fetchMock)
                await expect(request()).rejects.toMatchObject({
                    status,
                    code: 'TEST',
                    message: 'Rejected',
                    details: [{field: 'file', code: 'invalid'}],
                    requestId: 'request-1',
                    retryAfter: 12,
                })
                expect(fetchMock).toHaveBeenCalledTimes(1)
            },
        )
        it.each(['', 'broken', '{"error":{}}'])('preserves HTTP fallback for %j', async (body) => {
            vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(body, {status: 403})))
            await expect(request()).rejects.toMatchObject({status: 403, code: 'HTTP_ERROR'})
        })
        it.each(['1.5', '-1', 'Wed, 21 Oct 2015 07:28:00 GMT', '9007199254740992'])(
            'ignores invalid Retry-After %s',
            async (header) => {
                vi.stubGlobal(
                    'fetch',
                    vi
                        .fn()
                        .mockResolvedValue(new Response('', {status: 429, headers: {'Retry-After': header}})),
                )
                await expect(request()).rejects.toMatchObject({retryAfter: undefined})
            },
        )
        it.each(['fetch', 'read'])('distinguishes network and abort at %s without retry', async (phase) => {
            for (const error of [new TypeError('offline'), new DOMException('stopped', 'AbortError')]) {
                const response = new Response('', {status: 503})
                vi.spyOn(response, 'text').mockRejectedValue(error)
                const fetchMock =
                    phase === 'fetch' ? vi.fn().mockRejectedValue(error) : vi.fn().mockResolvedValue(response)
                vi.stubGlobal('fetch', fetchMock)
                if (error.name === 'AbortError') await expect(request()).rejects.toBe(error)
                else await expect(request()).rejects.toMatchObject({status: 0, code: 'NETWORK_ERROR'})
                expect(fetchMock).toHaveBeenCalledTimes(1)
            }
        })
        it('does not replay a pending request when the token changes', async () => {
            let resolve!: (response: Response) => void
            const fetchMock = vi
                .fn()
                .mockImplementationOnce(
                    () =>
                        new Promise<Response>((done) => {
                            resolve = done
                        }),
                )
                .mockResolvedValue(ok())
            vi.stubGlobal('fetch', fetchMock)
            setCsrfToken('old')
            const pending = request()
            setCsrfToken('new')
            resolve(new Response('', {status: 403}))
            await expect(pending).rejects.toMatchObject({status: 403})
            expect(fetchMock).toHaveBeenCalledTimes(1)
            await request()
            expect(fetchMock).toHaveBeenCalledTimes(2)
            expect(fetchMock.mock.calls.map((call) => call[1].headers.get('X-CSRF-Token'))).toEqual([
                'old',
                'new',
            ])
        })
    })
}

it.each([204, 200])('accepts empty JSON success %i', async (status) => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, {status})))
    expect(await apiRequest('/items')).toBeUndefined()
})
it.each(['broken', '{}', 'null', '[]'])('rejects invalid JSON success %s', async (body) => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(body)))
    await expect(apiRequest('/items')).rejects.toMatchObject({status: 200, code: 'INVALID_RESPONSE'})
})
it('preserves binary response-read aborts and network errors', async () => {
    for (const error of [new TypeError('offline'), new DOMException('stopped', 'AbortError')]) {
        const response = new Response('')
        vi.spyOn(response, 'arrayBuffer').mockRejectedValue(error)
        vi.stubGlobal('fetch', vi.fn().mockResolvedValue(response))
        if (error.name === 'AbortError') await expect(apiDownload('/files')).rejects.toBe(error)
        else await expect(apiDownload('/files')).rejects.toMatchObject({code: 'NETWORK_ERROR'})
    }
})

it.each([204, 200])('accepts empty upload success %i', async (status) => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(null, {status})))
    expect(await apiUpload('/files', file())).toBeUndefined()
})
it.each(['broken', '{}', 'null', '[]'])('rejects invalid upload envelope %s', async (body) => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(body)))
    await expect(apiUpload('/files', file())).rejects.toMatchObject({status: 200, code: 'INVALID_RESPONSE'})
})
it('returns upload envelope data and an empty 204 binary result', async () => {
    const fetchMock = vi
        .fn()
        .mockResolvedValueOnce(ok())
        .mockResolvedValueOnce(new Response(null, {status: 204}))
    vi.stubGlobal('fetch', fetchMock)
    expect(await apiUpload('/files', file())).toEqual({id: 1})
    expect((await apiDownload('/files')).byteLength).toBe(0)
})
it('keeps signal cancellation distinct even for a nonstandard Fetch rejection', async () => {
    const controller = new AbortController()
    const error = new TypeError('cancelled')
    vi.stubGlobal(
        'fetch',
        vi.fn().mockImplementation(() => {
            controller.abort()
            return Promise.reject(error)
        }),
    )
    await expect(apiRequest('/items', {signal: controller.signal})).rejects.toBe(error)
})

it.each(['json', 'upload', 'binary'] as const)(
    'enforces expectedStatus for %s before resolving a success',
    async (mode) => {
        const fetchMock = vi.fn().mockImplementation(() => Promise.resolve(ok()))
        vi.stubGlobal('fetch', fetchMock)
        const options = {expectedStatus: 204}
        const call = () =>
            mode === 'json'
                ? apiRequest('/items', options)
                : mode === 'upload'
                  ? apiUpload('/items', file(), options)
                  : apiDownload('/items', options)
        await expect(call()).rejects.toMatchObject({status: 200, code: 'INVALID_RESPONSE'})
        fetchMock.mockResolvedValueOnce(new Response(null, {status: 204}))
        if (mode === 'binary') expect(((await call()) as ArrayBuffer).byteLength).toBe(0)
        else expect(await call()).toBeUndefined()
        expect(fetchMock).toHaveBeenCalledTimes(2)
    },
)

describe('apiUpload progress', () => {
    class FakeXhr {
        static last: FakeXhr
        upload: {onprogress?: (e: {lengthComputable: boolean; loaded: number; total: number}) => void} = {}
        onload?: () => void
        onerror?: () => void
        onabort?: () => void
        status = 201
        responseText = '{"data":{"id":1}}'
        headers = new Headers()
        method = ''
        url = ''
        body: unknown
        aborted = false
        constructor() {
            FakeXhr.last = this
        }
        open(method: string, url: string) {
            this.method = method
            this.url = url
        }
        setRequestHeader(name: string, value: string) {
            this.headers.set(name, value)
        }
        getAllResponseHeaders() {
            return 'Retry-After: 7\r\nContent-Type: application/json'
        }
        send(body: unknown) {
            this.body = body
        }
        abort() {
            this.aborted = true
            this.onabort?.()
        }
    }
    const setup = () => {
        const fetchMock = vi.fn()
        vi.stubGlobal('fetch', fetchMock)
        vi.stubGlobal('XMLHttpRequest', FakeXhr)
        return fetchMock
    }

    it('reports sent bytes, keeps CSRF and decodes the envelope, without using fetch', async () => {
        const fetchMock = setup()
        setCsrfToken('tok')
        const seen: number[][] = []
        const pending = apiUpload<{id: number}>('/files', file(), {
            expectedStatus: 201,
            onProgress: (loaded, total) => seen.push([loaded, total]),
        })
        const xhr = FakeXhr.last
        xhr.upload.onprogress?.({lengthComputable: true, loaded: 1, total: 3})
        xhr.upload.onprogress?.({lengthComputable: false, loaded: 2, total: 0})
        xhr.upload.onprogress?.({lengthComputable: true, loaded: 3, total: 3})
        xhr.onload?.()
        expect(await pending).toEqual({id: 1})
        expect(seen).toEqual([
            [1, 3],
            [3, 3],
        ])
        expect(fetchMock).not.toHaveBeenCalled()
        expect(xhr.method).toBe('POST')
        expect(xhr.url).toBe('/api/v1/files')
        expect(xhr.headers.get('X-CSRF-Token')).toBe('tok')
        expect(xhr.headers.get('Accept')).toBe('application/json')
        expect(xhr.headers.has('Content-Type')).toBe(false)
        expect((xhr.body as FormData).get('file')).toBeInstanceOf(File)
    })
    it('keeps error decoding, status check and network errors', async () => {
        setup()
        const failed = apiUpload('/files', file(), {onProgress: () => {}})
        FakeXhr.last.status = 400
        FakeXhr.last.responseText = '{"error":{"code":"VALIDATION_ERROR","message":"Too big"}}'
        FakeXhr.last.onload?.()
        await expect(failed).rejects.toMatchObject({status: 400, message: 'Too big', retryAfter: 7})
        const wrong = apiUpload('/files', file(), {expectedStatus: 201, onProgress: () => {}})
        FakeXhr.last.status = 200
        FakeXhr.last.onload?.()
        await expect(wrong).rejects.toMatchObject({code: 'INVALID_RESPONSE'})
        const offline = apiUpload('/files', file(), {onProgress: () => {}})
        FakeXhr.last.onerror?.()
        await expect(offline).rejects.toMatchObject({code: 'NETWORK_ERROR'})
    })
    it('aborts through the signal', async () => {
        setup()
        const controller = new AbortController()
        const pending = apiUpload('/files', file(), {signal: controller.signal, onProgress: () => {}})
        controller.abort()
        await expect(pending).rejects.toMatchObject({name: 'AbortError'})
        expect(FakeXhr.last.aborted).toBe(true)
        await expect(
            apiUpload('/files', file(), {signal: controller.signal, onProgress: () => {}}),
        ).rejects.toMatchObject({name: 'AbortError'})
    })
})
