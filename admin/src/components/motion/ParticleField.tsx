import {useMemo} from 'react'
import {motion, useReducedMotion} from 'motion/react'
import {cn} from '@/lib/cn'

interface ParticleFieldProps {
    /** Number of drifting particles. */
    count?: number
    /** Tailwind background class for the dots (token-based). CTA uses `bg-primary-foreground`. */
    dotClassName?: string
    className?: string
}

interface Particle {
    id: number
    left: number
    top: number
    size: number
    duration: number
    delay: number
    drift: number
    opacity: number
}

/**
 * Ambient floating-particle background — a field of soft token-colored dots that drift and pulse
 * on independent slow loops, to give large empty surfaces some life and depth. Pure DOM + free
 * `motion/react` (no canvas, no deps); every dot is a semantic token color so it adapts to skin +
 * dark mode. Under reduced motion the dots render static (no drift/pulse). Purely decorative
 * (`aria-hidden`, `pointer-events-none`).
 */
export function ParticleField({count = 28, dotClassName = 'bg-primary', className}: ParticleFieldProps) {
    const reduce = useReducedMotion()

    const particles = useMemo<Particle[]>(
        () =>
            Array.from({length: count}, (_, i) => ({
                id: i,
                left: Math.random() * 100,
                top: Math.random() * 100,
                size: 2 + Math.random() * 5,
                duration: 8 + Math.random() * 12,
                delay: Math.random() * 6,
                drift: (Math.random() - 0.5) * 48,
                opacity: 0.12 + Math.random() * 0.35,
            })),
        [count],
    )

    return (
        <div aria-hidden className={cn('pointer-events-none absolute inset-0 overflow-hidden', className)}>
            {particles.map((p) =>
                reduce ? (
                    <span
                        key={p.id}
                        className={cn('absolute rounded-full', dotClassName)}
                        style={{
                            left: `${p.left}%`,
                            top: `${p.top}%`,
                            width: p.size,
                            height: p.size,
                            opacity: p.opacity * 0.6,
                        }}
                    />
                ) : (
                    <motion.span
                        key={p.id}
                        className={cn('absolute rounded-full', dotClassName)}
                        style={{left: `${p.left}%`, top: `${p.top}%`, width: p.size, height: p.size}}
                        initial={{opacity: 0}}
                        animate={{
                            y: [0, p.drift, 0],
                            x: [0, -p.drift / 2, 0],
                            opacity: [p.opacity * 0.35, p.opacity, p.opacity * 0.35],
                        }}
                        transition={{
                            duration: p.duration,
                            delay: p.delay,
                            ease: 'easeInOut',
                            repeat: Infinity,
                        }}
                    />
                ),
            )}
        </div>
    )
}
