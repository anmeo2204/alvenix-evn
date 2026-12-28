import {describe, expect, it, vi} from 'vitest'
import {listEmployees} from './api'
import {staffMenuItems, staffRoutes} from './registration'

vi.mock('@/lib/api', () => ({apiRequest: vi.fn((_path, options) => Promise.resolve(options))}))

describe('staff feature', () => {
    it('builds list filters and gates requests with staff.list', async () => {
        const request = await listEmployees(
            {q: '  Linh ', active: 'false', page: 3},
            new AbortController().signal,
        )
        expect(request).toMatchObject({requiredPermission: 'staff.list'})
        expect((await import('@/lib/api')).apiRequest).toHaveBeenCalledWith(
            '/staff/employees?page=3&per_page=20&q=Linh&active=false',
            expect.objectContaining({requiredPermission: 'staff.list'}),
        )
    })
    it('registers staff pages and menu behind their permissions', () => {
        expect(staffRoutes.map(({path, requiredPermission}) => [path, requiredPermission])).toEqual([
            ['/staff', 'staff.list'],
            ['/staff/new', 'staff.create'],
            ['/staff/:id', 'staff.read'],
        ])
        expect(staffMenuItems.map(({to, requiredPermission}) => [to, requiredPermission])).toEqual([
            ['/staff', 'staff.list'],
        ])
    })
})
