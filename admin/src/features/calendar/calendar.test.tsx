import {fireEvent, screen, waitFor} from '@testing-library/react'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {json, renderApp, type Handler} from '@/test/renderApp'
import {CalendarHolidays} from './CalendarPage'

const saved = {id: '1', day: '2026-01-01', label: 'New Year', lunar_label: null, kind: 'off'}
const tet = {
    day: '2026-02-17T00:00:00Z',
    label: 'Tết Nguyên đán',
    lunar_label: 'Mùng 1 Tết',
    kind: 'off',
    exists: false,
}
const api =
    (writes: Handler): Handler =>
    (path, method, body) =>
        path.startsWith('/calendar/holidays/suggestions')
            ? json({items: [{...saved, exists: true}, tet]})
            : path.startsWith('/calendar/holidays') && method === 'GET'
              ? json({items: [saved]})
              : writes(path, method, body)

describe('CalendarHolidays', () => {
    // The page opens on the current year; pin it so the year tabs match the fixtures.
    beforeEach(() => {
        vi.useFakeTimers({toFake: ['Date']})
        vi.setSystemTime(new Date(2026, 5, 1))
    })
    afterEach(() => vi.useRealTimers())

    it('lists saved and suggested days of the year, with year tabs ahead', async () => {
        renderApp(<CalendarHolidays />, {permissions: ['calendar.list'], handler: api(() => undefined)})
        expect(await screen.findByText('New Year')).toBeTruthy()
        expect(screen.getByText('Tết Nguyên đán')).toBeTruthy()
        expect(screen.getByText('01/01/2026')).toBeTruthy()
        expect(screen.getByText('Saved')).toBeTruthy()
        expect(screen.getByText('Suggested')).toBeTruthy()
        // The day that already exists is not suggested twice.
        expect(screen.getAllByText('New Year')).toHaveLength(1)
        expect(['2026', '2027', '2028', '2029'].every((y) => screen.getByRole('tab', {name: y}))).toBe(true)
        expect(screen.queryByRole('button', {name: 'Add'})).toBeNull()
    })

    it('edits a saved holiday', async () => {
        const {writes} = renderApp(<CalendarHolidays />, {
            permissions: ['calendar.list', 'calendar.update'],
            handler: api((_p, method) => (method === 'PUT' ? json({...saved, label: 'Holiday'}) : undefined)),
        })
        fireEvent.click(await screen.findByRole('button', {name: 'Edit'}))
        fireEvent.change(screen.getByLabelText(/^Label/), {target: {value: 'Holiday'}})
        fireEvent.click(screen.getByRole('button', {name: 'Save'}))
        await waitFor(() => expect(writes).toHaveLength(1))
        expect(writes[0].body).toMatchObject({day: '2026-01-01T00:00:00Z', label: 'Holiday', kind: 'off'})
    })

    it('saves every suggested day at once', async () => {
        const {writes} = renderApp(<CalendarHolidays />, {
            permissions: ['calendar.list', 'calendar.create'],
            handler: api((_p, method) => (method === 'POST' ? json({...tet, id: 'n'}, 201) : undefined)),
        })
        fireEvent.click(await screen.findByRole('button', {name: 'Save 1 suggested days'}))
        await waitFor(() => expect(writes).toHaveLength(1))
        expect(writes[0].body).toEqual({
            day: '2026-02-17T00:00:00Z',
            label: 'Tết Nguyên đán',
            lunar_label: 'Mùng 1 Tết',
            kind: 'off',
        })
    })
})
