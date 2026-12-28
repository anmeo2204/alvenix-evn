import {screen, waitFor} from '@testing-library/react'
import {describe, expect, it} from 'vitest'
import {renderApp, json} from '@/test/renderApp'
import {StaffList} from './staff/StaffList'
import {RosterPage} from './roster/RosterPage'

const pagination = {page: 1, per_page: 20, total: 0, total_pages: 0}

describe.each([
    ['empty arrays', {items: [], pagination}, {items: []}],
    ['missing keys', {pagination}, {}],
    ['null values', {items: null, pagination}, {items: null}],
])('empty list payloads (%s)', (_name, staffBody, listBody) => {
    it('staff page shows the empty state', async () => {
        renderApp(<StaffList />, {
            permissions: ['staff.list'],
            handler: (path) => (path.startsWith('/staff/employees') ? json(staffBody) : undefined),
        })
        expect(await screen.findByText('No employees found.')).toBeTruthy()
    })
    it('roster page renders without crashing', async () => {
        const {reads} = renderApp(<RosterPage />, {
            permissions: ['roster.read'],
            handler: (path) =>
                path.endsWith('/validate')
                    ? json({violations: null, warnings: null})
                    : path.startsWith('/roster/months/')
                      ? json({status: 'draft', assignments: null, off_days: null, shift_types: null})
                      : path.startsWith('/staff/employees')
                        ? json(staffBody)
                        : path.startsWith('/roster/swaps') || path.startsWith('/calendar/holidays')
                          ? json(listBody)
                          : undefined,
        })
        expect(await screen.findByRole('table')).toBeTruthy()
        await waitFor(() => expect(reads.some((p) => p.startsWith('/calendar/holidays'))).toBe(true))
        await new Promise((resolve) => setTimeout(resolve, 50))
        expect(screen.getByRole('table')).toBeTruthy()
    })
})
