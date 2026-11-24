import {usePermissionMenu} from '@/features/identity/usePermissionMenu'
import {Link, useLocation} from 'react-router-dom'
import {motion} from 'motion/react'
import {ChevronRight} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {type MenuItem} from '@/data/menu'
import {staggerContainer, headerStaggerItem} from '@/lib/motion'
import {cn} from '@/lib/cn'

export interface Crumb {
    label: string
    to?: string
}

/** Walk a section's items to the one matching `path`, returning the ancestor trail. */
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

interface BreadcrumbsProps {
    /** Explicit crumbs; when omitted they're derived from the route via the menu. */
    items?: Crumb[]
    className?: string
}

/**
 * Reusable breadcrumb trail. Pass `items` to render an explicit trail, or omit it
 * to auto-derive one from the current route against the sidebar `menu` (single
 * source of truth). Used by `PageHeader`.
 */
export function Breadcrumbs({items, className}: BreadcrumbsProps) {
    const menu = usePermissionMenu()
    const {pathname} = useLocation()
    const {t} = useTranslation(['nav', 'common'])

    let crumbs = items
    if (!crumbs) {
        const home: Crumb = {label: t('nav:home'), to: '/'}
        if (pathname === '/') {
            crumbs = [home]
        } else {
            let trail: Crumb[] = []
            for (const s of menu) {
                const r = findTrail(s.items, pathname)
                if (r) {
                    trail = [
                        {label: t(`nav:${s.key}`)},
                        ...r.map((it) => ({label: t(`nav:${it.key}`), to: it.to})),
                    ]
                    break
                }
            }
            crumbs = [home, ...trail]
        }
    }

    if (crumbs.length === 0) return null

    return (
        <motion.nav
            aria-label={t('common:breadcrumb')}
            variants={staggerContainer}
            initial="hidden"
            animate="visible"
            className={cn(
                'flex min-w-0 items-center gap-1 overflow-hidden text-xs text-muted-foreground',
                className,
            )}
        >
            {crumbs.map((c, i) => {
                const last = i === crumbs!.length - 1
                return (
                    <motion.span
                        key={i}
                        variants={headerStaggerItem}
                        className="flex shrink-0 items-center gap-1"
                    >
                        {i > 0 && <ChevronRight className="h-3 w-3" />}
                        {c.to && !last ? (
                            <Link to={c.to} className="hover:text-foreground">
                                {c.label}
                            </Link>
                        ) : (
                            <span className={cn(last && 'text-foreground')}>{c.label}</span>
                        )}
                    </motion.span>
                )
            })}
        </motion.nav>
    )
}
