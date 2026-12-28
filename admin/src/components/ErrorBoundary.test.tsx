import {fireEvent, render, screen} from '@testing-library/react'
import {MemoryRouter, Route, Routes, useLocation, useNavigate} from 'react-router-dom'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {ErrorBoundary} from './ErrorBoundary'
import '@/i18n'

function Guarded() {
    const {pathname} = useLocation()
    return (
        <ErrorBoundary resetKey={pathname}>
            <Routes>
                <Route path="/boom" element={<Boom />} />
                <Route path="/ok" element={<p>ok page</p>} />
                <Route path="/" element={<p>home page</p>} />
            </Routes>
        </ErrorBoundary>
    )
}
function Boom(): never {
    throw new Error('boom')
}
function Go({to}: {to: string}) {
    const navigate = useNavigate()
    return <button onClick={() => navigate(to)}>go {to}</button>
}

describe('ErrorBoundary', () => {
    beforeEach(() => {
        // jsdom lacks these; the error page's canvas and footer hooks need them.
        const observer = class {
            observe() {}
            unobserve() {}
            disconnect() {}
        }
        vi.stubGlobal('ResizeObserver', observer)
        vi.stubGlobal('IntersectionObserver', observer)
    })
    afterEach(() => {
        vi.restoreAllMocks()
        vi.unstubAllGlobals()
    })
    it('shows the 500 page, then recovers when the route changes', async () => {
        vi.spyOn(console, 'error').mockImplementation(() => {})
        render(
            <MemoryRouter initialEntries={['/boom']}>
                <Go to="/ok" />
                <Guarded />
            </MemoryRouter>,
        )
        expect(await screen.findByText('500')).toBeTruthy()
        fireEvent.click(screen.getByText('go /ok'))
        expect(await screen.findByText('ok page')).toBeTruthy()
    })
    it('home button on the error page navigates to /', async () => {
        vi.spyOn(console, 'error').mockImplementation(() => {})
        render(
            <MemoryRouter initialEntries={['/boom']}>
                <Guarded />
            </MemoryRouter>,
        )
        await screen.findByText('500')
        fireEvent.click(screen.getAllByRole('button')[0])
        expect(await screen.findByText('home page')).toBeTruthy()
    })
})
