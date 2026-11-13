/**
 * HTTP client for the live backend.
 *
 * Base URL comes from `VITE_API_BASE_URL` (see `.env`). A bearer token, if
 * present in localStorage, is attached automatically. All methods return parsed
 * JSON and throw `ApiError` on a non-2xx response.
 */
export const API_CONFIG = {
    baseUrl: import.meta.env.VITE_API_BASE_URL ?? '/api',
    tokenKey: 'auth_token',
}

export class ApiError extends Error {
    constructor(
        public status: number,
        message: string,
        public body?: unknown,
    ) {
        super(message)
        this.name = 'ApiError'
    }
}

function authHeader(): Record<string, string> {
    try {
        const token = localStorage.getItem(API_CONFIG.tokenKey)
        return token ? {Authorization: `Bearer ${token}`} : {}
    } catch {
        return {}
    }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
    const res = await fetch(`${API_CONFIG.baseUrl}${path.startsWith('/') ? path : `/${path}`}`, {
        method,
        headers: {
            ...(body !== undefined ? {'Content-Type': 'application/json'} : {}),
            ...authHeader(),
        },
        body: body !== undefined ? JSON.stringify(body) : undefined,
    })

    const isJson = res.headers.get('content-type')?.includes('application/json')
    const payload = isJson ? await res.json().catch(() => undefined) : await res.text()

    if (!res.ok) {
        const message =
            (payload && typeof payload === 'object' && 'message' in payload
                ? String((payload as {message: unknown}).message)
                : undefined) ?? `${method} ${path} failed (${res.status})`
        throw new ApiError(res.status, message, payload)
    }

    return payload as T
}

export const api = {
    get: <T = unknown>(path: string) => request<T>('GET', path),
    post: <T = unknown>(path: string, body?: unknown) => request<T>('POST', path, body),
    put: <T = unknown>(path: string, body?: unknown) => request<T>('PUT', path, body),
    patch: <T = unknown>(path: string, body?: unknown) => request<T>('PATCH', path, body),
    delete: <T = unknown>(path: string) => request<T>('DELETE', path),
}
