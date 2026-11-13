import {motion} from 'motion/react'
import {DURATION, EASE_OUT} from '@/lib/motion'
import {cn} from '@/lib/cn'

interface ScrollRevealLinesProps {
    lines: string[]
    className?: string
    lineClassName?: string
}

/**
 * Reveals text lines one-by-one as they scroll into view. Free implementation of
 * the `react-scroll-text-lines` example — `whileInView` + a per-line delay.
 * Honors reduced motion automatically (MotionProvider sets `reducedMotion`).
 */
export function ScrollRevealLines({lines, className, lineClassName}: ScrollRevealLinesProps) {
    return (
        <div className={className}>
            {lines.map((line, i) => (
                <motion.p
                    key={i}
                    initial={{opacity: 0, y: 16}}
                    whileInView={{opacity: 1, y: 0}}
                    viewport={{once: true, margin: '-15%'}}
                    transition={{duration: DURATION.slow, ease: EASE_OUT, delay: i * 0.08}}
                    className={cn(lineClassName)}
                >
                    {line}
                </motion.p>
            ))}
        </div>
    )
}
