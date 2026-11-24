import type {Permission} from '@/features/identity/permissions'
import type {ReactNode} from 'react'
import {LoginRoute} from '@/features/identity/LoginRoute'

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

export const appRoutes: AppRoute[] = []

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
