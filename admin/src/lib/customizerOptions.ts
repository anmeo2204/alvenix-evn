import type {ToastPosition, PanelHeaderVariant} from '@/components/ui'
import type {SplashFrequency} from '@/context/LayoutContext'
import {
    PAGE_LOADER_KINDS,
    type PageLoaderKind,
    PAGE_TRANSITION_KINDS,
    type PageTransitionKind,
} from '@/lib/motion'

/**
 * Shared option tables for the Layout Customizer panel and its full-page twin (Layout Settings).
 * Both render the same pickers, so the id→i18n-key lists live here once. Keys resolve in the
 * `customizer` namespace.
 */

/** Capitalize the first letter — turns an option id into its `<prefix><Cap>` i18n key suffix. */
export const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

export const TOAST_POSITIONS: {id: ToastPosition; key: string}[] = [
    {id: 'top-center', key: 'toastTopCenter'},
    {id: 'top-right', key: 'toastTopRight'},
    {id: 'bottom-left', key: 'toastBottomLeft'},
    {id: 'bottom-right', key: 'toastBottomRight'},
    {id: 'center', key: 'toastCenter'},
]

export const PAGE_TRANSITION_OPTS: {id: PageTransitionKind; key: string}[] = PAGE_TRANSITION_KINDS.map(
    (id) => ({
        id,
        key: `pageTransition${cap(id)}`,
    }),
)

export const PAGE_LOADER_OPTS: {id: PageLoaderKind; key: string}[] = PAGE_LOADER_KINDS.map((id) => ({
    id,
    key: `pageLoader${cap(id)}`,
}))

export const SPLASH_FREQ_OPTS: {id: SplashFrequency; key: string}[] = [
    {id: 'always', key: 'loaderFreqAlways'},
    {id: 'once', key: 'loaderFreqOnce'},
]

export const PANEL_HEADER_OPTS: {id: PanelHeaderVariant; key: string}[] = [
    {id: 'default', key: 'panelHeaderDefault'},
    {id: 'muted', key: 'panelHeaderMuted'},
    {id: 'dark', key: 'panelHeaderDark'},
    {id: 'black', key: 'panelHeaderBlack'},
    {id: 'skin', key: 'panelHeaderSkin'},
]
