import {act, fireEvent, render, screen, waitFor} from '@testing-library/react'
import {MemoryRouter, Route, Routes} from 'react-router-dom'
import {describe, expect, it, vi} from 'vitest'
import {AuthProvider} from './AuthProvider'
import {RequireAuth} from './RequireAuth'
import {ProfileMenu} from '@/layout/ProfileMenu'
import {ToastProvider} from '@/components/ui'
import {LayoutProvider} from '@/context/LayoutContext'

const session = {
    data: {user: {id: 'test-user', email: 'person@example.com'}, permissions: [], csrf_token: 'test-csrf'},
}
const success = () => new Response(JSON.stringify(session), {status: 200})

function mount(profile = false) {
    return render(
        <MemoryRouter initialEntries={['/']}>
            <LayoutProvider>
                <ToastProvider>
                    <AuthProvider>
                        <Routes>
                            <Route element={<RequireAuth />}>
                                <Route
                                    path="/"
                                    element={profile ? <ProfileMenu /> : <p>Protected content</p>}
                                />
                            </Route>
                            <Route path="/auth/login" element={<p>Login destination</p>} />
                        </Routes>
                    </AuthProvider>
                </ToastProvider>
            </LayoutProvider>
        </MemoryRouter>,
    )
}

function assertMe(fetchMock: ReturnType<typeof vi.fn>, count: number) {
    expect(fetchMock).toHaveBeenCalledTimes(count)
    for (const [url, options] of fetchMock.mock.calls) {
        expect(url).toBe('/api/v1/auth/me')
        expect(options).toMatchObject({method: 'GET', credentials: 'same-origin'})
        expect(options.signal).toBeInstanceOf(AbortSignal)
    }
}

describe('session guard through the HTTP client', () => {
    it('hides protected content while me is pending, then reveals it on success', async () => {
        let resolve!: (response: Response) => void
        const fetchMock = vi.fn(
            () =>
                new Promise<Response>((done) => {
                    resolve = done
                }),
        )
        vi.stubGlobal('fetch', fetchMock)
        mount()
        expect(screen.queryByText('Protected content')).toBeNull()
        expect(screen.queryByText('Login destination')).toBeNull()
        await act(async () => resolve(success()))
        expect(await screen.findByText('Protected content')).toBeTruthy()
        assertMe(fetchMock, 1)
    })

    it('redirects to login only for a 401', async () => {
        const fetchMock = vi.fn().mockResolvedValue(new Response('', {status: 401}))
        vi.stubGlobal('fetch', fetchMock)
        mount()
        expect(await screen.findByText('Login destination')).toBeTruthy()
        expect(screen.queryByText('Protected content')).toBeNull()
        assertMe(fetchMock, 1)
    })

    it.each(['network', '5xx'])('keeps %s errors on the session panel and retries me', async (kind) => {
        const fetchMock = vi.fn()
        if (kind === 'network') fetchMock.mockRejectedValueOnce(new TypeError('Network unavailable'))
        else fetchMock.mockResolvedValueOnce(new Response('', {status: 503}))
        fetchMock.mockResolvedValueOnce(success())
        vi.stubGlobal('fetch', fetchMock)
        mount()
        expect(await screen.findByText("Can't check your session")).toBeTruthy()
        expect(screen.queryByText('Protected content')).toBeNull()
        expect(screen.queryByText('Login destination')).toBeNull()
        assertMe(fetchMock, 1)
        fireEvent.click(screen.getByRole('button', {name: 'Try again'}))
        expect(await screen.findByText('Protected content')).toBeTruthy()
        expect(screen.queryByText('Login destination')).toBeNull()
        assertMe(fetchMock, 2)
    })
})

it('opens the real profile menu with session email, shortcuts and sign-out only', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(success()))
    const shortcuts = vi.fn()
    window.addEventListener('open-shortcuts', shortcuts)
    try {
        const {container} = mount(true)
        fireEvent.click(await screen.findByRole('button', {name: 'My account'}))
        expect(screen.getByRole('menu')).toBeTruthy()
        expect(screen.getAllByText('person@example.com')).toHaveLength(2)
        expect(screen.getAllByRole('menuitem')).toHaveLength(3)
        expect(screen.getByRole('menuitem', {name: 'Profile'})).toBeTruthy()
        expect(screen.getByRole('menuitem', {name: 'Sign out'})).toBeTruthy()
        for (const name of ['Account settings', 'Billing & subscription', 'Help & support']) {
            expect(screen.queryByRole('menuitem', {name})).toBeNull()
        }
        expect(container.querySelector('img')).toBeNull()
        expect(screen.queryByRole('menuitemradio')).toBeNull()
        fireEvent.click(screen.getByRole('menuitem', {name: /Keyboard shortcuts/}))
        expect(shortcuts).toHaveBeenCalledTimes(1)
        await waitFor(() => expect(screen.queryByRole('menu')).toBeNull())
    } finally {
        window.removeEventListener('open-shortcuts', shortcuts)
    }
})

