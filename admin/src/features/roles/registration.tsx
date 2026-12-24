import type {AppRoute} from '@/routes'
import {RolesPage} from './RolesPage'
import {RoleDetailPage} from './RoleDetailPage'
import {PermissionsPage} from './PermissionsPage'

export {rolesMenuItems} from './menu'

export const rolesRoutes: AppRoute[] = [
    {path: '/roles', element: <RolesPage />, requiredPermission: 'roles.read'},
    {path: '/roles/new', element: <RoleDetailPage creating />, requiredPermission: 'roles.manage'},
    {path: '/roles/:id', element: <RoleDetailPage />, requiredPermission: 'roles.read'},
    {path: '/permissions', element: <PermissionsPage />, requiredPermission: 'roles.read'},
]
