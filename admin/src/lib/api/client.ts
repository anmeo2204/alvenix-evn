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

/**
 * Calls `/api/v1{path}` with the session cookie and returns the `data` of the `{data}` envelope
 * (`undefined` for 204 or an empty body). Failures throw {@link ApiError}. An aborted request
 * rethrows the original abort error untouched, so callers can tell it apart from a real failure.
 * No redirect, retry or auth state lives here.
 */
export async function apiRequest<T = void>(path: string, options: RequestOptions = {}): Promise<T> {
    const {method = 'GET', body, headers, signal} = options
    const requestHeaders = new Headers(headers)
    requestHeaders.set('Accept', 'application/json')
    if (body !== undefined) requestHeaders.set('Content-Type', 'application/json')

    let response: Response
    let text: string
    try {
        response = await fetch(`${API_BASE}${path}`, {
            method,
            headers: requestHeaders,
            body: body === undefined ? undefined : JSON.stringify(body),
            credentials: 'same-origin',
            signal,
        })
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
