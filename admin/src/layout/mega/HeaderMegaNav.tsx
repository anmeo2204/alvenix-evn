import {type ReactNode, useCallback, useEffect, useLayoutEffect, useRef, useState} from 'react'
import {AnimatePresence, motion} from 'motion/react'
import {NavLink} from 'react-router-dom'
import {ChevronDown, Home} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {DURATION, EASE_OUT, headerStagger, headerStaggerItem, spring} from '@/lib/motion'
import {trackNavigation} from '@/lib/analytics'
import {cn} from '@/lib/cn'
import {features} from '@/config/features'
import {FlyoutMenuPanel, MegaMenuPanel, MultilevelPanel, QuickAccessPanel} from './MegaPanels'

interface MenuDef {
    key: keyof typeof features.megaMenus
    labelKey: string
    render: (close: () => void) => ReactNode
    /** 'trigger' (default) anchors the panel under its trigger; 'start' pins it to
     *  the nav's left edge — better for the very wide Mega Menu panel. */
    align?: 'trigger' | 'start'
}

const ALL_MENUS: MenuDef[] = [
    {key: 'quick', labelKey: 'mmQuickAccess', render: (close) => <QuickAccessPanel close={close} />},
    {key: 'resources', labelKey: 'mmResources', render: (close) => <FlyoutMenuPanel close={close} />},
    {key: 'mega', labelKey: 'mmMegaMenu', align: 'start', render: (close) => <MegaMenuPanel close={close} />},
    {key: 'multilevel', labelKey: 'multilevel', render: (close) => <MultilevelPanel close={close} />},
]

// Only the mega menus enabled in features.ts (all in the demo; a generated starter may omit some).
const MENUS: MenuDef[] = ALL_MENUS.filter((m) => features.megaMenus[m.key])

/** Shared sliding highlight behind the hovered/active trigger. */
function Highlight({show}: {show: boolean}) {
    return show ? (
        <motion.span
            layoutId="mega-hl"
            className="absolute inset-0 rounded-lg bg-primary/10"
            transition={spring}
        />
    ) : null
}

/**
 * Header navigation modelled on the Motion mega-menu example: a single shared
 * dropdown that morphs size/position between items, a sliding highlight under
 * the hovered trigger, content crossfade and staggered reveals — opens on hover
 * (keyboard focus too). Desktop-only; lives outside the (removed) scrolling nav.
 */
