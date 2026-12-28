import {useMemo, useRef, type ComponentPropsWithoutRef, type ElementType} from 'react'
import {motion, useInView} from 'motion/react'
import {REVEAL_MARGIN, staggerContainer} from '@/lib/motion'

type StaggerProps<T extends ElementType> = {
    as?: T
    /**
     * When true (default), the stagger cascade fires as the container scrolls into the viewport (once),
     * so sections below the fold actually animate when reached. Set false to animate immediately on
     * mount — e.g. inside a horizontal scroller or when already wrapped in another scroll-reveal.
     */
    inView?: boolean
} & Omit<
    ComponentPropsWithoutRef<typeof motion.div>,
    'variants' | 'initial' | 'animate' | 'whileInView' | 'viewport'
>

/** Container that staggers the entrance of its `StaggerItem` children. */
export function Stagger({as, inView = true, children, ...props}: StaggerProps<ElementType>) {
    // Memoize so the motion component identity is stable across renders — calling
    // motion.create() inline would mint a new type each render and remount (and
    // re-animate) the whole subtree on every parent re-render.
    const Comp = useMemo(() => (as ? motion.create(as) : motion.div), [as])
    // Drive the cascade via `animate` gated by `useInView` (rather than `whileInView`) so the "visible"
    // state propagates reliably to deeply-nested children (widgets wrapped in plain divs), the same way
    // it did on mount. Fires once when the container scrolls within REVEAL_MARGIN of the viewport.
    const ref = useRef<HTMLDivElement>(null)
    const isInView = useInView(ref, {once: true, margin: REVEAL_MARGIN})
    const animate = !inView || isInView ? 'visible' : 'hidden'
    return (
        <Comp ref={ref} variants={staggerContainer} initial="hidden" animate={animate} {...props}>
            {children}
        </Comp>
    )
}
