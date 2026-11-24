import {afterEach, vi} from 'vitest'
import {cleanup} from '@testing-library/react'
import i18n from '@/i18n'

await i18n.changeLanguage('en')

Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: (query: string) => ({
        matches: false,
        media: query,
        addEventListener() {},
        removeEventListener() {},
        addListener() {},
        removeListener() {},
    }),
})

afterEach(() => {
    cleanup()
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    localStorage.clear()
})
