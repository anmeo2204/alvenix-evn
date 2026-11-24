import {act, render, waitFor} from '@testing-library/react'
import {afterEach, expect, it, vi} from 'vitest'
import {apiRequest, setCsrfToken} from '@/lib/api'
import {AuthProvider} from './AuthProvider'
import {useAuth} from './useAuth'
import type {AuthContextValue} from './AuthContext'

let auth: AuthContextValue
function Probe() {
    auth = useAuth()
    return null
}
const session = (token: string) =>
    new Response(
        JSON.stringify({
            data: {user: {id: '1', email: 'test@example.com'}, permissions: [], csrf_token: token},
        }),
    )
const mount = () =>
    render(
        <AuthProvider>
            <Probe />
        </AuthProvider>,
    )
afterEach(() => setCsrfToken(null))

it('synchronizes me/login/logout, preserves failed mutations and never persists tokens', async () => {
    const local = vi.spyOn(Storage.prototype, 'setItem')
    const fetchMock = vi.fn().mockResolvedValueOnce(session('me-token'))
    vi.stubGlobal('fetch', fetchMock)
    mount()
    await waitFor(() => expect(auth.status).toBe('authenticated'))
    fetchMock
        .mockResolvedValueOnce(new Response(null, {status: 403}))
        .mockResolvedValueOnce(session('me-token'))
    await act(async () => {
        await expect(auth.logout()).rejects.toMatchObject({status: 403})
    })
    expect(auth.csrfToken).toBe('me-token')
    expect(fetchMock.mock.calls[1][1].headers.get('X-CSRF-Token')).toBe('me-token')
    fetchMock.mockResolvedValueOnce(new Response(null, {status: 401}))
    await act(async () => {
        await auth.logout()
    })
    expect(auth.status).toBe('unauthenticated')
    fetchMock.mockResolvedValueOnce(session('login-token')).mockResolvedValueOnce(session('login-token'))
    await act(async () => {
        await auth.login('test@example.com', 'password')
    })
    expect(auth.csrfToken).toBe('login-token')
    expect(fetchMock.mock.calls[4][1].headers.has('X-CSRF-Token')).toBe(false)
    fetchMock.mockResolvedValueOnce(new Response(null, {status: 204}))
    await act(async () => {
        await auth.logout()
    })
    expect(fetchMock.mock.calls[6][1].headers.get('X-CSRF-Token')).toBe('login-token')
    expect(auth.status).toBe('unauthenticated')
    fetchMock.mockResolvedValueOnce(new Response(null, {status: 204}))
    await apiRequest('/probe', {method: 'POST'})
    expect(fetchMock.mock.calls[7][1].headers.has('X-CSRF-Token')).toBe(false)
    expect(local).not.toHaveBeenCalled()
    expect(fetchMock).toHaveBeenCalledTimes(8)
})

it.each(['unmount', 'login', 'logout'])('ignores obsolete me completion after %s', async (transition) => {
    let resolve!: (response: Response) => void
    const fetchMock = vi.fn().mockImplementationOnce(
        () =>
            new Promise<Response>((done) => {
                resolve = done
            }),
    )
    vi.stubGlobal('fetch', fetchMock)
    const view = mount()
    if (transition === 'unmount') view.unmount()
    else if (transition === 'login') {
        fetchMock.mockResolvedValueOnce(session('new-token')).mockResolvedValueOnce(session('new-token'))
        await act(async () => {
            await auth.login('test@example.com', 'password')
        })
    } else {
        fetchMock.mockResolvedValueOnce(new Response(null, {status: 204}))
        await act(async () => {
            await auth.logout()
        })
    }
    await act(async () => resolve(session('obsolete-token')))
    fetchMock.mockResolvedValueOnce(new Response(null, {status: 204}))
    await apiRequest('/probe', {method: 'POST'})
    expect(fetchMock.mock.lastCall?.[1].headers.get('X-CSRF-Token')).toBe(
        transition === 'login' ? 'new-token' : null,
    )
})

it('clears current memory on confirmed unauthenticated me', async () => {
    setCsrfToken('old-token')
    const fetchMock = vi.fn().mockResolvedValueOnce(new Response(null, {status: 401}))
    vi.stubGlobal('fetch', fetchMock)
    mount()
    await waitFor(() => expect(auth.status).toBe('unauthenticated'))
    fetchMock.mockResolvedValueOnce(new Response(null, {status: 204}))
    await apiRequest('/probe', {method: 'POST'})
    expect(fetchMock.mock.lastCall?.[1].headers.has('X-CSRF-Token')).toBe(false)
})

it('preserves current session and token when login fails', async () => {
    const fetchMock = vi.fn().mockResolvedValueOnce(session('existing'))
    vi.stubGlobal('fetch', fetchMock)
    mount()
    await waitFor(() => expect(auth.status).toBe('authenticated'))
    fetchMock
        .mockResolvedValueOnce(new Response(null, {status: 401}))
        .mockResolvedValueOnce(session('existing'))
    await act(async () => {
        await expect(auth.login('test@example.com', 'wrong')).rejects.toMatchObject({status: 401})
    })
    expect(auth.csrfToken).toBe('existing')
    expect(auth.status).toBe('authenticated')
    fetchMock.mockResolvedValueOnce(new Response(null, {status: 204}))
    await apiRequest('/probe', {method: 'POST'})
    expect(fetchMock.mock.lastCall?.[1].headers.get('X-CSRF-Token')).toBe('existing')
})
