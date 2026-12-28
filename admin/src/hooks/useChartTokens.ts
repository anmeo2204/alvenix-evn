import {useSyncExternalStore} from 'react'

/**
 * Reads the app's semantic color tokens (raw CSS vars on <html>) so charts can use
 * theme- and skin-aware colors. Re-reads when the theme (`.dark`), skin
 * (`data-skin`) or OLED (`data-oled`) attributes change, so charts re-skin live.
 *
 * Backed by a single module-level store (mirrors `useTheme`/`usePresence`): ONE shared
 * `MutationObserver` for the whole app instead of one per chart, and a stable snapshot identity
 * that only changes when the token values actually change — so a page with N charts does N× less
 * work on a theme toggle, and downstream `useMemo([tokens])`/rAF effects don't churn needlessly.
 */
export interface ChartTokens {
    primary: string
    success: string
    warning: string
    danger: string
    info: string
    foreground: string
    mutedForeground: string
    border: string
    surface: string
    surfaceMuted: string
    background: string
    /** Categorical series palette derived from the tokens above. */
    series: string[]
}

const clamp = (n: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, n))

/** Parse a #rgb / #rrggbb color to HSL (h 0–360, s/l 0–1). Returns null on anything else. */
function hexToHsl(hex: string): {h: number; s: number; l: number} | null {
    let m = hex.trim().replace('#', '')
    if (m.length === 3) m = m.replace(/./g, (c) => c + c)
    if (!/^[0-9a-fA-F]{6}$/.test(m)) return null
    const r = parseInt(m.slice(0, 2), 16) / 255
    const g = parseInt(m.slice(2, 4), 16) / 255
    const b = parseInt(m.slice(4, 6), 16) / 255
    const max = Math.max(r, g, b)
    const min = Math.min(r, g, b)
    const d = max - min
    const l = (max + min) / 2
    let h = 0
    let s = 0
    if (d) {
        s = d / (1 - Math.abs(2 * l - 1))
        if (max === r) h = ((g - b) / d) % 6
        else if (max === g) h = (b - r) / d + 2
        else h = (r - g) / d + 4
        h *= 60
        if (h < 0) h += 360
    }
    return {h, s, l}
}

function hslToHex(h: number, s: number, l: number): string {
    h = ((h % 360) + 360) % 360
    const c = (1 - Math.abs(2 * l - 1)) * s
    const x = c * (1 - Math.abs(((h / 60) % 2) - 1))
    const m = l - c / 2
    const [r, g, b] =
        h < 60
            ? [c, x, 0]
            : h < 120
              ? [x, c, 0]
              : h < 180
                ? [0, c, x]
                : h < 240
                  ? [0, x, c]
                  : h < 300
                    ? [x, 0, c]
                    : [c, 0, x]
    const to = (n: number) =>
        Math.round((n + m) * 255)
            .toString(16)
            .padStart(2, '0')
    return `#${to(r)}${to(g)}${to(b)}`
}

/**
 * Skin-aware categorical palette. Prefers a skin-provided palette (`--c1..--c6`, e.g. Prism);
 * otherwise builds a distinct multi-hue set anchored on the skin's primary hue — the first entry is
 * the exact primary, the rest are hue-rotated with normalized S/L so they stay vivid + distinct on
 * any skin (incl. mono Graphite) and in dark mode.
 */
function buildSeries(v: (n: string) => string, primary: string, fallback: string[]): string[] {
    const c1 = v('--c1')
    if (c1) {
        const palette = ['--c1', '--c2', '--c3', '--c4', '--c5', '--c6'].map(v).filter(Boolean)
        if (palette.length) return palette
    }
    const base = hexToHsl(primary)
    if (!base) return fallback
    const dark = document.documentElement.classList.contains('dark')
    const s = clamp(base.s, 0.5, 0.72)
    const l = clamp(base.l, 0.45, 0.6) + (dark ? 0.08 : 0)
    const offsets = [55, 120, 190, 255, 310]
    return [primary, ...offsets.map((o) => hslToHex(base.h + o, s, l))]
}

function read(): ChartTokens {
    const s = getComputedStyle(document.documentElement)
    const v = (n: string) => s.getPropertyValue(n).trim()
    const primary = v('--primary')
    const success = v('--success')
    const warning = v('--warning')
    const danger = v('--danger')
    const info = v('--info')
    return {
        primary,
        success,
        warning,
        danger,
        info,
        foreground: v('--foreground'),
        mutedForeground: v('--muted-foreground'),
        border: v('--border'),
        surface: v('--surface'),
        surfaceMuted: v('--surface-muted'),
        background: v('--background'),
        series: buildSeries(v, primary, [primary, success, warning, info, danger]),
    }
}

const EMPTY: ChartTokens = {
    primary: '#0067ff',
    success: '#16a34a',
    warning: '#d97706',
    danger: '#dc2626',
    info: '#0ea5e9',
    foreground: '#0f172a',
    mutedForeground: '#64748b',
    border: '#e5e8ee',
    surface: '#ffffff',
    surfaceMuted: '#f1f5f9',
    background: '#f6f7f9',
    series: ['#0067ff', '#16a34a', '#d97706', '#0ea5e9', '#dc2626'],
}

/** Field-wise equality so the snapshot reference only changes when a token value actually changes. */
function sameTokens(a: ChartTokens, b: ChartTokens): boolean {
    return (
        a.primary === b.primary &&
        a.success === b.success &&
        a.warning === b.warning &&
        a.danger === b.danger &&
        a.info === b.info &&
        a.foreground === b.foreground &&
        a.mutedForeground === b.mutedForeground &&
        a.border === b.border &&
        a.surface === b.surface &&
        a.surfaceMuted === b.surfaceMuted &&
        a.background === b.background &&
        a.series.length === b.series.length &&
        a.series.every((c, i) => c === b.series[i])
    )
}

// --- Module store: one observer + one cached snapshot shared by every chart -----------------
let snapshot: ChartTokens = typeof document === 'undefined' ? EMPTY : read()
let observer: MutationObserver | null = null
const listeners = new Set<() => void>()

function recompute() {
    const next = typeof document === 'undefined' ? EMPTY : read()
    if (sameTokens(snapshot, next)) return // no real change → keep the same reference, don't notify
    snapshot = next
    for (const l of listeners) l()
}

function subscribe(onChange: () => void): () => void {
    listeners.add(onChange)
    if (!observer && typeof document !== 'undefined') {
        observer = new MutationObserver(recompute)
        observer.observe(document.documentElement, {
            attributes: true,
            attributeFilter: ['class', 'data-skin', 'data-oled'],
        })
        recompute() // sync in case the theme/skin changed since the store last had a subscriber
    }
    return () => {
        listeners.delete(onChange)
        if (listeners.size === 0 && observer) {
            observer.disconnect()
            observer = null
        }
    }
}

const getSnapshot = () => snapshot
const getServerSnapshot = () => EMPTY

export function useChartTokens(): ChartTokens {
    return useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot)
}
