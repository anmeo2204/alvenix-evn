import {useEffect, useMemo, useRef, type ReactNode} from 'react'
import {motion, useReducedMotion, useScroll, useTransform} from 'motion/react'
import {cn} from '@/lib/cn'
import {useChartTokens, type ChartTokens} from '@/hooks/useChartTokens'
import {PARALLAX_DISTANCE} from '@/lib/motion'
import {ParticleField} from './ParticleField'
import {DotGrid} from './DotGrid'

/** Which ambient effect the canvas layer renders. */
export type HeroCanvasVariant = 'glow' | 'particles' | 'dots' | 'shader' | 'lines'

/** Color-token keys usable as a shader/glow blob tone (skin- and dark-aware). */
export type HeroCanvasTone = 'primary' | 'info' | 'success' | 'warning' | 'danger'

interface HeroCanvasProps {
    /** Effect to render. Default `'glow'`. */
    variant?: HeroCanvasVariant
    /** Extra classes merged onto the full-bleed layer. */
    className?: string
    /** Dot density for the `'particles'` variant. */
    particleCount?: number
    /** Token tones that color the `'glow'` / `'shader'` / `'lines'` gradient. Default `['primary', 'info']`. */
    tones?: HeroCanvasTone[]
    /** Number of strands in the `'lines'` bundle. Default 24. */
    lineCount?: number
    /** Gap between `'lines'` strands (multiplier on the base spacing). Default 1. */
    lineGap?: number
    /** Fine-tune the `'lines'` geometry — any subset of {@link LinesConfig} overrides the defaults. */
    lines?: Partial<LinesConfig>
    /**
     * Drift the layer on scroll-out. `true` uses the default hero distance; pass a number for a
     * custom px drift. Auto-disabled under reduced motion. The parent must be `relative`.
     */
    parallax?: boolean | number
}

/**
 * The exact Mintlify hero-canvas positioning recipe: a full-bleed layer centered on its `relative`
 * parent, capped at 1920px, sitting behind content (`z-0`) and never intercepting clicks.
 */
const LAYER =
    'block size-full pointer-events-none absolute inset-y-0 left-1/2 z-0 w-full max-w-[1920px] -translate-x-1/2'

/** Literal tone → bg class map — Tailwind only emits class strings it sees verbatim. */
const TONE_BG: Record<HeroCanvasTone, string> = {
    primary: 'bg-primary',
    info: 'bg-info',
    success: 'bg-success',
    warning: 'bg-warning',
    danger: 'bg-danger',
}

/** Deterministic drifting-blob layout (fractions of the layer box) for `glow` + `shader`. */
const BLOBS = [
    {tone: 0, x: 0.3, y: 0.26, r: 0.55, alpha: 0.34, ax: 0.06, ay: 0.05, speed: 0.06, phase: 0},
    {tone: 1, x: 0.73, y: 0.34, r: 0.5, alpha: 0.28, ax: 0.07, ay: 0.06, speed: 0.08, phase: 2.1},
    {tone: 0, x: 0.52, y: 0.74, r: 0.62, alpha: 0.22, ax: 0.05, ay: 0.07, speed: 0.05, phase: 4.3},
] as const

type Rgb = [number, number, number]

/** `#rgb`/`#rrggbb` → `[r, g, b]`; `null` for non-hex (tokens in this project are hex). */
function parseHex(hex: string): Rgb | null {
    const h = hex.replace('#', '').trim()
    const full = h.length === 3 ? h[0] + h[0] + h[1] + h[1] + h[2] + h[2] : h
    if (full.length !== 6) return null
    const n = parseInt(full, 16)
    return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
}

/** `#rgb`/`#rrggbb` → `rgba()`; passes non-hex through. */
function hexToRgba(hex: string, alpha: number): string {
    const rgb = parseHex(hex)
    return rgb ? `rgba(${rgb[0]}, ${rgb[1]}, ${rgb[2]}, ${alpha})` : hex
}

/** Sample a multi-stop RGB gradient at `t` (0–1). */
function sampleGradient(stops: Rgb[], t: number): Rgb {
    if (stops.length === 1) return stops[0]
    const seg = Math.max(0, Math.min(1, t)) * (stops.length - 1)
    const i = Math.min(Math.floor(seg), stops.length - 2)
    const f = seg - i
    const a = stops[i]
    const b = stops[i + 1]
    return [a[0] + (b[0] - a[0]) * f, a[1] + (b[1] - a[1]) * f, a[2] + (b[2] - a[2]) * f]
}

