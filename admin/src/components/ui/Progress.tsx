import {useEffect} from 'react'
import {animate, motion, useMotionValue, useReducedMotion, useTransform} from 'motion/react'
import {spring} from '@/lib/motion'
import {cn} from '@/lib/cn'

type Tone = 'primary' | 'success' | 'warning' | 'danger' | 'info'

const toneBar: Record<Tone, string> = {
    primary: 'bg-primary',
    success: 'bg-success',
    warning: 'bg-warning',
    danger: 'bg-danger',
    info: 'bg-info',
}

export interface ProgressProps {
    /** 0–100. Ignored while `indeterminate`. */
    value: number
    tone?: Tone
    /** Track height; `lg` is tall enough to carry the value label inside. */
    size?: 'sm' | 'md' | 'lg'
    /** Show the numeric % — right of the track, or inside it when size="lg". */
    showValue?: boolean
    /** Animated diagonal stripes over the fill (paused under reduced motion). */
    striped?: boolean
    /** Endless sliding segment for unknown durations (static under reduced motion). */
    indeterminate?: boolean
    /** Fill the bar when it scrolls into view (once) instead of on mount — for below-the-fold demos. */
    animateOnView?: boolean
    /** Continuously cycle the fill 0→100 (a live "loading" loop); the value label counts along. */
    loop?: boolean
    /** Start offset (seconds) for `loop` — phase-shifts sibling bars so they don't cycle in lockstep. */
    loopDelay?: number
    /** Accessible name of the progressbar. */
    label?: string
    className?: string
}

/** Shared 0→100 loop clock for the `loop` mode (fill width + counting label ride the same value). */
const LOOP_TX = {duration: 2.4, ease: 'easeInOut', repeat: Infinity, repeatDelay: 0.5} as const

/** Surface-tinted diagonal stripes — re-themes because the stripe color is var(--surface). */
const STRIPES =
    'bg-[repeating-linear-gradient(45deg,transparent,transparent_6px,var(--surface)_6px,var(--surface)_12px)] opacity-25'

export function Progress({
    value,
    tone = 'primary',
    size = 'md',
    showValue,
    striped,
    indeterminate,
    animateOnView = true,
    loop,
    loopDelay = 0,
    label,
    className,
}: ProgressProps) {
    const reduce = useReducedMotion()
    const pct = Math.max(0, Math.min(100, value))
    const heights = {sm: 'h-1.5', md: 'h-2.5', lg: 'h-5'} as const
    const labelInside = showValue && size === 'lg'
    const looping = loop && !indeterminate && !reduce

    // Loop mode: one motion value (0→100) drives both the fill width and the counting label.
    const loopValue = useMotionValue(0)
    const loopWidth = useTransform(loopValue, (v) => `${v}%`)
    const loopLabel = useTransform(loopValue, (v) => `${Math.round(v)}%`)
    useEffect(() => {
        if (!looping) return
        const controls = animate(loopValue, 100, {...LOOP_TX, delay: loopDelay})
        return () => controls.stop()
    }, [looping, loopValue, loopDelay])

    // `animate` tracks the prop (default, correct for live/controlled bars); `whileInView` fills once
    // when the bar enters the viewport (nicer for below-the-fold showcases).
    const fillAnim = animateOnView
        ? {whileInView: {width: `${pct}%`}, viewport: {once: true, amount: 0.6}}
        : {animate: {width: `${pct}%`}}
    return (
        <div className={cn('flex items-center gap-3', className)}>
            <div
                role="progressbar"
                aria-label={label}
                aria-valuenow={indeterminate ? undefined : pct}
                aria-valuemin={0}
                aria-valuemax={100}
                className={cn('relative flex-1 overflow-hidden rounded-full bg-surface-muted', heights[size])}
            >
                {indeterminate ? (
                    <motion.div
                        className={cn('h-full w-2/5 rounded-full', toneBar[tone])}
                        animate={reduce ? {x: '75%'} : {x: ['-110%', '260%']}}
                        transition={reduce ? undefined : {repeat: Infinity, duration: 1.4, ease: 'easeInOut'}}
                    />
                ) : looping ? (
                    <motion.div
                        className={cn('relative h-full rounded-full', toneBar[tone])}
                        style={{width: loopWidth}}
                    >
                        {striped && (
                            <motion.div
                                className={cn('absolute inset-0', STRIPES)}
                                animate={{backgroundPositionX: ['0px', '17px']}}
                                transition={{repeat: Infinity, duration: 0.8, ease: 'linear'}}
                            />
                        )}
                    </motion.div>
                ) : (
                    <motion.div
                        className={cn('relative h-full rounded-full', toneBar[tone])}
                        initial={{width: 0}}
                        {...fillAnim}
                        transition={spring}
                    >
                        {striped && (
                            <motion.div
                                className={cn('absolute inset-0', STRIPES)}
                                animate={reduce ? undefined : {backgroundPositionX: ['0px', '17px']}}
                                transition={
                                    reduce ? undefined : {repeat: Infinity, duration: 0.8, ease: 'linear'}
                                }
                            />
                        )}
                    </motion.div>
                )}
                {labelInside && !indeterminate && (
                    <span className="absolute inset-y-0 right-2 flex items-center text-[10px] font-semibold tabular-nums text-muted-foreground">
                        {looping ? <motion.span>{loopLabel}</motion.span> : `${Math.round(pct)}%`}
                    </span>
                )}
            </div>
            {showValue && !labelInside && !indeterminate && (
                <span className="w-9 shrink-0 text-right text-xs font-medium tabular-nums text-muted-foreground">
                    {looping ? <motion.span>{loopLabel}</motion.span> : `${Math.round(pct)}%`}
                </span>
            )}
        </div>
    )
}

