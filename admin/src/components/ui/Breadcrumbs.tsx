import {Link} from 'react-router-dom'
import {motion} from 'motion/react'
import {ChevronRight} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {staggerContainer, headerStaggerItem} from '@/lib/motion'
import {useLayout} from '@/context/LayoutContext'
import {cn} from '@/lib/cn'

export interface Crumb {
    label: string
    to?: string
}

interface BreadcrumbsProps {
    items?: Crumb[]
    className?: string
}

/** Pure presentational breadcrumb trail; route derivation lives in `PageHeader`. */
export function Breadcrumbs({items = [], className}: BreadcrumbsProps) {
    const {t} = useTranslation('common')
    const own = useLayout().config.pageTransition === 'none' // else the page transition already animates it in

    if (items.length === 0) return null

    return (
        <motion.nav
            aria-label={t('breadcrumb')}
            variants={staggerContainer}
            initial={own ? 'hidden' : false}
            animate="visible"
            className={cn(
                'flex min-w-0 items-center gap-1 overflow-hidden text-xs text-muted-foreground',
                className,
            )}
        >
            {items.map((c, i) => {
                const last = i === items.length - 1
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
