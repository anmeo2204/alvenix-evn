import {useState} from 'react'
import {AnimatePresence, motion, useMotionValueEvent, useScroll} from 'motion/react'
import {NavLink} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {Bell, Maximize2, Menu, Minimize2, Moon, Search, Settings2, Sun} from 'lucide-react'
import {BrandWordmark} from '@/components/BrandLogo'
import {useTheme} from '@/hooks/useTheme'
import {useFullscreen} from '@/hooks/useFullscreen'
import {useLayout} from '@/context/LayoutContext'
import {useRouteLayout} from '@/layout/routeLayout'
import {brand} from '@/config/brand'
import {features} from '@/config/features'
import {Button} from '@/components/ui'
import {LanguageMenu} from '@/layout/LanguageMenu'
import {ProfileMenu} from '@/layout/ProfileMenu'
import {DesignSystemMenu} from '@/layout/DesignSystemMenu'
import {AppsMenu} from '@/layout/AppsMenu'
import {HeaderMegaNav} from '@/layout/mega/HeaderMegaNav'
import {DURATION, EASE_OUT, headerStagger, headerStaggerItem} from '@/lib/motion'
import {trackHeaderAction, trackSettingsChange} from '@/lib/analytics'

interface HeaderProps {
    onMenuClick: () => void
    onCustomizerClick: () => void
    onSearchClick: () => void
    onNotificationsClick: () => void
    unreadCount: number
}

