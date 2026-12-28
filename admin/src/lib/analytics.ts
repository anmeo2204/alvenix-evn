// =============================================================================
// analytics.ts — GTM + GA4 user-activity tracking (env-gated, optional).
//
// No-ops entirely unless `VITE_GTM_ID` is set. So local dev and the default build
// never inject GTM or send data — no dev/localhost noise in GA4, no tracking baked
// into the source. Set VITE_GTM_ID to your own GTM container to enable it.
//
// Every event is namespaced `lux_*` and stamped with `app_name: 'alvenix'` so it
// coexists with any other tags in a shared container without colliding on bare
// event names (`navigation`, `cta_click`, …). A single Custom-Event trigger
// (regex `^lux_`) + one GA4 tag can forward them all.
//
// Wiring is per-component: call the typed `track*` helpers from the relevant
// onClick / effect. `initAnalytics()` (called once in main.tsx) injects GTM and
// sets up the two things that can't be per-component: scroll depth + outbound.
// =============================================================================

const GTM_ID = import.meta.env.VITE_GTM_ID as string | undefined
const APP_NAME = 'alvenix'
const EVENT_PREFIX = 'lux_'

declare global {
    interface Window {
        dataLayer?: Record<string, unknown>[]
    }
}

/** True only when a GTM container id is configured. */
export const analyticsEnabled = Boolean(GTM_ID)

type ParamValue = string | number | boolean | undefined
type Params = Record<string, ParamValue>

/** Trim + cap free-text labels so we never push unbounded strings to GA4. */
const clip = (s: string | undefined, n = 100): string => (s || '').trim().slice(0, n)

/**
 * Situational context stamped onto EVERY event — the live appearance/layout state at the moment of
 * the interaction, so any event can be segmented in GA4 (e.g. dark-mode vs light). Read straight from
 * the DOM (index.html pre-paint sets skin/theme/lang/oled; AppLayout sets the sidebar-mode data-attrs
 * on `.app-shell`), so it always reflects the applied state. `active_*` prefix avoids clashing with
 * the builder's `skin`/`layout` params and settings' `value`.
 */
function context(): Params {
    if (typeof document === 'undefined') return {}
    const el = document.documentElement
    const shell = document.querySelector('.app-shell') as HTMLElement | null
    const sidebar =
        shell?.dataset.headerOnly === 'true'
            ? 'header-only'
            : shell?.dataset.dualSidebar === 'true'
              ? 'dual'
              : shell?.dataset.minSidebar === 'true'
                ? 'minified'
                : 'default'
    const w = window.innerWidth
    return {
        active_skin: el.dataset.skin || 'default',
        active_theme: el.classList.contains('dark') ? 'dark' : 'light',
        active_oled: el.dataset.oled === 'true',
        active_language: el.lang || 'en',
        active_sidebar: sidebar,
        viewport: w < 640 ? 'mobile' : w < 1024 ? 'tablet' : 'desktop',
    }
}

function push(payload: Record<string, unknown>): void {
    if (!analyticsEnabled) return
    try {
        window.dataLayer = window.dataLayer || []
        window.dataLayer.push(payload)
    } catch {
        /* dataLayer unavailable — ignore */
    }
}

/**
 * Core emit. Auto-prefixes the event name with `lux_` and stamps `app_name`.
 * Undefined params are dropped so GA4 never receives empty values.
 */
export function track(event: string, params?: Params): void {
    // Context first, then the per-event params (so an explicit param always wins).
    const payload: Record<string, unknown> = {event: EVENT_PREFIX + event, app_name: APP_NAME}
    const ctx = context()
    for (const key in ctx) {
        if (ctx[key] !== undefined) payload[key] = ctx[key]
    }
    if (params) {
        for (const key in params) {
            if (params[key] !== undefined) payload[key] = params[key]
        }
    }
    push(payload)
}

// ── typed helpers (call these from components) ──────────────────────────────

/** SPA page view — call on every route change (from AppLayout). */
export function trackPageView(path: string, title?: string): void {
    resetScrollDepth()
    track('page_view', {
        page_path: path,
        page_title: title || document.title,
        page_location: window.location.href,
    })
}

/**
 * A navigation click, tagged with WHERE it came from. `component` distinguishes
 * sidebar vs header vs mega-menu vs footer vs command-palette, etc.
 */
export function trackNavigation(component: string, linkText: string, linkUrl: string): void {
    track('navigation', {component, link_text: clip(linkText), link_url: linkUrl})
}

/** A header chrome action (open search / apps / design-system / fullscreen / …). */
export function trackHeaderAction(action: string): void {
    track('header_action', {action})
}

/** A sidebar action that isn't a plain nav (favorite toggle, search, section switch, …). */
export function trackSidebarAction(action: string, item?: string): void {
    track('sidebar_action', {action, item: clip(item)})
}

/** A settings/appearance change (theme, skin, language, a layout flag, presence). */
export function trackSettingsChange(setting: string, value: string): void {
    track('settings_change', {setting, value: clip(value)})
}

/**
 * Report a LayoutConfig patch as one `settings_change` (setting='layout',
 * value='key=val,key=val'). Reused by every layout-config surface — the Customizer
 * panel, the Layout Settings page, and its tabs — so a toggle reads the same
 * wherever it was flipped.
 */
