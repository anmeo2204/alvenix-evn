import type {ReactNode} from 'react'
import {motion} from 'motion/react'
import {ButtonSizeProvider, Breadcrumbs, type Crumb} from '@/components/ui'
import {useDocumentTitle} from '@/hooks/useDocumentTitle'
import {DURATION, EASE_OUT, spring} from '@/lib/motion'

export type {Crumb}

interface PageHeaderProps {
    title: string
    /** Explicit breadcrumb trail; when omitted it auto-derives from the route. */
    breadcrumbs?: Crumb[]
    action?: ReactNode
}

/**
 * Slim page-context bar (h-11) that sits just under the header. Title +
 * inline breadcrumb on the left, action on the right. The edge-bleed margins
 * let its border/background span the full content width when sticky.
 */
export function PageHeader({title, breadcrumbs, action}: PageHeaderProps) {
    // Keep the browser-tab title in sync with the visible page title.
    useDocumentTitle(title)
    return (
        <div className="page-header -mx-4 -mt-6 mb-6 flex h-11 items-center justify-between gap-3 border-b border-border bg-surface px-4 lg:-mx-6 lg:-mt-6 lg:px-6">
            <div className="flex min-w-0 items-center gap-2 overflow-hidden text-sm">
                <motion.span
                    className="min-w-0 truncate font-semibold text-foreground"
                    title={title}
                    initial={{opacity: 0, y: 6}}
                    animate={{opacity: 1, y: 0}}
                    transition={{duration: DURATION.base, ease: EASE_OUT}}
                >
                    {title}
                </motion.span>
                {/* Below sm the trail is dropped so the title keeps the room. */}
                <div className="hidden shrink-0 items-center gap-2 sm:flex">
                    <span className="text-muted-foreground/50">·</span>
                    <Breadcrumbs items={breadcrumbs} />
                </div>
            </div>
            {action && (
                <motion.div
                    className="flex shrink-0 items-center gap-2"
                    initial={{opacity: 0, scale: 0.9}}
                    animate={{opacity: 1, scale: 1}}
                    transition={{...spring, delay: 0.12}}
                >
                    <ButtonSizeProvider size="sm">{action}</ButtonSizeProvider>
                </motion.div>
            )}
        </div>
    )
}