it('submits the actual login form without cancelling the queued cookie transition', async () => {
    const {LoginRoute} = await import('./LoginRoute')
    let finish!: (response: Response) => void
    const followup = new Promise<Response>((resolve) => {
        finish = resolve
    })
    const fetch = vi
        .fn()
        .mockResolvedValueOnce(new Response(null, {status: 401}))
        .mockResolvedValueOnce(success())
        .mockReturnValueOnce(followup)
    vi.stubGlobal('fetch', fetch)
    render(
        <MemoryRouter initialEntries={['/auth/login']}>
            <LayoutProvider>
                <AuthProvider>
                    <Routes>
                        <Route path="/auth/login" element={<LoginRoute />} />
                        <Route element={<RequireAuth />}>
                            <Route path="/" element={<p>Home after login</p>} />
                        </Route>
                    </Routes>
                </AuthProvider>
            </LayoutProvider>
        </MemoryRouter>,
    )
    fireEvent.change(await screen.findByLabelText('Email address'), {target: {value: 'person@example.com'}})
    fireEvent.change(screen.getByLabelText('Password', {exact: true}), {target: {value: 'password'}})
    fireEvent.click(screen.getByRole('button', {name: 'Sign in'}))
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(3))
    expect(fetch.mock.calls[1][0]).toBe('/api/v1/auth/login')
    await act(async () => {
        finish(success())
    })
    expect(await screen.findByText('Home after login')).toBeTruthy()
})

it('keeps invalid-credentials feedback and permits another interactive attempt', async () => {
    const {LoginRoute} = await import('./LoginRoute')
    const fetch = vi.fn().mockImplementation(() => Promise.resolve(new Response(null, {status: 401})))
    vi.stubGlobal('fetch', fetch)
    render(
        <MemoryRouter initialEntries={['/auth/login']}>
            <LayoutProvider>
                <AuthProvider>
                    <LoginRoute />
                </AuthProvider>
            </LayoutProvider>
        </MemoryRouter>,
    )
    fireEvent.change(await screen.findByLabelText('Email address'), {target: {value: 'person@example.com'}})
    fireEvent.change(screen.getByLabelText('Password', {exact: true}), {target: {value: 'password'}})
    fireEvent.click(screen.getByRole('button', {name: 'Sign in'}))
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(3))
    await waitFor(() =>
        expect((screen.getByRole('button', {name: 'Sign in'}) as HTMLButtonElement).disabled).toBe(false),
    )
    expect(screen.getByRole('alert')).toBeTruthy()
})

describe('login failure stays on the form', () => {
    const cases: [string, () => Response | Promise<Response>, string][] = [
        ['400', () => new Response(null, {status: 400}), 'Incorrect email or password.'],
        ['401', () => new Response(null, {status: 401}), 'Incorrect email or password.'],
        [
            '429 with Retry-After',
            () => new Response(null, {status: 429, headers: {'Retry-After': '30'}}),
            'Too many login attempts. Try again in 30 seconds.',
        ],
        ['429', () => new Response(null, {status: 429}), 'Too many login attempts. Try again later.'],
        [
            'network error',
            () => Promise.reject(new TypeError('offline')),
            "Couldn't sign in. Check your connection and try again.",
        ],
    ]
    it.each(cases)(
        '%s shows the alert, keeps the email and never swaps in the loader',
        async (_n, fail, text) => {
            const {LoginRoute} = await import('./LoginRoute')
            let meCalls = 0
            // The initial session check answers at once; the re-check after the failure is slow, so a
            // loader swap would be observable.
            const fetch = vi
                .fn()
                .mockImplementation((url: string) =>
                    url.endsWith('/auth/login')
                        ? fail()
                        : ++meCalls === 1
                          ? Promise.resolve(new Response(null, {status: 401}))
                          : new Promise((r) => setTimeout(() => r(new Response(null, {status: 401})), 100)),
                )
            vi.stubGlobal('fetch', fetch)
            const {container} = render(
                <MemoryRouter initialEntries={['/auth/login']}>
                    <LayoutProvider>
                        <AuthProvider>
                            <LoginRoute />
                        </AuthProvider>
                    </LayoutProvider>
                </MemoryRouter>,
            )
            const email = (await screen.findByLabelText('Email address')) as HTMLInputElement
            // Any unmount of the form (loader swap) detaches this node.
            fireEvent.change(email, {target: {value: 'person@example.com'}})
            fireEvent.change(screen.getByLabelText('Password', {exact: true}), {target: {value: 'password'}})
            fireEvent.click(screen.getByRole('button', {name: 'Sign in'}))
            expect((await screen.findByRole('alert')).textContent).toContain(text)
            await waitFor(() => expect(fetch).toHaveBeenCalledTimes(3))
            expect(container.contains(email)).toBe(true)
            await new Promise((r) => setTimeout(r, 150))
            expect(container.contains(email)).toBe(true)
            expect(screen.getByRole('alert').textContent).toContain(text)
            expect(email.value).toBe('person@example.com')
            expect(screen.getAllByRole('heading', {level: 1})).toHaveLength(1)
        },
    )
})
