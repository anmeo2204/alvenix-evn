import type {Transition, Variants} from 'motion/react'

/**
 * Single source of truth for motion across the panel — mirrors how
 * `styles/index.css` owns color. Components should pull durations, easings and
 * variants from here instead of hardcoding magic numbers.
 */

/** Expressive "ease out" curve used for most entrances. */
export const EASE_OUT = [0.16, 1, 0.3, 1] as const

export const DURATION = {
    fast: 0.15,
    base: 0.25,
    slow: 0.4,
} as const

/** Default spring — set globally via MotionConfig, good for layout + gestures. */
export const spring: Transition = {type: 'spring', stiffness: 300, damping: 30}

/** Snappier spring for small interactive feedback (taps, toggles). */
export const springSnappy: Transition = {type: 'spring', stiffness: 500, damping: 32}

/** Gentle shared-element spring — shared-layout morphs (apps waffle, create
 *  button, toast stack) where a softer settle reads better than the default. */
export const springGentle: Transition = {type: 'spring', stiffness: 200, damping: 22}

/* ------------------------------------------------------------------ *
 * Reusable variants
 * ------------------------------------------------------------------ */

export const fade: Variants = {
    hidden: {opacity: 0},
    visible: {opacity: 1, transition: {duration: DURATION.base}},
    exit: {opacity: 0, transition: {duration: DURATION.fast}},
}

export const fadeInUp: Variants = {
    hidden: {opacity: 0, y: 12},
    visible: {opacity: 1, y: 0, transition: {duration: DURATION.base, ease: EASE_OUT}},
    exit: {opacity: 0, y: -8, transition: {duration: DURATION.fast}},
}

export const scaleIn: Variants = {
    hidden: {opacity: 0, scale: 0.96},
    visible: {opacity: 1, scale: 1, transition: spring},
    exit: {opacity: 0, scale: 0.98, transition: {duration: DURATION.fast}},
}

/** Off-canvas drawer (mobile sidebar). */
export const slideInLeft: Variants = {
    hidden: {x: '-100%'},
    visible: {x: 0, transition: spring},
    exit: {x: '-100%', transition: {duration: DURATION.base, ease: EASE_OUT}},
}

/** Off-canvas panel from the right (layout customizer). */
export const slideInRight: Variants = {
    hidden: {x: '100%'},
    visible: {x: 0, transition: spring},
    exit: {x: '100%', transition: {duration: DURATION.base, ease: EASE_OUT}},
}

/** Pop from an anchored corner (chat widget panel). Pair with a `transform-origin`. */
export const popUp: Variants = {
    hidden: {opacity: 0, scale: 0.92, y: 12},
    visible: {opacity: 1, scale: 1, y: 0, transition: spring},
    exit: {opacity: 0, scale: 0.96, y: 8, transition: {duration: DURATION.fast}},
}

/** Header entrance — staggered drop-in (from the top) for the top-bar controls,
 *  nav links and mega-menu triggers. Shared so the whole header cascades in sync. */
export const headerStagger: Variants = {
    hidden: {},
    visible: {transition: {staggerChildren: 0.05, delayChildren: 0.08}},
}
export const headerStaggerItem: Variants = {
    hidden: {opacity: 0, y: -8},
    visible: {opacity: 1, y: 0, transition: {duration: DURATION.base, ease: EASE_OUT}},
}

/** Container that staggers its children in/out. */
export const staggerContainer: Variants = {
    hidden: {},
    visible: {
        transition: {staggerChildren: 0.06, delayChildren: 0.04},
    },
    exit: {
        transition: {staggerChildren: 0.03, staggerDirection: -1},
    },
}

/** Child of a `staggerContainer`. */
export const staggerItem: Variants = {
    hidden: {opacity: 0, y: 16},
    visible: {opacity: 1, y: 0, transition: {type: 'spring', stiffness: 300, damping: 24}},
    exit: {opacity: 0, y: -8, transition: {duration: DURATION.fast}},
}

/** Expand/collapse for submenus and accordions (animates height auto ↔ 0). */
export const collapse: Variants = {
    hidden: {height: 0, opacity: 0},
    visible: {height: 'auto', opacity: 1, transition: {duration: DURATION.base, ease: EASE_OUT}},
    exit: {height: 0, opacity: 0, transition: {duration: DURATION.base, ease: EASE_OUT}},
}

