import {useLayoutEffect, useState, type ReactNode} from 'react'
import {createPortal} from 'react-dom'
import {useLocation} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {motion} from 'motion/react'
import {ButtonSizeProvider, Breadcrumbs, type Crumb} from '@/components/ui'
import {usePermissionMenu} from '@/features/identity/usePermissionMenu'
import {useLayout} from '@/context/LayoutContext'
import {useDocumentTitle} from '@/hooks/useDocumentTitle'
import {DURATION, EASE_OUT, spring} from '@/lib/motion'
import type {MenuItem} from '@/types/menu'

export type {Crumb}

export const PAGE_HEADER_SLOT = 'page-header-slot'

function findTrail(items: MenuItem[], path: string, acc: MenuItem[] = []): MenuItem[] | null {
    for (const it of items) {
        const next = [...acc, it]
        if (it.to === path) return next
        if (it.children) {
            const r = findTrail(it.children, path, next)
            if (r) return r
        }
    }
    return null
}

interface PageHeaderProps {
    title: string
    /** Explicit breadcrumb trail; when omitted it auto-derives from the route. */
    breadcrumbs?: Crumb[]
    action?: ReactNode
}

/**
 * Slim page-context bar (h-11) just under the header, full width like it. Title +
 * inline breadcrumb on the left, action on the right.
 */
export function PageHeader({title, breadcrumbs, action}: PageHeaderProps) {
    // Keep the browser-tab title in sync with the visible page title.
    useDocumentTitle(title)
    // A page transition is already animating the page in; skip the bar's own entrance so effects don't stack.
    const own = useLayout().config.pageTransition === 'none'
    const menu = usePermissionMenu()
    const {pathname} = useLocation()
    const {t} = useTranslation('nav')
    // Portal into the slot above <main> so the bar escapes the content padding; inline when no slot (tests, bare routes).
    // Resolved at first render (the slot already exists after the first navigation) so the bar mounts once, not inline then again in the portal.
    const [slot, setSlot] = useState(() => document.getElementById(PAGE_HEADER_SLOT))
    useLayoutEffect(() => setSlot((s) => s ?? document.getElementById(PAGE_HEADER_SLOT)), [])

    const home: Crumb = {label: t('home'), to: '/'}
    const trailTo = (path: string): Crumb[] => {
        for (const s of menu) {
            const r = findTrail(s.items, path)
            if (r) return [{label: t(s.key)}, ...r.map((it) => ({label: t(it.key), to: it.to}))]
        }
        return []
    }
    // Manual crumbs start at their parent page; prefix Home + menu section so every trail spans the same ends.
    const first = breadcrumbs?.[0]?.to
    const resolvedBreadcrumbs = breadcrumbs
        ? [home, ...(first ? trailTo(first).slice(0, -1) : []), ...breadcrumbs]
        : pathname === '/'
          ? [home]
          : [home, ...trailTo(pathname)]

    const bar = (
        <div className="page-header flex h-11 items-center justify-between gap-3 border-b border-border bg-surface px-2 sm:px-4 lg:px-6">
            <div className="flex min-w-0 items-center gap-2 overflow-hidden text-sm">
                <motion.span
                    className="min-w-0 truncate font-semibold text-foreground"
                    title={title}
                    initial={own ? {opacity: 0, y: 6} : false}
                    animate={{opacity: 1, y: 0}}
                    transition={{duration: DURATION.base, ease: EASE_OUT}}
                >
                    {title}
                </motion.span>
                {/* Below sm the trail is dropped so the title keeps the room. */}
                <div className="hidden shrink-0 items-center gap-2 sm:flex">
                    <span className="text-muted-foreground/50">·</span>
                    <Breadcrumbs items={resolvedBreadcrumbs} />
                </div>
            </div>
            {action && (
                <motion.div
                    className="flex shrink-0 items-center gap-2"
                    initial={own ? {opacity: 0, scale: 0.9} : false}
                    animate={{opacity: 1, scale: 1}}
                    transition={{...spring, delay: 0.12}}
                >
                    <ButtonSizeProvider size="sm">{action}</ButtonSizeProvider>
                </motion.div>
            )}
        </div>
    )
    return slot ? createPortal(bar, slot) : <div className="-mx-4 -mt-6 mb-6 lg:-mx-6">{bar}</div>
}
