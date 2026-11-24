import {ApiError, isAbortError} from './errors.ts'
import type {ApiFieldError} from './errors.ts'

/** Relative base: the Vite dev proxy (or the production reverse proxy) forwards it to the Go API. */
const API_BASE = '/api/v1'

export interface RequestOptions {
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

export type UploadOptions = Omit<RequestOptions, 'body'>

/** One dispatch, with shared HTTP decoding and no refresh, replay or navigation. */
async function dispatch<T>(
    path: string,
    options: RequestOptions,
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
        if (path !== '/auth/login' && csrfToken !== null) requestHeaders.set('X-CSRF-Token', csrfToken)
    }

    let response: Response
    let text: string
    try {
        response = await fetch(`${API_BASE}${path}`, {
            method,
            headers: requestHeaders,
            body: requestBody,
            credentials: 'same-origin',
            signal,
        })
        if (response.ok && mode === 'binary') return (await response.arrayBuffer()) as T
        text = response.status === 204 ? '' : await response.text()
    } catch (error) {
        if (signal?.aborted || isAbortError(error)) throw error
        throw networkError()
    }

    if (!response.ok) throw toApiError(response, text)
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