export interface ProgressRingProps {
    /** 0–100. */
    value: number
    tone?: Tone
    /** Outer diameter in px terms: sm 48 · md 64 · lg 88. */
    size?: 'sm' | 'md' | 'lg'
    /** Show the % in the center. */
    showValue?: boolean
    /** Animate the arc when it scrolls into view (once) instead of on mount. */
    animateOnView?: boolean
    /** Continuously cycle the arc 0→100 (a live "loading" loop); the center label counts along. */
    loop?: boolean
    /** Start offset (seconds) for `loop` — phase-shifts sibling rings so they don't cycle in lockstep. */
    loopDelay?: number
    className?: string
}

const ringStroke: Record<Tone, string> = {
    primary: 'stroke-primary',
    success: 'stroke-success',
    warning: 'stroke-warning',
    danger: 'stroke-danger',
    info: 'stroke-info',
}

const ringSizes = {
    sm: {box: 48, stroke: 4, label: 'text-[10px]'},
    md: {box: 64, stroke: 5, label: 'text-xs'},
    lg: {box: 88, stroke: 6, label: 'text-sm'},
} as const

/** Circular progress — SVG ring with an animated arc and optional center label. */
export function ProgressRing({
    value,
    tone = 'primary',
    size = 'md',
    showValue,
    animateOnView = true,
    loop,
    loopDelay = 0,
    className,
}: ProgressRingProps) {
    const reduce = useReducedMotion()
    const pct = Math.max(0, Math.min(100, value))
    const {box, stroke, label} = ringSizes[size]
    const r = (box - stroke) / 2
    const c = 2 * Math.PI * r
    const looping = loop && !reduce

    // Loop mode: one motion value (0→100) drives both the arc offset and the counting label.
    const loopValue = useMotionValue(0)
    const loopOffset = useTransform(loopValue, (v) => c * (1 - v / 100))
    const loopLabel = useTransform(loopValue, (v) => `${Math.round(v)}%`)
    useEffect(() => {
        if (!looping) return
        const controls = animate(loopValue, 100, {...LOOP_TX, delay: loopDelay})
        return () => controls.stop()
    }, [looping, loopValue, loopDelay])

    const arcAnim = animateOnView
        ? {whileInView: {strokeDashoffset: c * (1 - pct / 100)}, viewport: {once: true, amount: 0.6}}
        : {animate: {strokeDashoffset: c * (1 - pct / 100)}}
    return (
        <div
            role="progressbar"
            aria-valuenow={pct}
            aria-valuemin={0}
            aria-valuemax={100}
            className={cn('relative inline-flex', className)}
            style={{width: box, height: box}}
        >
            <svg width={box} height={box} className="-rotate-90">
                <circle
                    cx={box / 2}
                    cy={box / 2}
                    r={r}
                    fill="none"
                    strokeWidth={stroke}
                    className="stroke-surface-muted"
                />
                <motion.circle
                    cx={box / 2}
                    cy={box / 2}
                    r={r}
                    fill="none"
                    strokeWidth={stroke}
                    strokeLinecap="round"
                    strokeDasharray={c}
                    initial={{strokeDashoffset: c}}
                    {...(looping ? {style: {strokeDashoffset: loopOffset}} : arcAnim)}
                    transition={spring}
                    className={ringStroke[tone]}
                />
            </svg>
            {showValue && (
                <span
                    className={cn(
                        'absolute inset-0 flex items-center justify-center font-semibold tabular-nums text-foreground',
                        label,
                    )}
                >
                    {looping ? <motion.span>{loopLabel}</motion.span> : `${Math.round(pct)}%`}
                </span>
            )}
        </div>
    )
}
