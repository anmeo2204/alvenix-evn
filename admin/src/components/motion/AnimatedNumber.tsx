import {useEffect, useRef} from 'react'
import {animate, motion, useInView, useMotionValue, useReducedMotion, useTransform} from 'motion/react'
import {ArrowDownRight, ArrowUpRight} from 'lucide-react'
import {EASE_OUT} from '@/lib/motion'
import {cn} from '@/lib/cn'

interface AnimatedNumberProps {
    value: number
    decimals?: number
    prefix?: string
    suffix?: string
    duration?: number
    /** Custom formatter — overrides prefix/suffix/decimals when provided. */
    format?: (v: number) => string
    /** Re-run the count-up whenever `value` changes (not just on first in-view). */
    animateOnChange?: boolean
    /** Render a small trend arrow before the number. */
    trend?: 'up' | 'down'
    className?: string
}

/**
 * Counts up to `value` when scrolled into view; jumps instantly under reduced
 * motion. The free, in-house equivalent of Motion+'s locked `AnimateNumber` —
 * with optional re-animate-on-change (used by the live nav count badges) and a
 * trend arrow.
 */
export function AnimatedNumber({
    value,
    decimals = 0,
    prefix = '',
    suffix = '',
    duration = 1,
    format,
    animateOnChange = false,
    trend,
    className,
}: AnimatedNumberProps) {
    const ref = useRef<HTMLSpanElement>(null)
    const inView = useInView(ref, {once: !animateOnChange, margin: '-20px'})
    const reduce = useReducedMotion()
    const count = useMotionValue(0)
    const text = useTransform(count, (v) =>
        format
            ? format(v)
            : `${prefix}${v.toLocaleString('en-US', {
                  minimumFractionDigits: decimals,
                  maximumFractionDigits: decimals,
              })}${suffix}`,
    )

    const hasAnimated = useRef(false)
    useEffect(() => {
        if (!inView) return
        if (reduce) {
            count.set(value)
            return
        }
        // When animateOnChange is off, count up only on the first in-view; later value changes
        // snap without replaying (the flag previously only toggled useInView's `once`).
        if (!animateOnChange && hasAnimated.current) {
            count.set(value)
            return
        }
        hasAnimated.current = true
        const controls = animate(count, value, {duration, ease: EASE_OUT})
        return () => controls.stop()
    }, [inView, reduce, value, duration, count, animateOnChange])

    return (
        <span className={cn('inline-flex items-center', className)}>
            {trend === 'up' && <ArrowUpRight className="h-[1em] w-[1em] text-success" aria-hidden />}
            {trend === 'down' && <ArrowDownRight className="h-[1em] w-[1em] text-danger" aria-hidden />}
            <motion.span ref={ref}>{text}</motion.span>
        </span>
    )
}
