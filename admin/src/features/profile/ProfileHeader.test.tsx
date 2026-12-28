import {fireEvent, render, screen, waitFor} from '@testing-library/react'
import {MemoryRouter} from 'react-router-dom'
import {afterEach, expect, it, vi} from 'vitest'
import {AuthContext, type AuthContextValue} from '@/features/identity/AuthContext'
import {ProfileHeader} from './ProfileHeader'

afterEach(() => vi.unstubAllGlobals())

function mount(version?: number) {
    const refresh = vi.fn().mockResolvedValue(undefined)
    const auth = {
        user: {id: 'u1', email: 'a@x.test', avatar_version: version},
        isDeveloper: false,
        refresh,
    } as unknown as AuthContextValue
    render(
        <MemoryRouter>
            <AuthContext.Provider value={auth}>
                <ProfileHeader />
            </AuthContext.Provider>
        </MemoryRouter>,
    )
    return refresh
}

it('uploads a valid image as multipart PUT and refreshes the session', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, {status: 204}))
    vi.stubGlobal('fetch', fetchMock)
    const refresh = mount()
    const file = new File([new Uint8Array(10)], 'me.png', {type: 'image/png'})
    fireEvent.change(document.querySelector('input[type=file]')!, {target: {files: [file]}})
    await waitFor(() => expect(refresh).toHaveBeenCalled())
    const [url, options] = fetchMock.mock.calls[0]
    expect(url).toBe('/api/v1/auth/me/avatar')
    expect(options.method).toBe('PUT')
    expect(options.body).toBeInstanceOf(FormData)
})

it('rejects a wrong type locally and offers removal only when an avatar exists', () => {
    const fetchMock = vi.fn()
    vi.stubGlobal('fetch', fetchMock)
    mount()
    expect(screen.queryByRole('button', {name: 'Remove photo'})).toBeNull()
    const bad = new File(['x'], 'x.svg', {type: 'image/svg+xml'})
    fireEvent.change(document.querySelector('input[type=file]')!, {target: {files: [bad]}})
    expect(fetchMock).not.toHaveBeenCalled()
    expect(screen.getByText('JPEG, PNG or WebP, up to 1 MB.')).toBeTruthy()
})

it('shows the picture from the versioned URL and removes it', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, {status: 204}))
    vi.stubGlobal('fetch', fetchMock)
    mount(42)
    expect(screen.getByAltText('a@x.test').getAttribute('src')).toBe('/api/v1/users/u1/avatar?v=42')
    fireEvent.click(screen.getByRole('button', {name: 'Remove photo'}))
    await waitFor(() => expect(fetchMock).toHaveBeenCalled())
    expect(fetchMock.mock.calls[0][1].method).toBe('DELETE')
})
