import {renderHook} from '@testing-library/react'
import {MemoryRouter} from 'react-router-dom'
import {expect, it} from 'vitest'
import {useRouteLayout} from './routeLayout'

const fullBleed = (path: string) =>
    renderHook(() => useRouteLayout(), {
        wrapper: ({children}) => <MemoryRouter initialEntries={[path]}>{children}</MemoryRouter>,
    }).result.current.fullBleed

it.each(['/users/abc', '/contents/abc', '/users', '/'])('%s keeps the page padding', (path) => {
    expect(fullBleed(path)).toBe(false)
})
it('unknown path is full-bleed 404', () => {
    expect(fullBleed('/nope/x')).toBe(true)
})
