import {createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode} from 'react'
import type {ToastPosition, PanelHeaderVariant} from '@/components/ui'
import type {PageTransitionKind, PageLoaderKind} from '@/lib/motion'
import {clearAppStorage} from '@/lib/appStorage'
// defaultLayout/layoutPresets/DEFAULT_SKIN live in a standalone config module so the Starter Kit
// Builder can emit a buyer's chosen defaults; re-exported below to keep the import surface stable.
import {defaultLayout, layoutPresets, DEFAULT_SKIN} from '@/config/layoutDefaults'

export type SplashFrequency = 'always' | 'once'

export interface LayoutConfig {
    /** Show the secondary "primary nav" row under the header. */
    showPrimaryNav: boolean
    /** Header stays pinned to the top while scrolling. */
    fixedNav: boolean
    /** Hide the header on scroll-down, reveal on scroll-up. */
    autoHideNav: boolean
    /** Page header sticks below the nav while scrolling. */
    stickyPageHeader: boolean
    /** Footer pins to the bottom of the viewport. */
    fixedFooter: boolean
    /** Collapse the sidebar to an icon rail (expands on hover). */
    minSidebar: boolean
    /** Dual sidebar: icon rail + secondary panel (tooltips, no hover-expand). */
    dualSidebar: boolean
    /** Header-only layout — hide the sidebar; nav lives in the header. */
    headerOnly: boolean
    /** Dark sidebar even when the page theme is light. */
    darkSidebar: boolean
    /** True-black (OLED) variant of the dark sidebar. */
    oledSidebar: boolean
    /** Standalone floating chat bubble (bottom-right launcher → panel). */
    chatBubble: boolean
    /** Right-pinned chat rail of users (contact cards → per-user windows). */
    chatRail: boolean
    /** Ambient radial glow that follows the cursor (off by default). */
    cursorGlow: boolean
    /** Sidebar groups behave as an accordion (only one open at a time). */
    accordionMenu: boolean
    /** Where toasts appear. */
    toastPosition: ToastPosition
    /** Route-change transition effect. */
    pageTransition: PageTransitionKind
    /** Initial app-splash / route-loader style. */
    pageLoader: PageLoaderKind
    /** Show the loader while lazy in-app pages load. */
    routeLoader: boolean
    /** How often the initial splash shows. */
    splashFrequency: SplashFrequency
    /** Header chrome for `Panel` portlets (see the /ui/panels demo). */
    panelHeaderVariant: PanelHeaderVariant
    /** Stretch panels in a grid row to match the tallest. */
    panelEqualHeight: boolean
}

// Re-exported for a stable import surface (definitions now live in @/config/layoutDefaults).
export {defaultLayout, layoutPresets} from '@/config/layoutDefaults'

const STORAGE_KEY = 'layout_config'
const SKIN_KEY = 'design_skin'
const OLED_KEY = 'oled_dark'

/**
 * Visual design skins. `default` = clean indigo SaaS; `bento` = Bento Studio
 * (distinct warm layout); `aqua`/`lime`/`lilac` = color variants of the
 * standard layout.
 */
export type Skin =
    | 'default'
    | 'bento'
    | 'aqua'
    | 'lime'
    | 'lilac'
    | 'prism'
    | 'midnight'
    | 'ocean'
    | 'graphite'
    | 'emerald'
    | 'amber'
    | 'coral'
    | 'console'

export const SKINS: Skin[] = [
    'default',
    'aqua',
    'lime',
    'lilac',
    'prism',
    'midnight',
    'ocean',
    'graphite',
    'emerald',
    'amber',
    'coral',
    'console',
    'bento',
]

interface LayoutContextValue {
    config: LayoutConfig
    update: (partial: Partial<LayoutConfig>) => void
    applyPreset: (name: keyof typeof layoutPresets) => void
    reset: () => void
    skin: Skin
    setSkin: (skin: Skin) => void
    /** True-black (OLED) dark — applies pure-black neutrals when in dark mode. */
    oledDark: boolean
    setOledDark: (v: boolean) => void
}

const LayoutContext = createContext<LayoutContextValue | null>(null)

function loadConfig(): LayoutConfig {
    try {
        const raw = localStorage.getItem(STORAGE_KEY)
        if (raw) return {...defaultLayout, ...(JSON.parse(raw) as Partial<LayoutConfig>)}
    } catch {
        /* ignore */
    }
    return defaultLayout
}

function loadSkin(): Skin {
    try {
        const raw = localStorage.getItem(SKIN_KEY)
        if (raw && (SKINS as string[]).includes(raw)) return raw as Skin
    } catch {
        /* ignore */
    }
    return DEFAULT_SKIN
}

function loadOled(): boolean {
    try {
        return localStorage.getItem(OLED_KEY) === 'true'
    } catch {
        return false
    }
}

export function LayoutProvider({children}: {children: ReactNode}) {
    const [config, setConfig] = useState<LayoutConfig>(loadConfig)
    const [skin, setSkinState] = useState<Skin>(loadSkin)
    const [oledDark, setOledState] = useState<boolean>(loadOled)

    useEffect(() => {
        try {
            localStorage.setItem(STORAGE_KEY, JSON.stringify(config))
        } catch {
            /* ignore */
        }
    }, [config])

    // Reflect the skin on <html data-skin> and persist it.
    useEffect(() => {
        document.documentElement.dataset.skin = skin
        try {
            localStorage.setItem(SKIN_KEY, skin)
        } catch {
            /* ignore */
        }
    }, [skin])

    // Reflect OLED on <html data-oled> and persist it.
    useEffect(() => {
        if (oledDark) document.documentElement.dataset.oled = 'true'
        else delete document.documentElement.dataset.oled
        try {
            localStorage.setItem(OLED_KEY, String(oledDark))
        } catch {
            /* ignore */
        }
    }, [oledDark])

    const update = useCallback((partial: Partial<LayoutConfig>) => {
        setConfig((c) => ({...c, ...partial}))
    }, [])

    const applyPreset = useCallback((name: keyof typeof layoutPresets) => {
        setConfig(layoutPresets[name])
    }, [])

    // Full "reset to defaults": wipe every app-saved key (keeping auth) and reload, so all in-memory
    // stores (theme/skin/favorites/presence/scrumboard/calendar/config) re-hydrate from defaults+seed.
    const reset = useCallback(() => {
        clearAppStorage()
        window.location.reload()
    }, [])

    const setSkin = useCallback((s: Skin) => setSkinState(s), [])
    const setOledDark = useCallback((v: boolean) => setOledState(v), [])

    const value = useMemo(
        () => ({config, update, applyPreset, reset, skin, setSkin, oledDark, setOledDark}),
        [config, update, applyPreset, reset, skin, setSkin, oledDark, setOledDark],
    )

    return <LayoutContext.Provider value={value}>{children}</LayoutContext.Provider>
}

export function useLayout() {
    const ctx = useContext(LayoutContext)
    if (!ctx) throw new Error('useLayout must be used within <LayoutProvider>')
    return ctx
}
