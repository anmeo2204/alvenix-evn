import type {Accent} from '@/data/quickCreate'

/**
 * Categorical accent → literal token classes for icon tiles. Tailwind only emits
 * class strings it sees literally, so these must stay spelled out (same pattern
 * as the mega-menu `accentTile`). Used by the quick-create + apps menus.
 */
export const accentTile: Record<Accent, string> = {
    primary: 'bg-primary/10 text-primary',
    success: 'bg-success/10 text-success',
    warning: 'bg-warning/10 text-warning',
    info: 'bg-info/10 text-info',
    danger: 'bg-danger/10 text-danger',
}

/** Solid variant of `accentTile` (uses the on-color `*-foreground` tokens) — for active/selected tiles. */
export const accentTileSolid: Record<Accent, string> = {
    primary: 'bg-primary text-primary-foreground',
    success: 'bg-success text-success-foreground',
    warning: 'bg-warning text-warning-foreground',
    info: 'bg-info text-info-foreground',
    danger: 'bg-danger text-danger-foreground',
}
