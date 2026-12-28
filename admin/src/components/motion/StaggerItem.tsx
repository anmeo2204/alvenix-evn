import {useMemo, type ComponentPropsWithoutRef, type ElementType} from 'react'
import {motion} from 'motion/react'
import {staggerItem} from '@/lib/motion'

interface StaggerItemProps extends Omit<ComponentPropsWithoutRef<typeof motion.div>, 'variants'> {
    as?: ElementType
}

/** A child of `Stagger`; inherits the parent's orchestrated timing. */
export function StaggerItem({as, children, ...props}: StaggerItemProps) {
    // Memoize so the motion component identity is stable across renders — calling
    // motion.create() inline would mint a new type each render and remount (and
    // re-animate) this item on every parent re-render.
    const Comp = useMemo(() => (as ? motion.create(as) : motion.div), [as])
    return (
        <Comp variants={staggerItem} {...props}>
            {children}
        </Comp>
    )
}
