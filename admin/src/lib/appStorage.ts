/**
 * Single source of truth for the storage keys the app writes — used by "Reset to defaults" to wipe
 * everything for a clean slate. Keep this list in sync when a new persisted key is introduced.
 *
 * The login session is an HttpOnly cookie plus in-memory state, so a reset does NOT sign the user out.
 */

/** localStorage keys (owning file in comments). */
export const APP_LOCAL_KEYS = [
    'layout_config', // LayoutContext (STORAGE_KEY)
    'design_skin', // LayoutContext (SKIN_KEY)
    'oled_dark', // LayoutContext (OLED_KEY)
    'theme', // useTheme
    'language', // i18n (i18next LanguageDetector)
    'nav-favorites', // useFavorites
    'user-status', // usePresence
    'recent-routes', // useRecentRoutes
    'chat-rail-collapsed', // ChatProvider
    'chat-state-v2', // data/chat (STORAGE_KEY)
    'chat-list-mode', // ChatPage (list display mode)
    'emoji-mart.frequently', // emoji-mart ("Frequently used" history, ThreadPane composer)
    'emoji-mart.last', // emoji-mart (last-used emoji)
    'chat-state-v1', // data/chat (legacy pre-v2 key — clean up if left behind)
    'contacts-state-v1', // data/contactApps (STORAGE_KEY)
    'contacts-view-mode', // legacy (removed board-view preference — clean up if left behind)
    'scrumboard-state-v1', // data/scrumboard (STORAGE_KEY)
    'calendar-state-v2', // data/calendar (STORAGE_KEY)
    'calendar-state-v1', // data/calendar (legacy pre-v2 key — clean up if left behind)
    'invoice-state-v1', // data/invoice (STORAGE_KEY)
    'cookie-consent-v1', // data/cookies (STORAGE_KEY)
] as const

/** sessionStorage keys. */
export const APP_SESSION_KEYS = [
    'app-splash-shown', // AppSplash (SESSION_KEY)
    'kpi-flip-hint-shown', // KpiTile flip-variant auto-flip teaser (once per session)
] as const

/**
 * Remove every app-owned key from local/sessionStorage. Does not touch the login session.
 * Callers typically follow this with `window.location.reload()` so in-memory stores
 * (theme, skin, favorites, presence, scrumboard, calendar, config) re-hydrate from defaults.
 */
export function clearAppStorage(): void {
    try {
        for (const key of APP_LOCAL_KEYS) localStorage.removeItem(key)
    } catch {
        /* ignore */
    }
    try {
        for (const key of APP_SESSION_KEYS) sessionStorage.removeItem(key)
    } catch {
        /* ignore */
    }
}
