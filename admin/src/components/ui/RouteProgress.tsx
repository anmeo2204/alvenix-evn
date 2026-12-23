import {useLocation} from 'react-router-dom'
import {motion, useReducedMotion} from 'motion/react'
import {EASE_OUT} from '@/lib/motion'
import {useLayout} from '@/context/LayoutContext'

/**
 * Thin top loading bar that animates across on each route change. Remounts on
 * pathname change (keyed) so it replays: scale across, then fade out. Hidden
 * under reduced motion.
 */
export function RouteProgress() {
    const {pathname} = useLocation()
    const reduce = useReducedMotion()
    // A selected page transition is already the route-change cue; the bar would stack on it.
    const {config} = useLayout()
    if (reduce || config.pageTransition !== 'none') return null
    return (
        <motion.div
            key={pathname}
            className="fixed inset-x-0 top-0 z-[70] h-0.5 origin-left bg-primary"
            initial={{scaleX: 0, opacity: 1}}
            animate={{scaleX: 1, opacity: [1, 1, 0]}}
            transition={{duration: 0.6, ease: EASE_OUT, times: [0, 0.7, 1]}}
        />
    )
}
