/** One field-level problem from the API error envelope. The API never returns the rejected value. */
export interface ApiFieldError {
    field: string
    code: string
}

export interface ApiErrorInit {
    status: number
    code: string
    message: string
    details?: ApiFieldError[]
    requestId?: string
    /** Whole seconds from a valid `Retry-After` header. */
    retryAfter?: number
}

/**
 * Failure of an API call: an error envelope, a non-JSON/empty error body, or no response at all.
 * `status` is 0 and `code` is `NETWORK_ERROR` when the request never got a response.
 */
export class ApiError extends Error {
    status: number
    code: string
    details?: ApiFieldError[]
    requestId?: string
    retryAfter?: number

    constructor(init: ApiErrorInit) {
        super(init.message)
        this.name = 'ApiError'
        this.status = init.status
        this.code = init.code
        this.details = init.details
        this.requestId = init.requestId
        this.retryAfter = init.retryAfter
    }
}

/** True for the error `fetch` rejects with when its signal aborts (an `AbortError`). */
export function isAbortError(error: unknown): boolean {
    return typeof error === 'object' && error !== null && (error as {name?: unknown}).name === 'AbortError'
}