export function HeaderMegaNav() {
    const {t} = useTranslation('nav')
    const [active, setActive] = useState<string | null>(null)
    const [hovered, setHovered] = useState<string | null>(null)
    const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
    // Anchor the shared panel under the active trigger (clamped to the viewport)
    // instead of always at the nav's left edge.
    const navRef = useRef<HTMLDivElement>(null)
    const triggerRefs = useRef<Record<string, HTMLButtonElement | null>>({})
    const panelRef = useRef<HTMLDivElement>(null)
    const [panelLeft, setPanelLeft] = useState(0)

    useLayoutEffect(() => {
        if (!active) return
        // Wide panels (Mega Menu) pin to the nav's left edge instead of the trigger.
        if (MENUS.find((m) => m.key === active)?.align === 'start') {
            setPanelLeft(0)
            return
        }
        const nav = navRef.current
        const trigger = triggerRefs.current[active]
        if (!nav || !trigger) return
        const navRect = nav.getBoundingClientRect()
        const panelW = panelRef.current?.offsetWidth ?? 0
        let left = trigger.getBoundingClientRect().left - navRect.left
        // Keep the panel within the viewport (8px gutter).
        const maxLeft = window.innerWidth - 8 - panelW - navRect.left
        if (left > maxLeft) left = maxLeft
        if (navRect.left + left < 8) left = 8 - navRect.left
        setPanelLeft(left)
    }, [active])

    const cancelClose = useCallback(() => clearTimeout(timer.current), [])
    const scheduleClose = useCallback(() => {
        clearTimeout(timer.current)
        timer.current = setTimeout(() => {
            setActive(null)
            setHovered(null)
        }, 140)
    }, [])
    const close = useCallback(() => {
        clearTimeout(timer.current)
        setActive(null)
        setHovered(null)
    }, [])

    function openMenu(key: string) {
        cancelClose()
        setHovered(key)
        setActive(key)
    }

    function hoverHome() {
        cancelClose()
        setHovered('home')
        setActive(null)
    }

    useEffect(() => {
        if (!active) return
        const onKey = (e: KeyboardEvent) => e.key === 'Escape' && close()
        document.addEventListener('keydown', onKey)
        return () => document.removeEventListener('keydown', onKey)
    }, [active, close])

    useEffect(() => () => clearTimeout(timer.current), [])

    const activeMenu = MENUS.find((m) => m.key === active)

    return (
        <motion.div
            ref={navRef}
            onMouseLeave={scheduleClose}
            className="relative hidden min-w-0 items-center lg:flex"
        >
            {/* Triggers row scrolls horizontally so the nav never hides on narrow
                widths; the dropdown panel below is a sibling of this row (not clipped). */}
            <motion.div
                variants={headerStagger}
                initial="hidden"
                animate="visible"
                className="flex min-w-0 items-center gap-1 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
            >
                {/* Home */}
                <motion.div variants={headerStaggerItem} className="shrink-0">
                    <NavLink
                        to="/"
                        end
                        onMouseEnter={hoverHome}
                        onFocus={hoverHome}
                        onClick={() => {
                            trackNavigation('header', t('nav:home'), '/')
                            close()
                        }}
                        className={({isActive}) =>
                            cn(
                                'relative flex shrink-0 items-center gap-1.5 rounded-lg px-3 py-1.5 text-sm font-medium transition-colors',
                                isActive || hovered === 'home'
                                    ? 'text-primary'
                                    : 'text-muted-foreground hover:text-foreground',
                            )
                        }
                    >
                        <Highlight show={hovered === 'home'} />
                        <Home className="relative z-10 h-4 w-4" />
                        <span className="relative z-10">{t('nav:home')}</span>
                    </NavLink>
                </motion.div>

                {/* Dropdown triggers */}
                {MENUS.map((m) => {
                    const isOpen = active === m.key
                    return (
                        <motion.div key={m.key} variants={headerStaggerItem} className="shrink-0">
                            <button
                                type="button"
                                ref={(el) => {
                                    triggerRefs.current[m.key] = el
                                }}
                                onMouseEnter={() => openMenu(m.key)}
                                onFocus={() => openMenu(m.key)}
                                onClick={() => (isOpen ? close() : openMenu(m.key))}
                                aria-haspopup="menu"
                                aria-expanded={isOpen}
                                className={cn(
                                    'relative flex shrink-0 items-center gap-1 rounded-lg px-3 py-1.5 text-sm font-medium transition-colors',
                                    isOpen || hovered === m.key
                                        ? 'text-primary'
                                        : 'text-muted-foreground hover:text-foreground',
                                )}
                            >
                                <Highlight show={hovered === m.key} />
                                <span className="relative z-10">{t(`nav:${m.labelKey}`)}</span>
                                <motion.span
                                    animate={{rotate: isOpen ? 180 : 0}}
                                    transition={spring}
                                    className="relative z-10 flex"
                                >
                                    <ChevronDown className="h-4 w-4" />
                                </motion.span>
                            </button>
                        </motion.div>
                    )
                })}
            </motion.div>

            {/* Shared morphing panel */}
            <AnimatePresence>
                {activeMenu && (
                    <motion.div
                        key="mega-panel"
                        initial={{opacity: 0, y: 6}}
                        animate={{opacity: 1, y: 0}}
                        exit={{opacity: 0, y: 6}}
                        transition={{duration: DURATION.fast, ease: 'easeOut'}}
                        onMouseEnter={cancelClose}
                        onMouseLeave={scheduleClose}
                        style={{left: panelLeft}}
                        className="absolute top-full z-50 mt-2"
                    >
                        <motion.div
                            ref={panelRef}
                            layout
                            // Fast tween (not a spring) so the size morph between a wide and a
                            // narrow panel finishes quickly — minimizes the brief text-scaling
                            // distortion that a slow layout animation causes.
                            transition={{layout: {duration: 0.2, ease: EASE_OUT}}}
                            className="w-max rounded-xl border border-border bg-surface p-5 shadow-2xl"
                        >
                            <motion.div
                                key={activeMenu.key}
                                initial={{opacity: 0}}
                                animate={{opacity: 1}}
                                transition={{duration: DURATION.fast}}
                            >
                                {activeMenu.render(close)}
                            </motion.div>
                        </motion.div>
                    </motion.div>
                )}
            </AnimatePresence>
        </motion.div>
    )
}