/**
 * Full-bleed positioning + optional scroll-drift wrapper. The outer node owns the Mintlify recipe
 * (centering, 1920px cap, `z-0`); the inner node carries the parallax `y` so it never clobbers the
 * outer `-translate-x-1/2`. When drifting, the inner box is over-extended vertically so the moving
 * effect never reveals a gap at the section edges.
 */
function ParallaxLayer({
    parallax,
    className,
    children,
}: {
    parallax?: boolean | number
    className?: string
    children: ReactNode
}) {
    const reduce = useReducedMotion()
    const ref = useRef<HTMLDivElement>(null)
    const distance = typeof parallax === 'number' ? parallax : PARALLAX_DISTANCE.hero
    const {scrollYProgress} = useScroll({target: ref, offset: ['start start', 'end start']})
    const y = useTransform(scrollYProgress, [0, 1], [0, distance])
    const active = Boolean(parallax) && !reduce

    return (
        <div ref={ref} aria-hidden className={cn(LAYER, 'overflow-hidden', className)}>
            <motion.div
                className={cn('absolute inset-x-0', active ? '-inset-y-16' : 'inset-y-0')}
                style={active ? {y} : undefined}
            >
                {children}
            </motion.div>
        </div>
    )
}

/**
 * Real 2D `<canvas>` painting slow, drifting radial-gradient blobs in token colors — the closest
 * free-core match to Mintlify's animated hero background. Re-reads colors on theme/skin change via
 * `useChartTokens`; under reduced motion it paints a single static frame (no rAF loop).
 */
function ShaderLayer({tones}: {tones: HeroCanvasTone[]}) {
    const tokens = useChartTokens()
    const reduce = useReducedMotion()
    const canvasRef = useRef<HTMLCanvasElement>(null)
    const colors = useMemo(() => tones.map((k) => tokens[k as keyof ChartTokens] as string), [tones, tokens])
    const colorsKey = colors.join('|')

    useEffect(() => {
        const canvas = canvasRef.current
        const ctx = canvas?.getContext('2d')
        if (!canvas || !ctx) return

        const dpr = Math.min(window.devicePixelRatio || 1, 2)
        let width = 0
        let height = 0

        const resize = () => {
            const rect = canvas.getBoundingClientRect()
            width = rect.width
            height = rect.height
            canvas.width = Math.max(1, Math.round(width * dpr))
            canvas.height = Math.max(1, Math.round(height * dpr))
        }

        const draw = (t: number) => {
            ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
            ctx.clearRect(0, 0, width, height)
            const reach = Math.max(width, height)
            for (const b of BLOBS) {
                const color = colors[b.tone] ?? colors[0]
                if (!color) continue
                const cx = (b.x + Math.sin(t * 0.001 * b.speed + b.phase) * b.ax) * width
                const cy = (b.y + Math.cos(t * 0.001 * b.speed * 0.9 + b.phase) * b.ay) * height
                const radius = b.r * reach
                const g = ctx.createRadialGradient(cx, cy, 0, cx, cy, radius)
                g.addColorStop(0, hexToRgba(color, b.alpha))
                g.addColorStop(1, hexToRgba(color, 0))
                ctx.fillStyle = g
                ctx.fillRect(0, 0, width, height)
            }
        }

        resize()
        const ro = new ResizeObserver(() => {
            resize()
            if (reduce) draw(0)
        })
        ro.observe(canvas)

        if (reduce) {
            draw(0)
            return () => ro.disconnect()
        }

        let raf = 0
        const loop = (now: number) => {
            draw(now)
            raf = requestAnimationFrame(loop)
        }
        raf = requestAnimationFrame(loop)
        return () => {
            cancelAnimationFrame(raf)
            ro.disconnect()
        }
        // `colorsKey`/`colors` are now stable (useChartTokens shares one snapshot); `tokens` itself
        // isn't read in the loop, so it's not a dep — the rAF loop no longer restarts spuriously.
    }, [colorsKey, reduce, colors])

    return <canvas ref={canvasRef} className="absolute inset-0 h-full w-full" />
}

