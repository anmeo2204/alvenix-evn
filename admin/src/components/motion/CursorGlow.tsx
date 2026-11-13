import {useEffect} from 'react'
import {motion, useMotionValue, useReducedMotion, useSpring} from 'motion/react'

interface CursorGlowProps {
    size?: number
    className?: string
}

/**
 * Ambient radial glow that trails the cursor. Free implementation of the
 * `react-cursor` example — a spring-smoothed `motionValue` follower. Subtle,
 * pointer-events-none, behind content. Renders nothing under reduced motion.
 */
export function CursorGlow({size = 420, className}: CursorGlowProps) {
    const reduce = useReducedMotion()
    const x = useMotionValue(-1000)
    const y = useMotionValue(-1000)
    const sx = useSpring(x, {stiffness: 120, damping: 20})
    const sy = useSpring(y, {stiffness: 120, damping: 20})

    useEffect(() => {
        if (reduce) return
        const move = (e: MouseEvent) => {
            x.set(e.clientX)
            y.set(e.clientY)
        }
        window.addEventListener('mousemove', move)
        return () => window.removeEventListener('mousemove', move)
    }, [x, y, reduce])

    if (reduce) return null

    return (
        <motion.div
            aria-hidden
            className={className}
            style={{
                position: 'fixed',
                left: sx,
                top: sy,
                x: '-50%',
                y: '-50%',
                width: size,
                height: size,
                zIndex: 5,
                pointerEvents: 'none',
                borderRadius: '9999px',
                background: 'radial-gradient(circle, var(--primary) 0%, transparent 60%)',
                opacity: 0.1,
            }}
        />
    )
}
