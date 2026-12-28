import {afterEach, beforeEach, vi} from 'vitest'
import {cleanup} from '@testing-library/react'
import i18n from '@/i18n'

await i18n.changeLanguage('en')

Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: (query: string) => ({
        matches: false,
        media: query,
        addEventListener() {},
        removeEventListener() {},
        addListener() {},
        removeListener() {},
    }),
})

/** jsdom's XMLHttpRequest cannot reach the per-test fake `fetch`; this one forwards to it and reports full progress. */
class FetchXhr {
    upload: {onprogress?: (e: {lengthComputable: boolean; loaded: number; total: number}) => void} = {}
    onload?: () => void
    onerror?: () => void
    onabort?: () => void
    status = 0
    responseText = ''
    withCredentials = false
    private method = 'GET'
    private url = ''
    private headers = new Headers()
    private responseHeaders = ''
    open(method: string, url: string) {
        this.method = method
        this.url = url
    }
    setRequestHeader(name: string, value: string) {
        this.headers.set(name, value)
    }
    getAllResponseHeaders() {
        return this.responseHeaders
    }
    send(body?: FormData) {
        const file = body?.get('file')
        const size = file instanceof Blob ? file.size : 0
        fetch(this.url, {method: this.method, headers: this.headers, body}).then(
            async (res) => {
                this.upload.onprogress?.({lengthComputable: true, loaded: size, total: size})
                this.status = res.status
                this.responseText = await res.text()
                this.responseHeaders = [...res.headers].map(([k, v]) => `${k}: ${v}`).join('\r\n')
                this.onload?.()
            },
            () => this.onerror?.(),
        )
    }
    abort() {
        this.onabort?.()
    }
}

beforeEach(() => {
    vi.stubGlobal('XMLHttpRequest', FetchXhr)
})

afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    localStorage.clear()
})
