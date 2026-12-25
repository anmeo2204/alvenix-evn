import {PAGE_HEADER_SLOT} from './PageHeader'
import {Suspense, useEffect, useState} from 'react'
import {
    UNSAFE_LocationContext as LocationContext,
    useLocation,
    useNavigationType,
    useOutlet,
} from 'react-router-dom'
import {AnimatePresence} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {Sidebar} from './Sidebar'
import {Header} from './Header'
import {Footer} from './Footer'
import {LayoutCustomizer} from './overlays/LayoutCustomizer'
import {SearchOverlay} from './overlays/SearchOverlay'
import {NotificationsPanel} from './overlays/NotificationsPanel'
import {ShortcutsModal} from './overlays/ShortcutsModal'
import {PageLoader} from '@/components/loading/PageLoader'
import {BackToTop, RouteProgress} from '@/components/ui'
import {CursorGlow} from '@/components/motion'
import {useNotifications} from '@/hooks/useNotifications'
import {PageTransition} from '@/components/motion'
import {pushRoute} from '@/hooks/useRecentRoutes'
import {trackPageView} from '@/lib/analytics'
import {useLayout} from '@/context/LayoutContext'
import {features} from '@/config/features'
import {useRouteLayout} from './routeLayout'

export function AppLayout() {
    const [sidebarOpen, setSidebarOpen] = useState(false)
    const [customizerOpen, setCustomizerOpen] = useState(false)
    const [searchOpen, setSearchOpen] = useState(false)
    const [notificationsOpen, setNotificationsOpen] = useState(false)
    const location = useLocation()
    // useOutlet() element is captured per render, so AnimatePresence keeps the OLD page while it exits (a live <Outlet/> would already show the new route).
    const outlet = useOutlet()
    // Pin the location too: the exiting page (RequirePermission keys on location, PageHeader reads pathname) would otherwise re-render/remount against the NEW route.
    const pinned = {location, navigationType: useNavigationType()}
    const {config} = useLayout()
    const {t} = useTranslation('common')
    const {notifications, unreadCount, markRead, markAllRead, resolve} = useNotifications()

    // Route-forced presentation, all derived from the route registry (@/routes): full-bleed
    // (edge-to-edge, no main padding), header-only, pinned footer, hidden chat widgets. Saved
    // config is untouched — these only force presentation for specific routes.
    const {forceHeaderOnly, forceFixedFooter, fullBleed} = useRouteLayout()

    // Track visited routes for the ⌘K palette's "Recent" group.
    useEffect(() => {
        pushRoute(location.pathname)
    }, [location.pathname])

    // GA4 page view on every navigation (any source: nav links, ⌘K, back/forward).
    // Deferred a tick so the new page's <title> (set by PageHeader/useDocumentTitle) is live.
    useEffect(() => {
        const id = setTimeout(() => trackPageView(location.pathname), 0)
        return () => clearTimeout(id)
    }, [location.pathname])

    // Reset scroll to the top of the page on navigation — the window is the
    // scroll container (sticky header/footer), so it otherwise keeps the prior
    // page's scroll position (showing the loader / new page part-scrolled).
    useEffect(() => {
        window.scrollTo(0, 0)
    }, [location.pathname])

    // ⌘K / Ctrl-K toggles the search overlay (only when the search feature is enabled).
    useEffect(() => {
        if (!features.header.search) return
        const onKey = (e: KeyboardEvent) => {
            if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
                e.preventDefault()
                setSearchOpen((o) => !o)
            }
        }
        window.addEventListener('keydown', onKey)
        return () => window.removeEventListener('keydown', onKey)
    }, [])

    return (
        <div
            className="app-shell"
            data-fixed-nav={config.fixedNav}
            data-sticky-header={config.stickyPageHeader}
            data-fixed-footer={config.fixedFooter || forceFixedFooter}
            data-min-sidebar={config.minSidebar}
            data-dual-sidebar={config.dualSidebar}
            data-header-only={config.headerOnly || forceHeaderOnly}
        >
            <RouteProgress />
            {config.cursorGlow && <CursorGlow className="hidden lg:block" />}
            <a
                href="#main-content"
                className="sr-only focus:not-sr-only focus:absolute focus:left-4 focus:top-4 focus:z-[100] focus:rounded-lg focus:bg-primary focus:px-4 focus:py-2 focus:text-sm focus:font-medium focus:text-primary-foreground focus:shadow-lg"
            >
                {t('skipToContent')}
            </a>
            <Sidebar open={sidebarOpen} onClose={() => setSidebarOpen(false)} />

            <div className="app-content">
                <Header
                    onMenuClick={() => setSidebarOpen(true)}
                    onCustomizerClick={() => setCustomizerOpen(true)}
                    onSearchClick={() => setSearchOpen(true)}
                    onNotificationsClick={() => setNotificationsOpen(true)}
                    unreadCount={unreadCount}
                />
                <div id={PAGE_HEADER_SLOT} className="contents" />
                <main id="main-content" className={`flex-1 ${fullBleed ? '' : 'px-4 py-6 lg:px-6 lg:py-6'}`}>
                    {/* Suspense sits outside PageTransition so the loader is not itself animated and the page animates once, after it loads. */}
                    <Suspense fallback={<PageLoader />}>
                        <AnimatePresence mode="wait">
                            <PageTransition key={location.pathname}>
                                <LocationContext.Provider value={pinned}>{outlet}</LocationContext.Provider>
                            </PageTransition>
                        </AnimatePresence>
                    </Suspense>
                </main>
                <Footer />
            </div>

            {features.header.customizer && (
                <LayoutCustomizer open={customizerOpen} onClose={() => setCustomizerOpen(false)} />
            )}
            {features.header.search && (
                <SearchOverlay open={searchOpen} onClose={() => setSearchOpen(false)} />
            )}
            {features.header.notifications && (
                <NotificationsPanel
                    open={notificationsOpen}
                    onClose={() => setNotificationsOpen(false)}
                    notifications={notifications}
                    unreadCount={unreadCount}
                    markRead={markRead}
                    markAllRead={markAllRead}
                    resolve={resolve}
                />
            )}

            <ShortcutsModal />
            <BackToTop />
        </div>
    )
}
