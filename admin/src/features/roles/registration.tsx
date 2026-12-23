import type {AppRoute} from '@/routes'
import {RolesPage} from './RolesPage'
import {PermissionsPage} from './PermissionsPage'

export {rolesMenuItems} from './menu'

export const rolesRoutes: AppRoute[] = [
    {path: '/roles', element: <RolesPage />, requiredPermission: 'roles.read'},
    {path: '/permissions', element: <PermissionsPage />, requiredPermission: 'roles.read'},
]
