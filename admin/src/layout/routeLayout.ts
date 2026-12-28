import {matchPath, useLocation} from 'react-router-dom'
import {appRoutes, authRoutes, routePresentation} from '@/routes'
import {menu, type MenuItem} from '@/data/menu'

/**
 * Every path the SPA router can match: the `/` index, real routes (`appRoutes`), all sidebar menu
 * leaves (each renders a real page or a titled `Placeholder`), and the standalone auth pages. A
 * pathname in none of these is a genuine 404, handled by the `*` catch-all in `App.tsx`.
 */
const collectPaths = (items: MenuItem[], set: Set<string>) => {
    for (const it of items) {
        if (it.to) set.add(it.to)
        if (it.children) collectPaths(it.children, set)
    }
}
const KNOWN_PATHS = (() => {
    const set = new Set<string>(['/'])
    appRoutes.forEach((r) => set.add(r.path))
    Object.keys(authRoutes).forEach((p) => set.add(p))
    menu.forEach((s) => collectPaths(s.items, set))
    return set
})()

/**
 * Route-forced presentation overrides, derived from the route registry (`@/routes`). Some full-page
 * routes always render without the sidebar (and with tweaked footer / widgets / full-bleed padding)
 * regardless of the user's saved layout config — e.g. the chat workspace (brings its own rail +
 * pinned footer) and the pricing page (marketing-style landing, no sidebar/chat widgets).
 *
 * Presentation-only — the persisted config (customizer state) is never touched, so every other
 * route keeps the user's own settings. To force presentation on a route, set the flags on its
 * `appRoutes` entry in `@/routes`; nothing else needs editing.
 */
export function useRouteLayout() {
    const {pathname} = useLocation()
    const p = routePresentation.get(pathname)
    // Unmatched URL → the `*` catch-all renders the immersive `Error404Page`, which sizes itself to
    // the viewport (its own padding + `min-h-[calc(100dvh - header)]`), so it must be full-bleed —
    // otherwise the `<main>` padding double-pads it and it overflows.
    // Patterns such as `/users/:id` never equal a concrete pathname, so match them.
    const isNotFound = ![...KNOWN_PATHS].some((pattern) => matchPath(pattern, pathname))
    return {
        forceHeaderOnly: p?.headerOnly ?? false,
        forceFixedFooter: p?.fixedFooter ?? false,
        forceHideWidgets: p?.hideWidgets ?? false,
        fullBleed: (p?.fullBleed ?? false) || isNotFound,
    }
}
