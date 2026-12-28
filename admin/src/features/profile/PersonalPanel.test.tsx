import {fireEvent, render, screen, waitFor} from '@testing-library/react'
import {afterEach, expect, it, vi} from 'vitest'
import {ToastProvider} from '@/components/ui'
import {AuthContext, type AuthContextValue} from '@/features/identity/AuthContext'
import {PersonalPanel} from './PersonalPanel'

afterEach(() => vi.unstubAllGlobals())

it('saves only a changed display name and refreshes the session', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"data":{"user":{}}}', {status: 200}))
    vi.stubGlobal('fetch', fetchMock)
    const refresh = vi.fn().mockResolvedValue(undefined)
    const auth = {
        user: {id: 'u', email: 'a@x.test', display_name: 'Old'},
        refresh,
    } as unknown as AuthContextValue
    render(
        <AuthContext.Provider value={auth}>
            <ToastProvider>
                <PersonalPanel />
            </ToastProvider>
        </AuthContext.Provider>,
    )
    const save = screen.getByRole('button', {name: 'Save changes'}) as HTMLButtonElement
    expect(save.disabled).toBe(true)
    expect((screen.getByLabelText('Email') as HTMLInputElement).readOnly).toBe(true)
    fireEvent.change(screen.getByLabelText('Full name'), {target: {value: 'New Name'}})
    expect(save.disabled).toBe(false)
    fireEvent.click(save)
    await waitFor(() => expect(refresh).toHaveBeenCalled())
    const [url, options] = fetchMock.mock.calls[0]
    expect(url).toBe('/api/v1/auth/me')
    expect(options.method).toBe('PATCH')
    expect(JSON.parse(options.body)).toEqual({display_name: 'New Name'})
})
