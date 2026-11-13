import type {ReactNode} from 'react'
import {motion, useReducedMotion} from 'motion/react'
import {DURATION, EASE_OUT, PAGE_TRANSITIONS} from '@/lib/motion'
import {useLayout} from '@/context/LayoutContext'

const BLIND_COUNT = 8

/** Horizontal slats that start covering the page (background-coloured) and
 *  retract top-to-bottom, revealing the route underneath. Free reimplementation
 *  of the paid "blinds/shutter" curtain effect. */
function BlindsOverlay() {
    return (
        <div className="pointer-events-none fixed inset-0 z-[60] flex flex-col" aria-hidden>
            {Array.from({length: BLIND_COUNT}).map((_, i) => (
                <motion.div
                    key={i}
                    className="flex-1 origin-top bg-background"
                    initial={{scaleY: 1}}
                    animate={{scaleY: 0}}
                    transition={{duration: DURATION.slow, ease: EASE_OUT, delay: i * 0.04}}
                />
            ))}
        </div>
    )
}

/** Wraps route content; animated in/out by an AnimatePresence in the layout.
 *  The active effect comes from `config.pageTransition`; falls back to a plain
 *  fade under reduced motion (clip-path isn't covered by MotionConfig). */
export function PageTransition({children, className}: {children: ReactNode; className?: string}) {
    const {config} = useLayout()
    const reduce = useReducedMotion()
    const kind = config.pageTransition
    // Reduced motion → no transition; otherwise the configured kind.
    const variants = reduce ? PAGE_TRANSITIONS.none : (PAGE_TRANSITIONS[kind] ?? PAGE_TRANSITIONS.none)

    return (
        <motion.div className={className} variants={variants} initial="hidden" animate="visible" exit="exit">
            {!reduce && kind === 'blinds' && <BlindsOverlay />}
            {children}
        </motion.div>
    )
}
