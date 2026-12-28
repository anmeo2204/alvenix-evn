import {FileText, Home, ShieldCheck, Users} from 'lucide-react'
import type {MenuItem, MenuSection} from '@/types/menu'
import {rolesMenuItems} from '@/features/roles/menu'
import {contentMenuItems} from '@/features/content/menu'
import {taxonomyMenuItems} from '@/features/taxonomy/menu'
import {calendarMenuItems} from '@/features/calendar/registration'
import {mediaMenuItems} from '@/features/media/menu'
import {staffMenuItems} from '@/features/staff/menu'
import {rosterMenuItems} from '@/features/roster/registration'
import {rosterreportMenuItems} from '@/features/rosterreport/registration'

export type {MenuItem, MenuSection}

/** Sidebar navigation — product base starts with Home only. */
export const menu: MenuSection[] = [
    {
        key: 'dashboard',
        heading: 'Dashboard',
        icon: Home,
        items: [
            {key: 'home', label: 'Home', icon: Home, to: '/'},
            // Groups collapse into accordions (hidden entirely when the user can read none of their children).
            {
                key: 'groupAccess',
                label: 'Access',
                icon: ShieldCheck,
                children: [
                    {
                        key: 'users',
                        label: 'Users',
                        icon: Users,
                        to: '/users',
                        requiredPermission: 'users.read',
                    },
                    ...rolesMenuItems,
                ],
            },
            {
                key: 'groupContent',
                label: 'Content',
                icon: FileText,
                children: [...contentMenuItems, ...taxonomyMenuItems, ...mediaMenuItems],
            },
            // Roster features sit at the top level, not inside a group.
            ...rosterMenuItems,
            ...staffMenuItems,
            ...calendarMenuItems,
            ...rosterreportMenuItems,
        ],
    },
]
