import {motion, useReducedMotion} from 'motion/react'
import {cn} from '@/lib/cn'

interface WaveDividerProps {
    /**
     * Positioning + fill color. The wave paints in `currentColor`, so set a text token for the
     * color of the section it flows *into* (e.g. `text-surface`), plus placement
     * (`absolute inset-x-0 bottom-0`, or leave in flow). Purely decorative.
     */
    className?: string
    /** Flip vertically (wave curves the other way — for a top-edge divider). */
    flip?: boolean
    /** Height utility classes for the band (defaults to a responsive band). */
    heightClassName?: string
    /** Animate the horizontal drift (default true; forced off under reduced motion). */
    animated?: boolean
}

// Two tileable wave paths (left edge y === right edge y) so a duplicated row loops seamlessly.
const FRONT = 'M0 50C240 14 480 14 720 50C960 86 1200 86 1440 50L1440 100L0 100Z'
const BACK = 'M0 58C220 88 520 22 720 54C980 92 1160 24 1440 58L1440 100L0 100Z'

interface LayerProps {
    path: string
    opacity: number
    duration: number
    reverse?: boolean
    flip?: boolean
    animate: boolean
}

// Layer drift speeds (seconds/loop) and the faint back-wave opacity.
const FRONT_DURATION = 18
const BACK_DURATION = 26
const BACK_OPACITY = 0.45

/** One drifting wave layer — duplicated SVG translated ±50% on a linear loop (or static). */
function WaveLayer({path, opacity, duration, reverse, flip, animate}: LayerProps) {
    const svg = (
        <svg
            viewBox="0 0 1440 100"
            preserveAspectRatio="none"
            fill="currentColor"
            className={cn('h-full shrink-0', animate ? 'w-1/2' : 'w-full', flip && '-scale-y-100')}
        >
            <path d={path} />
        </svg>
    )
    return (
        <motion.div
            className={cn('absolute inset-0 flex', animate ? 'w-[200%]' : 'w-full')}
            style={{opacity}}
            animate={animate ? {x: reverse ? ['-50%', '0%'] : ['0%', '-50%']} : undefined}
            transition={animate ? {duration, ease: 'linear', repeat: Infinity} : undefined}
        >
            {svg}
            {animate && svg}
        </motion.div>
    )
}

/**
 * Full-width decorative wave divider — two layered, slowly-drifting SVG waves (a slower faint back
 * wave + a solid front wave moving the other way) that blend one section's background into the
 * next. Fills in `currentColor`, so a text token drives the color (skin/dark-safe);
 * `preserveAspectRatio="none"` stretches it edge-to-edge. Static under reduced motion. Purely
 * decorative (`aria-hidden`, no pointer events).
 */
export function WaveDivider({
    className,
    flip,
    heightClassName = 'h-12 sm:h-20',
    animated = true,
}: WaveDividerProps) {
    const reduce = useReducedMotion()
    const animate = animated && !reduce
    return (
        <div
            aria-hidden
            className={cn('pointer-events-none overflow-hidden leading-[0]', heightClassName, className)}
        >
            <WaveLayer
                path={BACK}
                opacity={BACK_OPACITY}
                duration={BACK_DURATION}
                reverse
                flip={flip}
                animate={animate}
            />
            <WaveLayer path={FRONT} opacity={1} duration={FRONT_DURATION} flip={flip} animate={animate} />
        </div>
    )
}