export function Header({
    onMenuClick,
    onCustomizerClick,
    onSearchClick,
    onNotificationsClick,
    unreadCount,
}: HeaderProps) {
    const {theme, toggleTheme} = useTheme()
    const {isFullscreen, toggle: toggleFullscreen} = useFullscreen()
    const {config} = useLayout()
    // The chat workspace forces header-only presentation — mirror the sidebar-less branches here.
    const {forceHeaderOnly} = useRouteLayout()
    const headerOnly = config.headerOnly || forceHeaderOnly
    const {t} = useTranslation(['header', 'nav'])

    // Auto-hide on scroll-down / reveal on scroll-up (when enabled).
    const {scrollY} = useScroll()
    const [hidden, setHidden] = useState(false)
    useMotionValueEvent(scrollY, 'change', (cur) => {
        if (!config.autoHideNav) {
            if (hidden) setHidden(false)
            return
        }
        const prev = scrollY.getPrevious() ?? 0
        setHidden(cur > prev && cur > 150)
    })

    return (
        <motion.header
            className="app-header border-b border-border bg-surface/80 backdrop-blur-sm"
            animate={{y: hidden ? '-100%' : 0}}
            transition={{duration: DURATION.base, ease: EASE_OUT}}
        >
            <div className="flex h-16 items-center gap-2 px-2 sm:gap-3 sm:px-4 lg:px-6">
                <button
                    onClick={onMenuClick}
                    className="rounded-lg p-2 text-muted-foreground hover:bg-surface-muted lg:hidden"
                    aria-label={t('header:openMenu')}
                >
                    <Menu className="h-5 w-5" />
                </button>

                {/* Brand — the sidebar (which normally carries it) is hidden in
            header-only mode, so surface the logo + name here instead. Shown only at lg+, mirroring
            the hamburger's `lg:hidden`: below lg the hamburger (→ drawer, which carries the brand) is
            the left anchor, so the brand + expanding shrink-0 right cluster don't overflow the row
            (they collided ~640px). The two swap exactly at lg — always one left anchor, never both. */}
                {headerOnly && (
                    <NavLink
                        to="/"
                        end
                        className="hidden shrink-0 items-center lg:flex"
                        aria-label={brand.name}
                    >
                        <BrandWordmark className="[&_img]:h-7" />
                    </NavLink>
                )}

                {/* Primary navigation — the three mega-menu triggers (Quick Access,
            Resources, Mega Menu). The full nav tree lives in the sidebar; the
            header only surfaces these showcases. */}
                {(config.showPrimaryNav || headerOnly) && <HeaderMegaNav />}

                <motion.div
                    variants={headerStagger}
                    initial="hidden"
                    animate="visible"
                    className="ml-auto flex shrink-0 items-center gap-1"
                >
                    {features.header.search && (
                        <motion.div variants={headerStaggerItem}>
                            <Button
                                variant="ghost"
                                onClick={() => {
                                    trackHeaderAction('open_search')
                                    onSearchClick()
                                }}
                                aria-label={t('header:search')}
                                className="h-10 gap-2 px-2.5"
                            >
                                <Search className="h-5 w-5" />
                                <kbd className="hidden rounded border border-border px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground lg:inline">
                                    ⌘K
                                </kbd>
                            </Button>
                        </motion.div>
                    )}

                    {features.header.designSystem && (
                        <motion.div variants={headerStaggerItem} className="hidden sm:block">
                            <DesignSystemMenu />
                        </motion.div>
                    )}

                    {features.header.apps && (
                        <motion.div variants={headerStaggerItem} className="hidden sm:block">
                            <AppsMenu />
                        </motion.div>
                    )}

                    {features.header.language && (
                        <motion.div variants={headerStaggerItem}>
                            <LanguageMenu />
                        </motion.div>
                    )}

                    {features.header.fullscreen && (
                        <motion.div variants={headerStaggerItem} className="hidden lg:block">
                            <Button
                                variant="ghost"
                                size="icon"
                                onClick={() => {
                                    trackHeaderAction(isFullscreen ? 'exit_fullscreen' : 'enter_fullscreen')
                                    toggleFullscreen()
                                }}
                                aria-label={
                                    isFullscreen ? t('header:exitFullscreen') : t('header:enterFullscreen')
                                }
                            >
                                {isFullscreen ? (
                                    <Minimize2 className="h-5 w-5" />
                                ) : (
                                    <Maximize2 className="h-5 w-5" />
                                )}
                            </Button>
                        </motion.div>
                    )}

                    {features.header.customizer && (
                        <motion.div variants={headerStaggerItem}>
                            <Button
                                variant="ghost"
                                size="icon"
                                onClick={() => {
                                    trackHeaderAction('open_customizer')
                                    onCustomizerClick()
                                }}
                                aria-label={t('header:layoutSettings')}
                            >
                                <Settings2 className="h-5 w-5" />
                            </Button>
                        </motion.div>
                    )}

                    {features.header.themeToggle && (
                        <motion.div variants={headerStaggerItem}>
                            <Button
                                variant="ghost"
                                size="icon"
                                onClick={() => {
                                    trackSettingsChange('theme', theme === 'dark' ? 'light' : 'dark')
                                    toggleTheme()
                                }}
                                aria-label={t('header:toggleTheme')}
                                className="overflow-hidden"
                            >
                                <AnimatePresence mode="wait" initial={false}>
                                    <motion.span
                                        key={theme}
                                        initial={{y: -12, opacity: 0, rotate: -45}}
                                        animate={{y: 0, opacity: 1, rotate: 0}}
                                        exit={{y: 12, opacity: 0, rotate: 45}}
                                        transition={{duration: DURATION.fast, ease: EASE_OUT}}
                                        className="flex"
                                    >
                                        {theme === 'dark' ? (
                                            <Sun className="h-5 w-5" />
                                        ) : (
                                            <Moon className="h-5 w-5" />
                                        )}
                                    </motion.span>
                                </AnimatePresence>
                            </Button>
                        </motion.div>
                    )}

                    {features.header.notifications && (
                        <motion.div variants={headerStaggerItem}>
                            <Button
                                variant="ghost"
                                size="icon"
                                onClick={() => {
                                    trackHeaderAction('open_notifications')
                                    onNotificationsClick()
                                }}
                                aria-label={t('header:notifications')}
                                className="relative"
                            >
                                <Bell className="h-5 w-5" />
                                {unreadCount > 0 && (
                                    <motion.span
                                        className="absolute -right-0.5 -top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-danger px-1 text-[10px] font-bold text-white ring-2 ring-surface"
                                        animate={{scale: [1, 1.15, 1]}}
                                        transition={{duration: 1.6, repeat: Infinity, ease: 'easeInOut'}}
                                    >
                                        {unreadCount > 9 ? '9+' : unreadCount}
                                    </motion.span>
                                )}
                            </Button>
                        </motion.div>
                    )}

                    {features.header.profile && (
                        <motion.div variants={headerStaggerItem}>
                            <ProfileMenu />
                        </motion.div>
                    )}
                </motion.div>
            </div>
        </motion.header>
    )
}
