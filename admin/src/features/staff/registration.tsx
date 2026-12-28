import type {AppRoute} from '@/routes'
import {StaffList} from './StaffList'
import {StaffForm} from './StaffForm'

export {staffMenuItems} from './menu'
export const staffRoutes: AppRoute[] = [
    {path: '/staff', element: <StaffList />, requiredPermission: 'staff.list'},
    {path: '/staff/new', element: <StaffForm />, requiredPermission: 'staff.create'},
    {path: '/staff/:id', element: <StaffForm />, requiredPermission: 'staff.read'},
]
