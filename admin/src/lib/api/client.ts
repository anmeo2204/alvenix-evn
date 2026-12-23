import type {Permission} from '@/features/identity/permissions'
import {ApiError, isAbortError} from './errors.ts'
import type {ApiFieldError} from './errors.ts'

/** Relative base: the Vite dev proxy (or the production reverse proxy) forwards it to the Go API. */
const API_BASE = '/api/v1'

export interface RequestOptions {
    /** Fail closed when an action requires a specific successful status. */
    expectedStatus?: number
    /** Identity uses this only for serialized logout after a queued login. */
    identityTransition?: {csrfToken: string | null}
    requiredPermission?: Permission
    method?: string
    /** Serialized as JSON. */
    body?: unknown
    /** Extra headers, e.g. `X-CSRF-Token`. */
    headers?: Record<string, string>
    signal?: AbortSignal
}

function parseJson(text: string): unknown {
    try {
        return JSON.parse(text)
    } catch {
        return undefined
    }
}

function isRecord(value: unknown): value is Record<string, unknown> {
    return typeof value === 'object' && value !== null && !Array.isArray(value)
}

/** Whole seconds from a `Retry-After` header; HTTP dates and anything else yield `undefined`. */
function parseRetryAfter(value: string | null): number | undefined {
    if (value === null || !/^\d+$/.test(value.trim())) return undefined
    const seconds = Number(value.trim())
    return Number.isSafeInteger(seconds) ? seconds : undefined
}

function parseDetails(value: unknown): ApiFieldError[] | undefined {
    if (!Array.isArray(value)) return undefined
    const details: ApiFieldError[] = []
    for (const item of value) {
        if (isRecord(item) && typeof item.field === 'string' && typeof item.code === 'string') {
            details.push({field: item.field, code: item.code})
        }
    }
    return details.length > 0 ? details : undefined
}

function toApiError(response: Response, text: string): ApiError {
    const payload = parseJson(text)
    const retryAfter = parseRetryAfter(response.headers.get('Retry-After'))
    const envelope = isRecord(payload) && isRecord(payload.error) ? payload.error : undefined

    if (envelope && typeof envelope.code === 'string' && typeof envelope.message === 'string') {
        return new ApiError({
            status: response.status,
            code: envelope.code,
            message: envelope.message,
            details: parseDetails(envelope.details),
            requestId:
                isRecord(payload) && typeof payload.request_id === 'string' ? payload.request_id : undefined,
            retryAfter,
        })
    }
    return new ApiError({
        status: response.status,
        code: 'HTTP_ERROR',
        message: `Request failed with status ${response.status}`,
        retryAfter,
    })
}

function networkError(): ApiError {
    return new ApiError({status: 0, code: 'NETWORK_ERROR', message: 'Network error'})
}

/** Memory only; the identity owner updates this on confirmed session transitions. */
let csrfToken: string | null = null

export function setCsrfToken(token: string | null): void {
    csrfToken = token
}

/** One mounted identity owner captures its generation/revision at actual Fetch dispatch. */
export interface RequestStamp {
    generation: number
    revision: number
}
export interface IdentityObserver {
    capture: (required: Permission | undefined, path: string) => RequestStamp
    error: (stamp: RequestStamp, path: string, required: Permission | undefined, error: ApiError) => void
}
let identityObserver: IdentityObserver | null = null
export function observeIdentity(observer: IdentityObserver): () => boolean {
    identityObserver = observer
    return () => {
        if (identityObserver !== observer) return false
        identityObserver = null
        return true
    }
}

export function classifyForbidden(error: ApiError): 'csrf' | 'origin' | 'permission' | null {
    if (error.status !== 403 || error.code !== 'FORBIDDEN') return null
    if (error.message === 'CSRF validation failed') return 'csrf'
    if (error.message === 'Origin not allowed') return 'origin'
    return error.message === 'Forbidden' ? 'permission' : null
}

export type UploadOptions = Omit<RequestOptions, 'body'> & {
    /** Bytes sent so far. Providing it switches the transport to XMLHttpRequest, the only API that reports upload progress. */
    onProgress?: (loaded: number, total: number) => void
}

