import type {Permission} from '@/features/identity/permissions'
import type {ReactNode} from 'react'
import {UsersList} from '@/features/users/UsersList'
import {UserNew} from '@/features/users/UserNew'
import {UserDetail} from '@/features/users/UserDetail'
import {LoginRoute} from '@/features/identity/LoginRoute'
import {rolesRoutes} from '@/features/roles/registration'
import {contentRoutes} from '@/features/content/registration'
import {taxonomyRoutes} from '@/features/taxonomy/registration'
import {calendarRoutes} from '@/features/calendar/registration'
import {mediaRoutes} from '@/features/media/registration'
import {staffRoutes} from '@/features/staff/registration'
import {rosterRoutes} from '@/features/roster/registration'
import {rosterreportRoutes} from '@/features/rosterreport/registration'
import {profileRoutes} from '@/features/profile/registration'

/**
 * App route registry. Add real pages here as the product grows.
 * Presentation flags force shell chrome for specific routes without touching saved layout config.
 */
export interface AppRoute {
    requiredPermission?: Permission
    path: string
    element: ReactNode
    headerOnly?: boolean
    fixedFooter?: boolean
    hideWidgets?: boolean
    fullBleed?: boolean
}

export const appRoutes: AppRoute[] = [
    {path: '/users', element: <UsersList />, requiredPermission: 'users.read'},
    {path: '/users/new', element: <UserNew />, requiredPermission: 'users.manage'},
    {path: '/users/:id', element: <UserDetail />, requiredPermission: 'users.read'},
    ...rolesRoutes,
    ...contentRoutes,
    ...taxonomyRoutes,
    ...mediaRoutes,
    ...staffRoutes,
    ...calendarRoutes,
    ...rosterRoutes,
    ...rosterreportRoutes,
    ...profileRoutes,
]

/** Standalone auth routes: rendered outside `AppLayout` and the auth guard. */
export const authRoutes: Record<string, ReactNode> = {
    '/auth/login': <LoginRoute />,
}

/** path → presentation overrides derived from `appRoutes`. */
export const routePresentation = new Map(
    appRoutes
        .filter((r) => r.headerOnly || r.fixedFooter || r.hideWidgets || r.fullBleed)
        .map((r) => [
            r.path,
            {
                headerOnly: r.headerOnly,
                fixedFooter: r.fixedFooter,
                hideWidgets: r.hideWidgets,
                fullBleed: r.fullBleed,
            },
        ]),
)
