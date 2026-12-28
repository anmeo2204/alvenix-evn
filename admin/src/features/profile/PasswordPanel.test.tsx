import {fireEvent, render, screen, waitFor} from '@testing-library/react'
import {afterEach, expect, it, vi} from 'vitest'
import {ToastProvider} from '@/components/ui'
import {PasswordPanel} from './PasswordPanel'

afterEach(() => vi.unstubAllGlobals())

function mount() {
    return render(
        <ToastProvider>
            <PasswordPanel />
        </ToastProvider>,
    )
}
const type = (label: string, value: string) =>
    fireEvent.change(screen.getByLabelText(label), {target: {value}})

it('enables submit only for a valid, confirmed password and posts both passwords', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, {status: 204}))
    vi.stubGlobal('fetch', fetchMock)
    mount()
    const submit = screen.getByRole('button', {name: 'Update password'}) as HTMLButtonElement
    expect(submit.disabled).toBe(true)
    type('Current password', 'old password 1')
    type('New password', 'new password 1')
    type('Confirm password', 'different')
    expect(submit.disabled).toBe(true)
    type('Confirm password', 'new password 1')
    expect(submit.disabled).toBe(false)
    fireEvent.click(submit)
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
    const [url, options] = fetchMock.mock.calls[0]
    expect(url).toBe('/api/v1/auth/password')
    expect(JSON.parse(options.body)).toEqual({
        current_password: 'old password 1',
        new_password: 'new password 1',
    })
    await waitFor(() =>
        expect((screen.getByLabelText('Current password') as HTMLInputElement).value).toBe(''),
    )
})

it('shows the server message and keeps the form on failure', async () => {
    const body = {
        error: {code: 'VALIDATION_ERROR', message: 'Current password is incorrect'},
        request_id: 'r',
    }
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response(JSON.stringify(body), {status: 400})))
    mount()
    type('Current password', 'wrong password')
    type('New password', 'new password 1')
    type('Confirm password', 'new password 1')
    fireEvent.click(screen.getByRole('button', {name: 'Update password'}))
    expect(await screen.findByText('Current password is incorrect')).toBeTruthy()
    expect((screen.getByLabelText('New password') as HTMLInputElement).value).toBe('new password 1')
})