/** Defaults for the `lines` bundle. */
const LINE_COUNT = 28
const LINE_GAP = 1

/**
 * The `lines` bundle, fitted from Mintlify's actual hero canvas (instrumented). A near-diagonal
 * quadratic **spine** (`SPINE_A`→`SPINE_C`→`SPINE_B`) runs bottom-left → top-right; N strands are
 * offset *perpendicular* to it. The fan narrows from a wide spread at the start to a tight **knot**
 * at `KNOT_T` (slightly inside the top-right), then **flares out again** into the corner (`FLARE`)
 * — the double-fan is Mintlify's signature. A **travelling wave** (`WEAVE`/`WAVES`/`TRAVEL`) whose
 * phase shifts along the curve produces the woven crossings. All in fraction-of-box space.
 */
/** All the `lines` tuning knobs — override any subset via the `lines` prop on `<HeroCanvas>`. */
export interface LinesConfig {
    /** Spine control points (fraction of box): bottom-left → bow → top-right corner. */
    spineA: {x: number; y: number}
    spineC: {x: number; y: number}
    spineB: {x: number; y: number}
    /** Radians; tilt the whole bundle around center (0 = Mintlify's native angle). */
    rotation: number
    /** How sharply the fan narrows into the knot. */
    fanPow: number
    /** Minimum fan spread at the knot, as a fraction of the start spread. */
    knot: number
    /** Where along the curve the knot (tightest pinch) sits (0..1). */
    knotT: number
    /** Post-knot spread back into the corner, as a fraction of the start spread. */
    flare: number
    /** How sharply it flares out again after the knot. */
    flarePow: number
    /** Start-fan strand spacing (fraction of min(w,h)). */
    baseGap: number
    /** Travelling-wave weave amplitude (fraction of min(w,h), scaled by the fan). */
    weave: number
    /** Strand humps across the bundle. */
    waves: number
    /** How far the wave phase travels along the curve (drives the diagonal weave). */
    travel: number
    /** Wave drift speed. */
    swaySpeed: number
    /** Samples per strand. */
    spineSteps: number
}

const LINES_DEFAULTS: LinesConfig = {
    spineA: {x: 0.0, y: 1.0},
    spineC: {x: 0.52, y: 0.64},
    spineB: {x: 1.0, y: 0.06},
    rotation: 0.09,
    fanPow: 1.6,
    knot: 0.7,
    knotT: 0.8,
    flare: 0.48,
    flarePow: 1.25,
    baseGap: 0.015,
    weave: 0.065,
    waves: 1,
    travel: 1.8,
    swaySpeed: 0.0003,
    spineSteps: 80,
}

/** Quadratic Bézier point at `t`. */
function quadAt(a: {x: number; y: number}, c: {x: number; y: number}, b: {x: number; y: number}, t: number) {
    const m = 1 - t
    return {x: m * m * a.x + 2 * m * t * c.x + t * t * b.x, y: m * m * a.y + 2 * m * t * c.y + t * t * b.y}
}

/** Quadratic Bézier derivative (tangent) at `t`. */
function quadDeriv(
    a: {x: number; y: number},
    c: {x: number; y: number},
    b: {x: number; y: number},
    t: number,
) {
    const m = 1 - t
    return {x: 2 * m * (c.x - a.x) + 2 * t * (b.x - c.x), y: 2 * m * (c.y - a.y) + 2 * t * (b.y - c.y)}
}

/**
 * Flowing streamline bundle (the Mintlify hero look) — thin gradient-stroked strands offset along a
 * near-diagonal spine, fanning wide at the bottom-left and converging to a knot at the top-right,
 * with a travelling wave weaving them, tinted along the token gradient. Real `<canvas>`, re-reads
 * colors on theme/skin change; under reduced motion it paints one static frame. Shape/angle live in
 * `SPINE_*`/`ROTATION`; spacing in `BASE_GAP` × the `lineGap` prop.
 */