/** Hover micro-interaction: a small lift. Pair with `whileHover`. */
export const hoverLift = {y: -4, transition: springSnappy}

/** Scroll-triggered reveal — use with `whileInView` (+ `viewport={{ once: true }}`). */
export const revealInView: Variants = {
    hidden: {opacity: 0, y: 24},
    visible: {opacity: 1, y: 0, transition: {duration: DURATION.slow, ease: EASE_OUT}},
}

/** Viewport margin for scroll-reveal triggers (`whileInView` viewport.margin). */
export const REVEAL_MARGIN = '-80px'

/** Named scroll-parallax travel distances (px) for the `<Parallax>` wrapper — element drifts from
 *  +distance (entering) to -distance (leaving). Keeps tuning out of JSX. */
export const PARALLAX_DISTANCE = {
    heading: 12,
    card: 16,
    section: 26,
    band: 44,
    glow: 54,
    hero: 60,
} as const

/** Route-level page transition (used by the layout). */
export const pageVariants: Variants = {
    hidden: {opacity: 0, y: 8},
    visible: {opacity: 1, y: 0, transition: {duration: DURATION.base, ease: EASE_OUT}},
    exit: {opacity: 0, y: -8, transition: {duration: DURATION.fast}},
}

/* ------------------------------------------------------------------ *
 * Selectable page transitions (free reimplementations of paid
 * "curtain" effects — clip-path / transform only, no Motion+).
 * The active kind is driven by `config.pageTransition`; `PageTransition`
 * falls back to `fade` under reduced motion (clip-path isn't covered by
 * MotionConfig's reduced-motion handling).
 * ------------------------------------------------------------------ */

export const PAGE_TRANSITION_KINDS = ['none', 'fade', 'slide', 'clipWipe', 'iris', 'doors', 'blinds'] as const
export type PageTransitionKind = (typeof PAGE_TRANSITION_KINDS)[number]

/** Page-loading (splash / route loader) styles — see `src/components/loading/`. */
export const PAGE_LOADER_KINDS = ['branded', 'minimal', 'playful'] as const
export type PageLoaderKind = (typeof PAGE_LOADER_KINDS)[number]

/** No transition — content swaps instantly. */
const ptNone: Variants = {
    hidden: {opacity: 1},
    visible: {opacity: 1, transition: {duration: 0}},
    exit: {opacity: 1, transition: {duration: 0}},
}

/** Plain crossfade. */
const ptFade: Variants = {
    hidden: {opacity: 0},
    visible: {opacity: 1, transition: {duration: DURATION.base, ease: EASE_OUT}},
    exit: {opacity: 0, transition: {duration: DURATION.fast}},
}

/** Directional clip-path wipe (left → right reveal). */
const ptClipWipe: Variants = {
    hidden: {opacity: 0, clipPath: 'inset(0 100% 0 0)'},
    visible: {
        opacity: 1,
        clipPath: 'inset(0 0% 0 0)',
        transition: {duration: DURATION.slow, ease: EASE_OUT},
    },
    exit: {opacity: 0, transition: {duration: DURATION.fast}},
}

/** Circular aperture (iris) reveal from the centre. */
const ptIris: Variants = {
    hidden: {opacity: 0, clipPath: 'circle(0% at 50% 50%)'},
    visible: {
        opacity: 1,
        clipPath: 'circle(150% at 50% 50%)',
        transition: {duration: DURATION.slow, ease: EASE_OUT},
    },
    exit: {opacity: 0, transition: {duration: DURATION.fast}},
}

/** Center-out "doors" — content unveils from the middle to both edges. */
const ptDoors: Variants = {
    hidden: {opacity: 0, clipPath: 'inset(0 50% 0 50%)'},
    visible: {
        opacity: 1,
        clipPath: 'inset(0 0% 0 0%)',
        transition: {duration: DURATION.slow, ease: EASE_OUT},
    },
    exit: {opacity: 0, transition: {duration: DURATION.fast}},
}

/** Map of every selectable transition. `blinds` lets the page itself fade while
 *  a `BlindsOverlay` performs the slat reveal on top. */
export const PAGE_TRANSITIONS: Record<PageTransitionKind, Variants> = {
    none: ptNone,
    fade: ptFade,
    slide: pageVariants,
    clipWipe: ptClipWipe,
    iris: ptIris,
    doors: ptDoors,
    blinds: ptFade,
}
