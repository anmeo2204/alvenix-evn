import type {ComponentPropsWithoutRef} from 'react'
import {motion} from 'motion/react'
import {REVEAL_MARGIN, revealInView} from '@/lib/motion'

type RevealProps = Omit<
    ComponentPropsWithoutRef<typeof motion.div>,
    'variants' | 'initial' | 'whileInView' | 'viewport'
>

/**
 * Scroll-reveal wrapper — fades + rises its children into view once. Reduced motion is handled
 * globally by `MotionProvider` (`reducedMotion="user"` strips the transform), so no local branch.
 */
export function Reveal({children, ...props}: RevealProps) {
    return (
        <motion.div
            variants={revealInView}
            initial="hidden"
            whileInView="visible"
            viewport={{once: true, margin: REVEAL_MARGIN}}
            {...props}
        >
            {children}
        </motion.div>
    )
}
