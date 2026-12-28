import {render} from '@testing-library/react'
import type {ReactNode} from 'react'
import {MemoryRouter, Route, Routes} from 'react-router-dom'
import {vi} from 'vitest'
import {ToastProvider} from '@/components/ui'
import {LayoutProvider} from '@/context/LayoutContext'
import {AuthProvider} from '@/features/identity/AuthProvider'
import type {Permission} from '@/features/identity/permissions'

export const json = (data: unknown, status = 200) => new Response(JSON.stringify({data}), {status})
export const apiFailure = (status: number, message: string, code = 'CONFLICT') =>
    new Response(JSON.stringify({error: {code, message}}), {status})

export interface Write {
    url: string
    method: string
    body: unknown
    headers: Headers
}
/** Handler gets the path under /api/v1 (with query) and returns a Response, or undefined for "unexpected". */
export type Handler = (path: string, method: string, body: unknown) => Response | undefined

/** Renders `ui` at `route` under the real AuthProvider with a fake fetch; returns recorded calls. */
export function renderApp(
    ui: ReactNode,
    {
        permissions,
        handler,
        route = '/',
        pattern = '*',
    }: {permissions: Permission[]; handler: Handler; route?: string; pattern?: string},
) {
    const writes: Write[] = []
    const reads: string[] = []
    const fetch = vi.fn(async (url: string, options?: RequestInit) => {
        const path = url.replace('/api/v1', '')
        if (path === '/auth/me')
            return json({user: {id: 'actor', email: 'a@example.test'}, csrf_token: 'csrf', permissions})
        const method = options?.method ?? 'GET'
        const body =
            typeof options?.body === 'string'
                ? JSON.parse(options.body)
                : options?.body instanceof FormData
                  ? options.body
                  : undefined
        if (method === 'GET') reads.push(path)
        else writes.push({url: path, method, body, headers: new Headers(options?.headers)})
        const response = handler(path, method, body)
        if (!response) throw new Error(`Unexpected ${method} ${path}`)
        return response
    })
    vi.stubGlobal('fetch', fetch)
    render(
        <MemoryRouter initialEntries={[route]}>
            <LayoutProvider>
                <ToastProvider>
                    <AuthProvider>
                        <Routes>
                            <Route path={pattern} element={ui} />
                            <Route path="/contents" element={<p>list route</p>} />
                            <Route path="/contents/:id" element={<p>detail route</p>} />
                        </Routes>
                    </AuthProvider>
                </ToastProvider>
            </LayoutProvider>
        </MemoryRouter>,
    )
    return {writes, reads, fetch}
}
