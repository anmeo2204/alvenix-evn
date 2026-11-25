import type {AppRoute} from '@/routes'
import type {MenuItem} from '@/data/menu'
import {Shield, KeyRound} from 'lucide-react'
import {RolesPage} from './RolesPage'
import {PermissionsPage} from './PermissionsPage'
export const rolesRoutes: AppRoute[] = [
    {path: '/roles', element: <RolesPage />, requiredPermission: 'roles.read'},
    {path: '/permissions', element: <PermissionsPage />, requiredPermission: 'roles.read'},
]
export const rolesMenuItems: MenuItem[] = [
    {key: 'roles', label: 'Roles', to: '/roles', icon: Shield, requiredPermission: 'roles.read'},
    {
        key: 'permissions',
        label: 'Permissions',
        to: '/permissions',
        icon: KeyRound,
        requiredPermission: 'roles.read',
    },
]