function LinesLayer({
    tones,
    lineCount = LINE_COUNT,
    lineGap = LINE_GAP,
    lines,
}: {
    tones: HeroCanvasTone[]
    lineCount?: number
    lineGap?: number
    lines?: Partial<LinesConfig>
}) {
    const tokens = useChartTokens()
    const reduce = useReducedMotion()
    const canvasRef = useRef<HTMLCanvasElement>(null)
    const colors = useMemo(() => tones.map((k) => tokens[k as keyof ChartTokens] as string), [tones, tokens])
    const colorsKey = colors.join('|')
    // Key on the serialized overrides so an inline `lines={{…}}` object doesn't restart the animation.
    const linesKey = JSON.stringify(lines ?? {})
    // eslint-disable-next-line react-hooks/exhaustive-deps
    const cfg = useMemo(() => ({...LINES_DEFAULTS, ...lines}), [linesKey])

    useEffect(() => {
        const canvas = canvasRef.current
        const ctx = canvas?.getContext('2d')
        if (!canvas || !ctx) return
        const stops = colors.map(parseHex).filter((c): c is Rgb => c !== null)
        if (!stops.length) return

        const dpr = Math.min(window.devicePixelRatio || 1, 2)
        let width = 0
        let height = 0

        const resize = () => {
            const rect = canvas.getBoundingClientRect()
            width = rect.width
            height = rect.height
            canvas.width = Math.max(1, Math.round(width * dpr))
            canvas.height = Math.max(1, Math.round(height * dpr))
        }

        const draw = (t: number) => {
            ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
            if (cfg.rotation) {
                ctx.translate(width / 2, height / 2)
                ctx.rotate(cfg.rotation)
                ctx.translate(-width / 2, -height / 2)
            }
            ctx.clearRect(-width, -height, width * 3, height * 3)
            ctx.lineWidth = 1
            ctx.lineCap = 'round'
            ctx.lineJoin = 'round'
            const time = t * cfg.swaySpeed
            const reach = Math.min(width, height)
            const half = (lineCount - 1) / 2
            const gap = lineGap * cfg.baseGap
            const steps = cfg.spineSteps

            // Sample the spine once per frame: pixel point + unit normal + fan profile at each step.
            // V-shaped fan: wide at the start, tightest at the knot, flaring back into the corner.
            const spine: {x: number; y: number; nx: number; ny: number; f: number; profile: number}[] = []
            for (let s = 0; s <= steps; s++) {
                const f = s / steps
                const p = quadAt(cfg.spineA, cfg.spineC, cfg.spineB, f)
                const d = quadDeriv(cfg.spineA, cfg.spineC, cfg.spineB, f)
                const dx = d.x * width
                const dy = d.y * height
                const len = Math.hypot(dx, dy) || 1
                const profile =
                    f <= cfg.knotT
                        ? cfg.knot + (1 - cfg.knot) * Math.pow((cfg.knotT - f) / cfg.knotT, cfg.fanPow)
                        : cfg.knot +
                          (cfg.flare - cfg.knot) * Math.pow((f - cfg.knotT) / (1 - cfg.knotT), cfg.flarePow)
                spine.push({x: p.x * width, y: p.y * height, nx: -dy / len, ny: dx / len, f, profile})
            }

            for (let i = 0; i < lineCount; i++) {
                const u = i / Math.max(1, lineCount - 1)
                const off = i - half // -half..+half strand index
                const rgb = sampleGradient(stops, u)
                const col = `${rgb[0] | 0}, ${rgb[1] | 0}, ${rgb[2] | 0}`
                // Center-weighted opacity: brightest through the band's core, fading at both fan edges.
                const alpha = 0.28 + 0.34 * Math.sin(u * Math.PI)
                let fx = 0
                let fy = 0
                let lx = 0
                let ly = 0
                ctx.beginPath()
                for (let s = 0; s <= steps; s++) {
                    const pt = spine[s]
                    // Even fan (definable gap) + a travelling wave whose phase shifts along the curve;
                    // both scaled by the fan profile so everything converges into the top-right knot.
                    const fan = off * gap
                    const weave =
                        cfg.weave * Math.sin((u * cfg.waves - pt.f * cfg.travel) * 2 * Math.PI + time)
                    const amount = (fan + weave) * pt.profile * reach
                    const px = pt.x + pt.nx * amount
                    const py = pt.y + pt.ny * amount
                    if (s === 0) {
                        ctx.moveTo(px, py)
                        fx = px
                        fy = py
                    } else {
                        ctx.lineTo(px, py)
                        lx = px
                        ly = py
                    }
                }
                // Per-strand gradient fades the stroke in/out at both ends (Mintlify's 0/.25/.75/1).
                const g = ctx.createLinearGradient(fx, fy, lx, ly)
                g.addColorStop(0, `rgba(${col}, 0)`)
                g.addColorStop(0.25, `rgba(${col}, ${alpha})`)
                g.addColorStop(0.75, `rgba(${col}, ${alpha})`)
                g.addColorStop(1, `rgba(${col}, 0)`)
                ctx.strokeStyle = g
                ctx.stroke()
            }
        }

        resize()
        const ro = new ResizeObserver(() => {
            resize()
            if (reduce) draw(0)
        })
        ro.observe(canvas)

        if (reduce) {
            draw(0)
            return () => ro.disconnect()
        }

        let raf = 0
        const loop = (now: number) => {
            draw(now)
            raf = requestAnimationFrame(loop)
        }
        raf = requestAnimationFrame(loop)
        return () => {
            cancelAnimationFrame(raf)
            ro.disconnect()
        }
    }, [colorsKey, reduce, colors, lineCount, lineGap, cfg])

    return <canvas ref={canvasRef} className="absolute inset-0 h-full w-full" />
}