export function trackLayoutPatch(patch: Record<string, unknown>): void {
    const value = Object.entries(patch)
        .map(([k, v]) => `${k}=${v}`)
        .join(',')
    trackSettingsChange('layout', value)
}

/** A chat-rail / chat-window interaction. */
export function trackChat(action: string, contact?: string): void {
    track('chat_action', {action, contact: clip(contact)})
}

/** Auth flow submit (login / register / forgot / reset / lock). */
export function trackAuth(action: string, status: 'submit' | 'success' = 'submit'): void {
    track('auth_action', {action, status})
}

/** A search / command-palette query. */
export function trackSearch(term: string, location: string): void {
    track('search', {search_term: clip(term), location})
}

/** A generic call-to-action / button click. */
export function trackCta(ctaText: string, location: string, component?: string): void {
    track('cta_click', {cta_text: clip(ctaText), location, component})
}

/** An off-origin link click. */
export function trackOutbound(url: string, text: string, location: string): void {
    track('outbound_click', {link_url: url, link_text: clip(text), location})
}

/** A runtime error. `fatal` = caught by the React error boundary (a crash) vs a stray window error. */
export function trackException(description: string, fatal: boolean): void {
    track('exception', {description: clip(description, 200), fatal})
}

// ── init: GTM injection + global (non-per-component) listeners ───────────────

let started = false

/** Inject GTM (once) and wire scroll-depth + outbound listeners. No-op when disabled. */
export function initAnalytics(): void {
    if (!analyticsEnabled || started || typeof window === 'undefined') return
    started = true

    window.dataLayer = window.dataLayer || []
    window.dataLayer.push({'gtm.start': Date.now(), event: 'gtm.js'})

    const script = document.createElement('script')
    script.async = true
    script.src = `https://www.googletagmanager.com/gtm.js?id=${GTM_ID}`
    document.head.appendChild(script)

    const noscript = document.createElement('noscript')
    const iframe = document.createElement('iframe')
    iframe.src = `https://www.googletagmanager.com/ns.html?id=${GTM_ID}`
    iframe.height = '0'
    iframe.width = '0'
    iframe.style.display = 'none'
    iframe.style.visibility = 'hidden'
    noscript.appendChild(iframe)
    document.body.appendChild(noscript)

    initScrollDepth()
    initOutbound()
    initExceptions()
    initWebVitals()
}

// Uncaught JS errors + unhandled promise rejections (non-fatal — the app kept running).
// Fatal render crashes come from the React <ErrorBoundary> instead.
function initExceptions(): void {
    window.addEventListener('error', (e) => {
        const where = e.filename ? ` @ ${e.filename}:${e.lineno ?? 0}` : ''
        trackException(`${e.message}${where}`, false)
    })
    window.addEventListener('unhandledrejection', (e) => {
        const reason = e.reason
        const msg = reason instanceof Error ? reason.message : String(reason)
        trackException(`unhandledrejection: ${msg}`, false)
    })
}

// Core Web Vitals — lazy-imported so `web-vitals` is its own chunk, fetched only when analytics is on
// (never in the buyer/dev bundle). CLS is a unitless fraction → ×1000 for GA4's integer convention.
function initWebVitals(): void {
    import('web-vitals')
        .then(({onCLS, onINP, onLCP, onFCP, onTTFB}) => {
            const send = (m: {name: string; value: number; rating: string; id: string}) => {
                track('web_vitals', {
                    metric: m.name,
                    value: Math.round(m.name === 'CLS' ? m.value * 1000 : m.value),
                    rating: m.rating,
                    metric_id: m.id,
                })
            }
            onCLS(send)
            onINP(send)
            onLCP(send)
            onFCP(send)
            onTTFB(send)
        })
        .catch(() => {
            /* web-vitals failed to load — ignore */
        })
}

// Scroll depth — fires once per 25/50/75/100% threshold, reset on each page view.
const SCROLL_MARKS = [25, 50, 75, 100]
let scrollFired: Record<number, boolean> = {}

function resetScrollDepth(): void {
    scrollFired = {}
}

function initScrollDepth(): void {
    const onScroll = () => {
        const d = document.documentElement
        const scrollable = d.scrollHeight - d.clientHeight
        if (scrollable <= 0) return
        const pct = Math.round(((window.scrollY || d.scrollTop) / scrollable) * 100)
        for (const mark of SCROLL_MARKS) {
            if (pct >= mark && !scrollFired[mark]) {
                scrollFired[mark] = true
                track('scroll_depth', {percent: mark})
            }
        }
    }
    window.addEventListener('scroll', onScroll, {passive: true})
    onScroll()
}

// Outbound — one delegated listener; off-origin links only (app nav is per-component).
function initOutbound(): void {
    document.addEventListener(
        'click',
        (e) => {
            const target = e.target as HTMLElement | null
            const a = target?.closest?.('a[href]') as HTMLAnchorElement | null
            if (!a) return
            const raw = a.getAttribute('href') || ''
            if (!raw || raw[0] === '#' || /^(mailto:|tel:|javascript:|sms:)/i.test(raw)) return
            let url: URL
            try {
                url = new URL(a.href, window.location.href)
            } catch {
                return
            }
            if (url.origin !== window.location.origin) {
                trackOutbound(url.href, a.textContent || a.getAttribute('aria-label') || '', 'external')
            }
        },
        true,
    )
}