/** XHR transport for uploads with progress; resolves a `Response` so the shared decoding below is unchanged. */
function xhrSend(
    url: string,
    init: {method: string; headers: Headers; body: XMLHttpRequestBodyInit | undefined; signal?: AbortSignal},
    onProgress: (loaded: number, total: number) => void,
): Promise<Response> {
    return new Promise((resolve, reject) => {
        const {signal} = init
        if (signal?.aborted) return reject(new DOMException('Aborted', 'AbortError'))
        const xhr = new XMLHttpRequest()
        xhr.open(init.method, url)
        xhr.withCredentials = false // same-origin requests always send cookies; matches `credentials: 'same-origin'`
        init.headers.forEach((value, name) => xhr.setRequestHeader(name, value))
        xhr.upload.onprogress = (e) => e.lengthComputable && onProgress(e.loaded, e.total)
        xhr.onload = () => {
            const headers = new Headers()
            for (const line of xhr.getAllResponseHeaders().trim().split(/\r?\n/)) {
                const i = line.indexOf(':')
                if (i > 0) headers.append(line.slice(0, i).trim(), line.slice(i + 1).trim())
            }
            const empty = [101, 204, 205, 304].includes(xhr.status)
            resolve(new Response(empty ? null : xhr.responseText, {status: xhr.status, headers}))
        }
        xhr.onerror = () => reject(new TypeError('Network error'))
        xhr.onabort = () => reject(new DOMException('Aborted', 'AbortError'))
        signal?.addEventListener('abort', () => xhr.abort(), {once: true})
        xhr.send(init.body)
    })
}

/** One dispatch, with shared HTTP decoding and no refresh, replay or navigation. */
async function dispatch<T>(
    path: string,
    options: UploadOptions & Pick<RequestOptions, 'body'>,
    mode: 'json' | 'upload' | 'binary',
    file?: File,
): Promise<T> {
    const {method = mode === 'upload' ? 'POST' : 'GET', body, headers, signal} = options
    const requestHeaders = new Headers(headers)
    requestHeaders.set('Accept', mode === 'binary' ? 'application/octet-stream' : 'application/json')
    let requestBody: BodyInit | undefined
    if (mode === 'upload') {
        const form = new FormData()
        form.append('file', file!, file!.name)
        requestBody = form
        requestHeaders.delete('Content-Type')
    } else if (body !== undefined) {
        requestBody = JSON.stringify(body)
        requestHeaders.set('Content-Type', 'application/json')
    }
    const unsafe = !['GET', 'HEAD', 'OPTIONS'].includes(method.toUpperCase())
    if (unsafe) {
        requestHeaders.delete('X-CSRF-Token')
        const token = options.identityTransition ? options.identityTransition.csrfToken : csrfToken
        if (path !== '/auth/login' && token !== null) requestHeaders.set('X-CSRF-Token', token)
    }

    const observer = identityObserver
    const stamp = observer?.capture(options.requiredPermission, path)
    let response: Response
    let text: string
    try {
        const url = `${API_BASE}${path}`
        response =
            mode === 'upload' && options.onProgress
                ? await xhrSend(
                      url,
                      {
                          method,
                          headers: requestHeaders,
                          body: requestBody as XMLHttpRequestBodyInit | undefined,
                          signal,
                      },
                      options.onProgress,
                  )
                : await fetch(url, {
                      method,
                      headers: requestHeaders,
                      body: requestBody,
                      credentials: 'same-origin',
                      signal,
                  })
        if (
            response.ok &&
            mode === 'binary' &&
            (options.expectedStatus === undefined || response.status === options.expectedStatus)
        )
            return (await response.arrayBuffer()) as T
        text = response.status === 204 ? '' : await response.text()
    } catch (error) {
        if (signal?.aborted || isAbortError(error)) throw error
        throw networkError()
    }

    if (!response.ok) {
        const error = toApiError(response, text)
        if (stamp) observer?.error(stamp, path, options.requiredPermission, error)
        throw error
    }
    if (options.expectedStatus !== undefined && response.status !== options.expectedStatus) {
        throw new ApiError({
            status: response.status,
            code: 'INVALID_RESPONSE',
            message: 'Unexpected response status',
        })
    }
    if (text.trim() === '') return undefined as T
    const payload = parseJson(text)
    if (!isRecord(payload) || !('data' in payload)) {
        throw new ApiError({
            status: response.status,
            code: 'INVALID_RESPONSE',
            message: 'Invalid response from server',
        })
    }
    return payload.data as T
}

/** JSON envelope data, or undefined for 204/empty success. */
export function apiRequest<T = void>(path: string, options: RequestOptions = {}): Promise<T> {
    return dispatch<T>(path, options, 'json')
}

/** Exactly one original file part; Fetch supplies the multipart boundary. */
export function apiUpload<T = void>(path: string, file: File, options: UploadOptions = {}): Promise<T> {
    return dispatch<T>(path, options, 'upload', file)
}

/** Raw success bytes; HTTP failures still decode the common JSON error envelope. */
export function apiDownload(path: string, options: RequestOptions = {}): Promise<ArrayBuffer> {
    return dispatch<ArrayBuffer>(path, options, 'binary')
}