/** DOM gradient-blob glow — same drift as the shader, built from blurred token-tinted circles. */
function GlowLayer({tones}: {tones: HeroCanvasTone[]}) {
    const reduce = useReducedMotion()
    return (
        <>
            {BLOBS.map((b, i) => {
                const tone = tones[b.tone] ?? tones[0] ?? 'primary'
                const style = {
                    left: `${b.x * 100}%`,
                    top: `${b.y * 100}%`,
                    width: `${b.r * 100}%`,
                    height: `${b.r * 100}%`,
                }
                const cls = cn(
                    'absolute -translate-x-1/2 -translate-y-1/2 rounded-full blur-3xl',
                    TONE_BG[tone],
                )
                return reduce ? (
                    <span key={i} className={cls} style={{...style, opacity: b.alpha * 0.7}} />
                ) : (
                    <motion.span
                        key={i}
                        className={cls}
                        style={style}
                        initial={{opacity: b.alpha * 0.5}}
                        animate={{
                            x: [0, b.ax * 220, 0],
                            y: [0, b.ay * 220, 0],
                            opacity: [b.alpha * 0.5, b.alpha, b.alpha * 0.5],
                        }}
                        transition={{duration: 18 + i * 5, ease: 'easeInOut', repeat: Infinity}}
                    />
                )
            })}
        </>
    )
}

/**
 * Reusable full-bleed hero background — a centered, 1920px-capped canvas layer behind hero content,
 * using the Mintlify positioning recipe. Pick the effect with `variant`:
 * `glow` (drifting token gradient blobs, default), `shader` (the same look via a real `<canvas>`),
 * `lines` (the Mintlify flowing-streamline bundle), `particles` (our `ParticleField`), or `dots`
 * (our masked `DotGrid`). Tones for `glow`/`shader`/`lines` come from token keys. Set `parallax` to drift the
 * layer on scroll-out. Purely decorative (`aria-hidden`, `pointer-events-none`); colors come from
 * tokens, so it adapts to skin + dark, and all motion is gated on reduced motion. Drop it into any
 * `relative` section and give the content a higher `z-index` (e.g. wrap it in `relative z-10`).
 */
export function HeroCanvas({
    variant = 'glow',
    className,
    particleCount = 54,
    tones = ['primary', 'info'],
    lineCount,
    lineGap,
    lines,
    parallax,
}: HeroCanvasProps) {
    const content =
        variant === 'shader' ? (
            <ShaderLayer tones={tones} />
        ) : variant === 'lines' ? (
            <LinesLayer tones={tones} lineCount={lineCount} lineGap={lineGap} lines={lines} />
        ) : variant === 'glow' ? (
            <GlowLayer tones={tones} />
        ) : variant === 'dots' ? (
            <DotGrid masked className="absolute inset-0 opacity-70" />
        ) : (
            <ParticleField count={particleCount} />
        )

    return (
        <ParallaxLayer parallax={parallax} className={className}>
            {content}
        </ParallaxLayer>
    )
}
