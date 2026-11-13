import type {ReactNode} from 'react'
import {motion, useMotionValue, useReducedMotion, useSpring} from 'motion/react'
import {cn} from '@/lib/cn'

interface TiltCardProps {
    children: ReactNode
    className?: string
    /** Max tilt in degrees. */
    max?: number
}

/**
 * 3D pointer-tilt card. Free implementation of the `react-tilt-card` example —
 * `useMotionValue` + `useSpring` drive rotateX/rotateY from the cursor position.
 * No tilt under reduced motion.
 */
export function TiltCard({children, className, max = 8}: TiltCardProps) {
    const reduce = useReducedMotion()
    const rx = useMotionValue(0)
    const ry = useMotionValue(0)
    const rotateX = useSpring(rx, {stiffness: 200, damping: 18})
    const rotateY = useSpring(ry, {stiffness: 200, damping: 18})

    function onMove(e: React.MouseEvent<HTMLDivElement>) {
        if (reduce) return
        const r = e.currentTarget.getBoundingClientRect()
        const px = (e.clientX - r.left) / r.width - 0.5
        const py = (e.clientY - r.top) / r.height - 0.5
        ry.set(px * max)
        rx.set(-py * max)
    }

    function onLeave() {
        rx.set(0)
        ry.set(0)
    }

    return (
        <div className="h-full" style={{perspective: 800}}>
            <motion.div
                onMouseMove={onMove}
                onMouseLeave={onLeave}
                whileHover={{scale: 1.02}}
                style={{rotateX, rotateY, transformStyle: 'preserve-3d'}}
                className={cn('rounded-xl border border-border bg-surface p-5 shadow-sm', className)}
            >
                {children}
            </motion.div>
        </div>
    )
}
