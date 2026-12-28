import type {ReactNode} from 'react'
import {motion, useMotionValue, useReducedMotion, useTransform} from 'motion/react'
import {Check, type LucideIcon} from 'lucide-react'
import {cn} from '@/lib/cn'

interface SwipeRowProps {
    children: ReactNode
    /** Fired when swiped left past the threshold. */
    onSwipe?: () => void
    actionIcon?: LucideIcon
    actionLabel?: string
    className?: string
}

/**
 * Swipe-left-to-act list row. Free implementation of the `react-swipe-actions`
 * example: `drag="x"` reveals a colored action behind the row; releasing past
 * the threshold fires `onSwipe`, otherwise it springs back. Drag disabled under
 * reduced motion.
 */
export function SwipeRow({
    children,
    onSwipe,
    actionIcon: Icon = Check,
    actionLabel,
    className,
}: SwipeRowProps) {
    const reduce = useReducedMotion()
    const x = useMotionValue(0)
    const actionOpacity = useTransform(x, [-80, -20, 0], [1, 0.4, 0])

    return (
        <div className={cn('relative overflow-hidden rounded-xl', className)}>
            <motion.div
                style={{opacity: actionOpacity}}
                className="absolute inset-y-0 right-0 flex items-center gap-1.5 px-4 text-sm font-medium text-primary"
                aria-hidden
            >
                <Icon className="h-4 w-4" />
                {actionLabel}
            </motion.div>
            <motion.div
                drag={reduce ? false : 'x'}
                style={{x}}
                dragConstraints={{left: 0, right: 0}}
                dragElastic={{left: 0.7, right: 0}}
                onDragEnd={(_, info) => {
                    if (info.offset.x < -80) onSwipe?.()
                }}
            >
                {children}
            </motion.div>
        </div>
    )
}
