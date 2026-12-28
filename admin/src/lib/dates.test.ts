import {describe, expect, it} from 'vitest'
import {formatDMY, fromISODate, toISODate} from './dates'

describe('formatDMY', () => {
    it('formats API dates as dd/mm/yyyy without a timezone shift', () => {
        expect(formatDMY('2026-10-05')).toBe('05/10/2026')
        expect(formatDMY('2026-01-01T00:00:00Z')).toBe('01/01/2026')
        expect(formatDMY('bad')).toBe('bad')
    })
    it('round-trips ISO dates through local Date without a shift', () => {
        expect(toISODate(fromISODate('2026-02-17T00:00:00Z'))).toBe('2026-02-17')
        expect(toISODate(new Date(2026, 0, 5))).toBe('2026-01-05')
    })
})
