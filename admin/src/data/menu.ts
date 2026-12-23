import {Home, Users} from 'lucide-react'
import type {MenuItem, MenuSection} from '@/types/menu'
import {rolesMenuItems} from '@/features/roles/menu'
import {contentMenuItems} from '@/features/content/menu'
import {taxonomyMenuItems} from '@/features/taxonomy/menu'
import {mediaMenuItems} from '@/features/media/menu'

export type {MenuItem, MenuSection}

/** Sidebar navigation — product base starts with Home only. */
export const menu: MenuSection[] = [
    {
        key: 'dashboard',
        heading: 'Dashboard',
        icon: Home,
        items: [
            {key: 'home', label: 'Home', icon: Home, to: '/'},
            {key: 'users', label: 'Users', icon: Users, to: '/users', requiredPermission: 'users.read'},
            ...rolesMenuItems,
            ...contentMenuItems,
            ...taxonomyMenuItems,
            ...mediaMenuItems,
        ],
    },
]
