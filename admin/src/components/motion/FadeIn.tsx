import type {ComponentPropsWithoutRef} from 'react'
import {motion} from 'motion/react'
import {DURATION, EASE_OUT} from '@/lib/motion'

interface FadeInProps extends Omit<ComponentPropsWithoutRef<typeof motion.div>, 'initial' | 'animate'> {
    delay?: number
}

/** One-off entrance (fade + rise). Use for standalone elements not in a Stagger. */
export function FadeIn({delay = 0, children, ...props}: FadeInProps) {
    return (
        <motion.div
            initial={{opacity: 0, y: 12}}
            animate={{opacity: 1, y: 0}}
            transition={{duration: DURATION.base, ease: EASE_OUT, delay}}
            {...props}
        >
            {children}
        </motion.div>
    )
}
