import type {MenuItem} from '@/types/menu'
import {Shield, KeyRound} from 'lucide-react'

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
