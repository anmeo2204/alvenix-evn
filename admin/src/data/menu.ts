import type {Permission} from '@/features/identity/permissions'
import type {LucideIcon} from 'lucide-react'
import {Home, Users} from 'lucide-react'
import type {LayoutConfig} from '@/context/LayoutContext'
import {rolesMenuItems} from '@/features/roles/registration'
import {contentMenuItems} from '@/features/content/registration'
import {taxonomyMenuItems} from '@/features/taxonomy/registration'
import {mediaMenuItems} from '@/features/media/registration'

export interface MenuItem {
    requiredPermission?: Permission
    /** i18n key in the `nav` namespace (also the English label fallback source). */
    key: string
    /** English label — fallback + stable React key. */
    label: string
    to?: string
    icon?: LucideIcon
    /** i18n key (in `nav`) for an optional badge. */
    badgeKey?: string
    /** Applies a layout-config patch on click (Page Layouts shortcuts) — no route. */
    action?: Partial<LayoutConfig>
    children?: MenuItem[]
}

export interface MenuSection {
    /** i18n key (in `nav`) for the section heading. */
    key: string
    /** English heading — fallback; also the dual-sidebar rail tooltip + secondary header. */
    heading: string
    /** Section icon — shown in the dual-sidebar rail. */
    icon: LucideIcon
    items: MenuItem[]
}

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
