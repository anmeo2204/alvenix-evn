import {fireEvent, screen, waitFor} from '@testing-library/react'
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest'
import {renderApp, json} from '@/test/renderApp'
import {RosterPage} from './RosterPage'
import {totals} from './totals'
import type {Assignment, OffDay} from './api'

describe('roster', () => {
    // The page opens on the current month; pin it to October 2026 to match the fixtures.
    beforeEach(() => {
        vi.useFakeTimers({toFake: ['Date']})
        vi.setSystemTime(new Date(2026, 9, 15))
    })
    afterEach(() => vi.useRealTimers())
    it('calculates shift, night and work totals', () => {
        const a: Assignment[] = [
            {id: '1', employee_id: 'e', shift_code: 'HC', date: '2026-10-01'},
            {id: '2', employee_id: 'e', shift_code: 'C33', date: '2026-10-02'},
        ]
        const o: OffDay[] = [{id: '3', employee_id: 'e', kind: 'comp', note: '', date: '2026-10-03'}]
        expect(totals(a, 'e', o)).toEqual({shifts: 1, nights: 1, work: 3})
    })
    it('renders violations and makes locked month read-only', async () => {
        renderApp(<RosterPage />, {
            permissions: ['roster.read'],
            handler: (path) =>
                path.startsWith('/roster/months/') && path.endsWith('/validate')
                    ? json({
                          violations: [
                              {
                                  code: 'SLOT_MISSING',
                                  date: '2026-10-01',
                                  employee_id: 'e',
                                  message: 'missing',
                              },
                          ],
                          warnings: [],
                      })
                    : path.startsWith('/roster/months/')
                      ? json({
                            status: 'locked',
                            assignments: [{id: 'a', employee_id: 'e', shift_code: 'C11', date: '2026-10-01'}],
                            off_days: [],
                            shift_types: [],
                        })
                      : path.startsWith('/staff/employees')
                        ? json({
                              items: [{id: 'e', short_name: 'An', active: true}],
                              pagination: {page: 1, per_page: 20, total: 1, total_pages: 1},
                          })
                        : path.startsWith('/roster/swaps')
                          ? json({items: []})
                          : path.startsWith('/calendar/holidays')
                            ? json({items: []})
                            : undefined,
        })
        expect(await screen.findByText(/Missing required shift/)).toBeTruthy()
        expect(screen.getByText('C11').className).toContain('font-semibold')
        expect(screen.queryByRole('combobox', {name: /An 2026-10-01/})).toBeNull()
    })
    it('opens a swap request form for published assignments', async () => {
        renderApp(<RosterPage />, {
            permissions: ['roster.read', 'roster.swap'],
            handler: (path) =>
                path.startsWith('/roster/months/') && path.endsWith('/validate')
                    ? json({violations: [], warnings: []})
                    : path.startsWith('/roster/months/')
                      ? json({
                            status: 'published',
                            assignments: [{id: 'a', employee_id: 'e', shift_code: 'C11', date: '2026-10-01'}],
                            off_days: [],
                            shift_types: [],
                        })
                      : path.startsWith('/staff/employees')
                        ? json({
                              items: [
                                  {id: 'e', short_name: 'An', active: true},
                                  {id: 'other', short_name: 'Binh', active: true},
                              ],
                              pagination: {page: 1, per_page: 20, total: 2, total_pages: 1},
                          })
                        : path.startsWith('/calendar/holidays')
                          ? json({items: []})
                          : path.startsWith('/roster/swaps')
                            ? json({items: []})
                            : undefined,
        })
        fireEvent.click(await screen.findByRole('button', {name: 'Request swap'}))
        expect(await screen.findByLabelText(/^Recipient/)).toBeTruthy()
        expect(screen.getByLabelText(/^Reason/)).toBeTruthy()
    })
    it('imports a table pasted from Excel into a draft month', async () => {
        const {writes} = renderApp(<RosterPage />, {
            permissions: ['roster.read', 'roster.update'],
            handler: (path, method) =>
                method === 'POST' && path === '/roster/months/2026/10/import-text'
                    ? json({shifts: 93, hc: 215, shortages: []})
                    : path.endsWith('/validate')
                      ? json({violations: [], warnings: []})
                      : path.startsWith('/roster/months/')
                        ? json({
                              status: 'draft',
                              norm_days: 22,
                              assignments: [],
                              off_days: [],
                              shift_types: [],
                          })
                        : path.startsWith('/staff/employees')
                          ? json({
                                items: ['An', 'Binh', 'Chi'].map((n) => ({
                                    id: n,
                                    short_name: n,
                                    active: true,
                                })),
                                pagination: {page: 1, per_page: 20, total: 3, total_pages: 1},
                            })
                          : path.startsWith('/roster/swaps') || path.startsWith('/calendar/holidays')
                            ? json({items: []})
                            : undefined,
        })
        expect(await screen.findByText('Work days this month: 22')).toBeTruthy()
        fireEvent.click(await screen.findByText('Paste from Excel'))
        fireEvent.change(await screen.findByLabelText('Paste from Excel'), {
            target: {value: 'CA I\tCA II\tCA III\nAn\tBinh\tChi'},
        })
        expect(screen.getByText(/Found CA I, CA II, CA III columns · 1 day rows/)).toBeTruthy()
        expect(
            screen.getAllByText('Binh').some((el) => el.closest('td')?.className.includes('bg-primary/10')),
        ).toBe(true)
        fireEvent.click(screen.getByRole('button', {name: 'Import'}))
        fireEvent.click(await screen.findByRole('button', {name: 'Replace roster'}))
        await waitFor(() => expect(writes).toHaveLength(1))
        expect(writes[0].body).toEqual({text: 'CA I\tCA II\tCA III\nAn\tBinh\tChi'})
        expect(await screen.findByText(/Imported 93 shifts/)).toBeTruthy()
    })
    it('sends the edited cell date as RFC 3339 (the API rejects plain dates in JSON)', async () => {
        const {writes} = renderApp(<RosterPage />, {
            permissions: ['roster.read', 'roster.update'],
            handler: (path, method) =>
                method === 'PUT' && path === '/roster/assignments'
                    ? json({ok: true})
                    : path.endsWith('/validate')
                      ? json({violations: [], warnings: []})
                      : path.startsWith('/roster/months/')
                        ? json({
                              status: 'draft',
                              norm_days: 22,
                              assignments: [],
                              off_days: [],
                              shift_types: [
                                  {code: 'C22', name: 'Ca II', comp_hours: 0.5, counts_as_shift: true},
                              ],
                          })
                        : path.startsWith('/staff/employees')
                          ? json({
                                items: [{id: 'e', short_name: 'An', active: true}],
                                pagination: {page: 1, per_page: 20, total: 1, total_pages: 1},
                            })
                          : path.startsWith('/roster/swaps') || path.startsWith('/calendar/holidays')
                            ? json({items: []})
                            : undefined,
        })
        fireEvent.change(await screen.findByRole('combobox', {name: 'An 2026-10-01'}), {
            target: {value: 'C22'},
        })
        await waitFor(() => expect(writes).toHaveLength(1))
        expect(writes[0].body).toEqual({date: '2026-10-01T00:00:00Z', employee_id: 'e', shift_code: 'C22'})
    })
    it('rings the HC cell that follows a night shift', async () => {
        renderApp(<RosterPage />, {
            permissions: ['roster.read'],
            handler: (path) =>
                path.endsWith('/validate')
                    ? json({
                          violations: [],
                          warnings: [
                              {code: 'WARN_HC_AFTER_C33', date: '2026-10-02', employee_id: 'e', message: 'x'},
                          ],
                      })
                    : path.startsWith('/roster/months/')
                      ? json({
                            status: 'locked',
                            norm_days: 22,
                            assignments: [
                                {id: 'a', employee_id: 'e', shift_code: 'C33', date: '2026-10-01'},
                                {id: 'b', employee_id: 'e', shift_code: 'HC', date: '2026-10-02'},
                            ],
                            off_days: [],
                            shift_types: [],
                        })
                      : path.startsWith('/staff/employees')
                        ? json({
                              items: [{id: 'e', short_name: 'An', active: true}],
                              pagination: {page: 1, per_page: 20, total: 1, total_pages: 1},
                          })
                        : path.startsWith('/roster/swaps') || path.startsWith('/calendar/holidays')
                          ? json({items: []})
                          : undefined,
        })
        const cell = (await screen.findByText('HC')).closest('td')!
        expect(cell.className).toContain('ring-warning')
        expect(cell.title).toBe('Office day right after a night shift (C33)')
        expect(screen.getByText('C33').closest('td')!.className).not.toContain('ring-warning')
    })
    it('asks which sheet to import when the workbook has several', async () => {
        const {writes} = renderApp(<RosterPage />, {
            permissions: ['roster.read', 'roster.update'],
            handler: (path, method) =>
                method === 'POST' && path === '/roster/months/2026/10/import/sheets'
                    ? json({sheets: ['Info', 'T9', 'T10'], suggested: 'T10'})
                    : method === 'POST' && path.startsWith('/roster/months/2026/10/import?')
                      ? json({shifts: 93, hc: 215, shortages: [], sheet: 'T9'})
                      : path.endsWith('/validate')
                        ? json({violations: [], warnings: []})
                        : path.startsWith('/roster/months/')
                          ? json({
                                status: 'draft',
                                norm_days: 22,
                                assignments: [],
                                off_days: [],
                                shift_types: [],
                            })
                          : path.startsWith('/staff/employees')
                            ? json({items: [], pagination: {page: 1, per_page: 20, total: 0, total_pages: 1}})
                            : path.startsWith('/roster/swaps') || path.startsWith('/calendar/holidays')
                              ? json({items: []})
                              : undefined,
        })
        const input = await screen.findByLabelText('Upload duty schedule (xlsx)')
        fireEvent.change(input, {target: {files: [new File(['x'], 'lich.xlsx')]}})
        expect(await screen.findByText('Choose the sheet to import')).toBeTruthy()
        expect(screen.getByText('T10')).toBeTruthy() // suggested sheet preselected
        fireEvent.click(screen.getByRole('button', {name: 'Replace roster'}))
        await waitFor(() =>
            expect(writes.map((w) => w.url)).toContain('/roster/months/2026/10/import?sheet=T10'),
        )
        expect(await screen.findByText(/sheet "T9"/)).toBeTruthy()
    })
    it('resets the draft month after a danger confirmation', async () => {
        const {writes} = renderApp(<RosterPage />, {
            permissions: ['roster.read', 'roster.update'],
            handler: (path, method) =>
                method === 'DELETE' && path === '/roster/months/2026/10/assignments'
                    ? json({ok: true})
                    : path.endsWith('/validate')
                      ? json({violations: [], warnings: []})
                      : path.startsWith('/roster/months/')
                        ? json({
                              status: 'draft',
                              norm_days: 22,
                              assignments: [
                                  {id: 'a', employee_id: 'e', shift_code: 'C11', date: '2026-10-01'},
                              ],
                              off_days: [],
                              shift_types: [],
                          })
                        : path.startsWith('/staff/employees')
                          ? json({items: [], pagination: {page: 1, per_page: 20, total: 0, total_pages: 1}})
                          : path.startsWith('/roster/swaps') || path.startsWith('/calendar/holidays')
                            ? json({items: []})
                            : undefined,
        })
        fireEvent.click(await screen.findByRole('button', {name: 'Clear roster'}))
        expect(await screen.findByText('Clear the whole roster of 10/2026?')).toBeTruthy()
        const confirm = screen.getAllByRole('button', {name: 'Clear roster'})
        fireEvent.click(confirm[confirm.length - 1])
        await waitFor(() => expect(writes).toEqual([expect.objectContaining({method: 'DELETE'})]))
    })
    it('shows the people of an old month: leavers stay, new hires are not added', async () => {
        renderApp(<RosterPage />, {
            permissions: ['roster.read'],
            handler: (path) =>
                path.endsWith('/validate')
                    ? json({violations: [], warnings: []})
                    : path.startsWith('/roster/months/')
                      ? json({
                            status: 'published',
                            norm_days: 22,
                            assignments: [
                                {id: 'a', employee_id: 'left', shift_code: 'C11', date: '2026-09-01'},
                            ],
                            off_days: [],
                            shift_types: [],
                        })
                      : path.startsWith('/staff/employees')
                        ? json({
                              items: [
                                  {id: 'left', short_name: 'Leaver', active: false},
                                  {id: 'new', short_name: 'Newbie', active: true},
                              ],
                              pagination: {page: 1, per_page: 20, total: 2, total_pages: 1},
                          })
                        : path.startsWith('/roster/swaps') || path.startsWith('/calendar/holidays')
                          ? json({items: []})
                          : undefined,
        })
        expect(await screen.findByText('Leaver')).toBeTruthy()
        expect(screen.getByText('Left')).toBeTruthy()
        expect(screen.queryByText('Newbie')).toBeNull()
    })
    it('marks holidays in the day header with a tooltip', async () => {
        renderApp(<RosterPage />, {
            permissions: ['roster.read'],
            handler: (path) =>
                path.endsWith('/validate')
                    ? json({violations: [], warnings: []})
                    : path.startsWith('/roster/months/')
                      ? json({status: 'draft', norm_days: 22, assignments: [], off_days: [], shift_types: []})
                      : path.startsWith('/staff/employees')
                        ? json({items: [], pagination: {page: 1, per_page: 20, total: 0, total_pages: 1}})
                        : path.startsWith('/calendar/holidays')
                          ? json({
                                items: [
                                    {
                                        id: 'h',
                                        day: '2026-10-20T00:00:00Z',
                                        label: 'Ngày Phụ nữ',
                                        lunar_label: null,
                                        kind: 'note',
                                    },
                                ],
                            })
                          : path.startsWith('/roster/swaps')
                            ? json({items: []})
                            : undefined,
        })
        expect(await screen.findByRole('button', {name: 'Ngày Phụ nữ'})).toBeTruthy()
        expect(screen.getByRole('tooltip').textContent).toBe('Ngày Phụ nữ · Note')
    })
    it('lists active employees in a month with no data yet, even a past one', async () => {
        renderApp(<RosterPage />, {
            permissions: ['roster.read'],
            route: '/',
            handler: (path) =>
                path.endsWith('/validate')
                    ? json({violations: [], warnings: []})
                    : path.startsWith('/roster/months/')
                      ? json({
                            status: 'locked',
                            norm_days: 22,
                            assignments: [],
                            off_days: [],
                            shift_types: [],
                        })
                      : path.startsWith('/staff/employees')
                        ? json({
                              items: [
                                  {id: 'a', short_name: 'An', active: true},
                                  {id: 'x', short_name: 'Gone', active: false},
                              ],
                              pagination: {page: 1, per_page: 20, total: 2, total_pages: 1},
                          })
                        : path.startsWith('/roster/swaps') || path.startsWith('/calendar/holidays')
                          ? json({items: []})
                          : undefined,
        })
        expect(await screen.findByText('An')).toBeTruthy()
        expect(screen.queryByText('Gone')).toBeNull()
    })
    it('lets a misspelt pasted name be fixed in place before importing', async () => {
        const {writes} = renderApp(<RosterPage />, {
            permissions: ['roster.read', 'roster.update'],
            handler: (path, method) =>
                method === 'POST' && path.endsWith('/import-text')
                    ? json({shifts: 3, hc: 0, shortages: []})
                    : path.endsWith('/validate')
                      ? json({violations: [], warnings: []})
                      : path.startsWith('/roster/months/')
                        ? json({
                              status: 'draft',
                              norm_days: 22,
                              assignments: [],
                              off_days: [],
                              shift_types: [],
                          })
                        : path.startsWith('/staff/employees')
                          ? json({
                                items: [
                                    {id: '1', short_name: 'An', active: true},
                                    {id: '2', short_name: 'Binh', active: true},
                                    {id: '3', short_name: 'Chi', active: true},
                                ],
                                pagination: {page: 1, per_page: 20, total: 3, total_pages: 1},
                            })
                          : path.startsWith('/roster/swaps') || path.startsWith('/calendar/holidays')
                            ? json({items: []})
                            : undefined,
        })
        fireEvent.click(await screen.findByText('Paste from Excel'))
        fireEvent.change(await screen.findByLabelText('Paste from Excel'), {
            target: {value: 'CA I\tCA II\tCA III\nAn\tBinhh\tChi'},
        })
        expect(await screen.findByText(/1 names match no employee/)).toBeTruthy()
        expect((screen.getByRole('button', {name: 'Import'}) as HTMLButtonElement).disabled).toBe(true)
        const fix = screen.getByLabelText('Pick the employee for "Binhh"')
        fireEvent.keyDown(fix, {key: 'ArrowDown'})
        fireEvent.click(await screen.findByRole('option', {name: 'Binh'}))
        await waitFor(() => expect(screen.queryByText(/names match no employee/)).toBeNull())
        fireEvent.click(screen.getByRole('button', {name: 'Import'}))
        fireEvent.click(await screen.findByRole('button', {name: 'Replace roster'}))
        await waitFor(() => expect(writes).toHaveLength(1))
        expect(writes[0].body).toEqual({text: 'CA I\tCA II\tCA III\nAn\tBinh\tChi'})
    })
})
