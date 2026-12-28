import {cn} from '@/lib/cn'

interface DotGridProps {
    /** Dot spacing in px. */
    size?: number
    /** Apply a radial fade mask (used for bounded sections like the hero). */
    masked?: boolean
    className?: string
}

/**
 * Decorative token-colored dot-grid texture (a `radial-gradient` of `--border` dots). Used to give
 * large empty surfaces some structure. `masked` adds a radial fade so a bounded section's grid
 * dissolves at the edges; leave it off for a full-page backdrop. Purely decorative (`aria-hidden`,
 * no pointer events); the color is a semantic token so it adapts to skin + dark mode.
 */
export function DotGrid({size = 24, masked = false, className}: DotGridProps) {
    return (
        <div
            aria-hidden
            className={cn(
                'pointer-events-none',
                masked && '[mask-image:radial-gradient(ellipse_at_center,#000,transparent_75%)]',
                className,
            )}
            style={{
                backgroundImage: 'radial-gradient(var(--border) 1px, transparent 1px)',
                backgroundSize: `${size}px ${size}px`,
            }}
        />
    )
}
