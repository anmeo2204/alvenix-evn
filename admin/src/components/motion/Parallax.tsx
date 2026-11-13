import {useRef, type ReactNode} from 'react'
import {motion, useReducedMotion, useScroll, useTransform} from 'motion/react'
import {PARALLAX_DISTANCE} from '@/lib/motion'

interface ParallaxProps {
    children: ReactNode
    /** Total travel in px: the element drifts from +distance (entering) to -distance (leaving). */
    distance?: number
    className?: string
}

/**
 * Scroll-parallax wrapper — translates its children on Y as the element passes through the
 * viewport (enters slightly low, leaves slightly high) for a subtle depth effect. Transform-only,
 * so it never reflows layout. Disabled under reduced motion (scroll-linked values bypass
 * MotionConfig, so the guard is explicit). Free-core `motion/react`.
 */
export function Parallax({children, distance = PARALLAX_DISTANCE.band, className}: ParallaxProps) {
    const reduce = useReducedMotion()
    const ref = useRef<HTMLDivElement>(null)
    const {scrollYProgress} = useScroll({target: ref, offset: ['start end', 'end start']})
    const y = useTransform(scrollYProgress, [0, 1], [distance, -distance])

    return (
        <motion.div ref={ref} style={{y: reduce ? undefined : y}} className={className}>
            {children}
        </motion.div>
    )
}
