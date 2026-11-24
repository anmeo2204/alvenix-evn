import {usePermissionMenu} from '@/features/identity/usePermissionMenu'
import {useEffect, useLayoutEffect, useRef, useState, type ReactNode} from 'react'
import {NavLink, useLocation} from 'react-router-dom'
import {AnimatePresence, motion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {ChevronDown, PanelLeftClose, PanelLeftOpen, Search, Star, X} from 'lucide-react'
import {BrandLockup, BrandMark} from '@/components/BrandLogo'
import {menu, type MenuItem} from '@/data/menu'
import {navBadges} from '@/data/navBadges'
import {Badge, Tooltip} from '@/components/ui'
import {AnimatedNumber, Collapse} from '@/components/motion'
import {useLayout} from '@/context/LayoutContext'
import {useTheme} from '@/hooks/useTheme'
import {useFavorites, toggleFavorite} from '@/hooks/useFavorites'
import {trackNavigation, trackSidebarAction} from '@/lib/analytics'
import {MegaMobileNav} from './mega/MegaMobileNav'
import {SidebarUserCard} from './SidebarUserCard'
import {brand} from '@/config/brand'
import {features} from '@/config/features'
import {DURATION, EASE_OUT, fade, slideInLeft, spring} from '@/lib/motion'
import {cn} from '@/lib/cn'

/** Every leaf item (has a `to`) flattened across all sections — for search + favorites lookup. */
function flattenLeaves(items: MenuItem[]): MenuItem[] {
    return items.flatMap((it) => (it.children ? flattenLeaves(it.children) : it.to ? [it] : []))
}

/** True if this item (or any descendant) routes to `pathname` — used to auto-open accordions. */
function itemContainsPath(item: MenuItem, pathname: string): boolean {
    if (item.to && item.to === pathname) return true
    return item.children?.some((c) => itemContainsPath(c, pathname)) ?? false
}

/** Every routed path in the menu tree. */
function collectPaths(items: MenuItem[], acc: string[]): void {
    for (const it of items) {
        if (it.to) acc.push(it.to)
        if (it.children) collectPaths(it.children, acc)
    }
}
const ALL_MENU_PATHS: string[] = []
menu.forEach((s) => collectPaths(s.items, ALL_MENU_PATHS))
/**
 * Paths that are a prefix-parent of another menu route (e.g. `/settings` sits above
 * `/settings/profile`). These must match **exactly** in the sidebar, or the parent lights up as
 * active on every child route.
 */
const EXACT_MATCH_PATHS = new Set(
    ALL_MENU_PATHS.filter((p) => ALL_MENU_PATHS.some((q) => q !== p && q.startsWith(`${p}/`))),
)

/** Total rows if every group were expanded (groups + all children, incl. action items). */
function countItems(items: MenuItem[]): number {
    return items.reduce((n, it) => n + 1 + (it.children ? countItems(it.children) : 0), 0)
}

const allLeaves = menu.flatMap((s) => flattenLeaves(s.items))
const leafByPath = new Map(allLeaves.filter((it) => it.to).map((it) => [it.to!, it]))

/** Route → icon, falling back to the leaf's top-level group icon (then section icon)
 *  so favorites (which are deep leaves without their own icon) still show an icon
 *  — especially in the minified rail. */
const iconByPath = new Map<string, MenuItem['icon']>()
for (const section of menu) {
    for (const group of section.items) {
        const assign = (it: MenuItem) => {
            if (it.to) iconByPath.set(it.to, it.icon ?? group.icon ?? section.icon)
            it.children?.forEach(assign)
        }
        assign(group)
    }
}

/** A favorite leaf with a guaranteed icon (its own, else its group's). */
function favWithIcon(p: string): MenuItem | null {
    const it = leafByPath.get(p)
    return it ? {...it, icon: it.icon ?? iconByPath.get(p)} : null
}

/** Wrap the matched substring of a label in a highlight mark (for search results). */
function highlight(label: string, q?: string): ReactNode {
    if (!q) return label
    const idx = label.toLowerCase().indexOf(q)
    if (idx === -1) return label
    return (
        <>
            {label.slice(0, idx)}
            <mark className="rounded bg-primary/20 text-foreground">{label.slice(idx, idx + q.length)}</mark>
            {label.slice(idx + q.length)}
        </>
    )
}

function NavItem({
    item,
    scope,
    index = 0,
    query,
    onNavigate,
    controlledOpen,
    onToggle,
    defaultOpen,
}: {
    item: MenuItem
    scope: string
    index?: number
    query?: string
    onNavigate?: () => void
    controlledOpen?: boolean
    onToggle?: () => void
    defaultOpen?: boolean
}) {
    const {pathname} = useLocation()
    // Auto-open the accordion when the current route lives inside it.
    const containsActive = itemContainsPath(item, pathname)
    const [localOpen, setLocalOpen] = useState(containsActive || !!defaultOpen)
    const {t} = useTranslation(['nav'])
    const {isFavorite} = useFavorites()
    const {update} = useLayout()
    // Controlled (single-open accordion) when a parent NavList drives it; else local.
    const isControlled = onToggle !== undefined
    const open = isControlled ? !!controlledOpen : localOpen
    const toggle = isControlled ? onToggle : () => setLocalOpen((o) => !o)
    useEffect(() => {
        if (containsActive && !isControlled) setLocalOpen(true)
    }, [containsActive, isControlled])

    // Reveal the active leaf in the nav scroll area — but only if it's actually off-screen, and with
    // the minimum scroll needed (`block: 'nearest'`). This is deliberately NOT 'center': centering
    // moved the item on *every* navigation (a visible clicked item would jump to the middle — the
    // desktop layout shift), and on mobile it over-scrolled. 'nearest' leaves an already-visible item
    // put (no shift) and just nudges an off-screen one into view.
    //   On the item's first run (page load / each time the mobile drawer re-mounts) the active group's
    // `Collapse` renders open *without* animation (`AnimatePresence initial={false}`), so positions
    // are already final — scroll synchronously in `useLayoutEffect`, before paint, so it opens
    // already-positioned with no post-open jump. For later route changes the parent accordion animates
    // open, so the final position isn't known yet — defer until the expand finishes.
    const liRef = useRef<HTMLLIElement>(null)
    const isActiveRoute = !!item.to && item.to === pathname
    const firstRun = useRef(true)
    useLayoutEffect(() => {
        const wasFirst = firstRun.current
        firstRun.current = false
        if (!isActiveRoute) return
        if (wasFirst) {
            liRef.current?.scrollIntoView({block: 'nearest', behavior: 'auto'})
            return
        }
        const id = setTimeout(() => liRef.current?.scrollIntoView({block: 'nearest', behavior: 'auto'}), 300)
        return () => clearTimeout(id)
    }, [isActiveRoute])

    // Subtle staggered slide-in on mount (and on dual-sidebar section switch).
    const entrance = {
        initial: {opacity: 0, x: -6},
        animate: {opacity: 1, x: 0},
        transition: {duration: DURATION.base, ease: EASE_OUT, delay: index * 0.04},
    }

    if (item.children) {
        return (
            <motion.li {...entrance}>
                <button
                    onClick={toggle}
                    className="nav-link-row flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-medium text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground"
                >
                    {item.icon && <item.icon className="h-[18px] w-[18px] shrink-0" />}
                    <span className="nav-label flex-1 text-left">{t(`nav:${item.key}`)}</span>
                    <motion.span className="nav-label" animate={{rotate: open ? 180 : 0}} transition={spring}>
                        <ChevronDown className="h-4 w-4" />
                    </motion.span>
                </button>
                <Collapse open={open}>
                    {/* Render children through NavList so nested subgroups get their own single-open
              accordion (opening one closes its siblings) — same behaviour at every depth. */}
                    <div className="mt-1 pl-5">
                        <NavList items={item.children} scope={scope} onClose={onNavigate} query={query} />
                    </div>
                </Collapse>
            </motion.li>
        )
    }

    // Layout-config shortcut (Page Layouts) — applies config live instead of navigating.
    if (item.action) {
        return (
            <motion.li {...entrance}>
                <button
                    onClick={() => {
                        trackSidebarAction('layout_shortcut', item.key)
                        update(item.action!)
                        onNavigate?.()
                    }}
                    className="nav-link-row flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-medium text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground"
                >
                    {item.icon && <item.icon className="h-[18px] w-[18px] shrink-0" />}
                    <span className="nav-label flex-1 text-left">
                        {highlight(t(`nav:${item.key}`), query)}
                    </span>
                </button>
            </motion.li>
        )
    }

    const fav = item.to ? isFavorite(item.to) : false
    const count = item.to ? navBadges[item.to] : undefined

    return (
        <motion.li ref={liRef} {...entrance} className="group/navrow relative">
            <NavLink
                to={item.to ?? '#'}
                end={item.to === '/' || (!!item.to && EXACT_MATCH_PATHS.has(item.to))}
                onClick={() => {
                    trackNavigation(
                        scope.includes('fav') ? 'favorites' : 'sidebar',
                        t(`nav:${item.key}`),
                        item.to ?? '#',
                    )
                    onNavigate?.()
                }}
                className={({isActive}) =>
                    cn(
                        'nav-link-row relative flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm font-medium transition-colors',
                        // Background fill on hover (matches the dual-sidebar rail); skip when
                        // active so it doesn't blend with the active pill.
                        !isActive && 'hover:bg-surface-muted',
                    )
                }
            >
                {({isActive}) => (
                    <>
                        {isActive && (
                            <motion.span
                                layoutId={`${scope}-active-pill`}
                                transition={spring}
                                className="absolute inset-0 rounded-lg bg-primary/10"
                            />
                        )}
                        <span
                            className={cn(
                                'nav-link-content relative z-10 flex min-w-0 flex-1 items-center gap-3 transition-colors',
                                // Reserve the absolutely-positioned star's footprint only when it shows
                                // (hover / favorited), so the label truncates before sliding under it.
                                'group-hover/navrow:pr-6',
                                fav && 'pr-6',
                                isActive ? 'text-primary' : 'text-muted-foreground hover:text-foreground',
                            )}
                        >
                            {item.icon && <item.icon className="h-[18px] w-[18px] shrink-0" />}
                            <span className="nav-label min-w-0 flex-1 truncate">
                                {highlight(t(`nav:${item.key}`), query)}
                            </span>
                            {/* Badges fade out on hover (and when favorited) so the star can take their slot. */}
                            <span
                                className={cn(
                                    'nav-badges flex items-center gap-1 transition-opacity group-hover/navrow:opacity-0',
                                    fav && 'opacity-0',
                                )}
                            >
                                {count !== undefined && (
                                    <Badge tone="neutral" className="nav-badge tabular-nums">
                                        <AnimatedNumber value={count} animateOnChange />
                                    </Badge>
                                )}
                                {item.badgeKey && (
                                    <Badge tone="primary" className="nav-badge">
                                        {t(`nav:${item.badgeKey}`)}
                                    </Badge>
                                )}
                            </span>
                        </span>
                    </>
                )}
            </NavLink>
            {/* Pin/unpin star — sibling of the NavLink (never nested in the anchor). */}
            {item.to && (
                <button
                    type="button"
                    onClick={(e) => {
                        e.preventDefault()
                        e.stopPropagation()
                        trackSidebarAction(fav ? 'favorite_remove' : 'favorite_add', item.to!)
                        toggleFavorite(item.to!)
                    }}
                    aria-label={t('nav:toggleFavorite')}
                    aria-pressed={fav}
                    className={cn(
                        'nav-fav absolute right-2 top-1/2 z-20 -translate-y-1/2 rounded-md p-1 opacity-0 transition focus-visible:opacity-100 group-hover/navrow:opacity-100',
                        fav
                            ? 'text-warning opacity-100 hover:text-warning'
                            : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground',
                    )}
                >
                    <Star className={cn('h-3.5 w-3.5', fav && 'fill-current')} />
                </button>
            )}
        </motion.li>
    )
}

/**
 * Renders a list of top-level nav items. `expandAll` opens every group (used by
 * the dual secondary when the content is short enough to fit without scrolling);
 * otherwise, when `config.accordionMenu` is on, the groups behave as a
 * single-open accordion (opening one closes the others).
 */
function NavList({
    items,
    scope,
    onClose,
    query,
    expandAll,
    openFirst,
}: {
    items: MenuItem[]
    scope: string
    onClose?: () => void
    query?: string
    expandAll?: boolean
    openFirst?: boolean
}) {
    const {config} = useLayout()
    const {pathname} = useLocation()
    const single = config.accordionMenu && !expandAll
    const activeKey = items.find((it) => itemContainsPath(it, pathname))?.key ?? null
    // `openFirst` (dual secondary): fall back to the first group so a lone panel is
    // never fully collapsed. The default sidebar leaves non-active sections closed.
    const firstGroupKey = openFirst ? (items.find((it) => it.children?.length)?.key ?? null) : null
    const [openKey, setOpenKey] = useState<string | null>(single ? (activeKey ?? firstGroupKey) : null)
    useEffect(() => {
        if (!single) return
        // Dual secondary (`openFirst`): keep the current group if still valid, else
        // active-or-first. Default sidebar: strictly follow the active group, so
        // switching sections collapses the rest (manual opens persist until nav).
        setOpenKey((k) =>
            openFirst
                ? k && items.some((it) => it.key === k)
                    ? k
                    : (activeKey ?? firstGroupKey)
                : activeKey,
        )
    }, [single, activeKey, firstGroupKey, items, openFirst])

    return (
        <ul className="space-y-1">
            {items.map((item, idx) => (
                <NavItem
                    key={item.key}
                    item={item}
                    scope={scope}
                    index={idx}
                    query={query}
                    onNavigate={onClose}
                    defaultOpen={expandAll}
                    controlledOpen={single ? openKey === item.key : undefined}
                    onToggle={
                        single ? () => setOpenKey((k) => (k === item.key ? null : item.key)) : undefined
                    }
                />
            ))}
        </ul>
    )
}

/** Sidebar search box — live-filters the whole nav tree. Carries `nav-label` so
 *  it hides in the collapsed minified rail (shows again on hover-expand). */
function SidebarSearch({value, onChange}: {value: string; onChange: (v: string) => void}) {
    const {t} = useTranslation(['nav'])
    return (
        <div className="nav-label nav-search px-3 pt-3">
            {/* Inner relative wrapper sized to the input, so the icon centers on the
              input (not on the padded outer box). */}
            <div className="relative">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <input
                    type="search"
                    name="sidebar-search"
                    value={value}
                    onChange={(e) => onChange(e.target.value)}
                    placeholder={t('nav:searchPlaceholder')}
                    aria-label={t('nav:searchPlaceholder')}
                    className="h-9 w-full rounded-lg border border-border bg-surface-muted pl-9 pr-8 text-sm text-foreground placeholder:text-muted-foreground focus:border-primary focus:outline-none focus:ring-2 focus:ring-ring"
                />
                {value && (
                    <button
                        onClick={() => onChange('')}
                        aria-label={t('nav:clearSearch')}
                        className="absolute right-2 top-1/2 -translate-y-1/2 rounded p-0.5 text-muted-foreground hover:text-foreground"
                    >
                        <X className="h-3.5 w-3.5" />
                    </button>
                )}
            </div>
        </div>
    )
}

/** Shared search-results / sectioned-tree body for the standard + dual sidebars. */
function NavBody({scope, query, onClose}: {scope: string; query: string; onClose?: () => void}) {
    const menu = usePermissionMenu()
    const allLeaves = menu.flatMap((s) => flattenLeaves(s.items))
    const {t} = useTranslation(['nav'])
    const {favorites} = useFavorites()
    const q = query.trim().toLowerCase()

    const results = q ? allLeaves.filter((it) => t(`nav:${it.key}`).toLowerCase().includes(q)) : []
    const favItems = favorites
        .filter((path) => allLeaves.some((item) => item.to === path))
        .map(favWithIcon)
        .filter(Boolean) as MenuItem[]

    if (q) {
        return results.length ? (
            <ul className="space-y-1">
                {results.map((item, idx) => (
                    <NavItem
                        key={item.key}
                        item={item}
                        scope={scope}
                        index={idx}
                        query={q}
                        onNavigate={onClose}
                    />
                ))}
            </ul>
        ) : (
            <p className="px-3 py-8 text-center text-sm text-muted-foreground">{t('nav:noResults')}</p>
        )
    }

    return (
        <>
            {features.sidebar.favorites && favItems.length > 0 && (
                <div className="pt-2">
                    <p className="nav-heading px-3 pb-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground/70">
                        {t('nav:favorites')}
                    </p>
                    <div
                        className="nav-section-dots hidden items-center justify-center pb-2"
                        aria-hidden="true"
                    >
                        <span className="h-1.5 w-1.5 rounded-full bg-muted-foreground/30" />
                    </div>
                    <ul className="space-y-1">
                        {favItems.map((item, idx) => (
                            <NavItem
                                key={`fav-${item.key}`}
                                item={item}
                                scope={`${scope}-fav`}
                                index={idx}
                                onNavigate={onClose}
                            />
                        ))}
                    </ul>
                </div>
            )}
            {menu.map((section, i) => (
                <div key={i}>
                    {(i > 0 || favItems.length > 0) && (
                        <>
                            <p className="nav-heading px-3 pb-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground/70">
                                {t(`nav:${section.key}`)}
                            </p>
                            <div
                                className="nav-section-dots hidden items-center justify-center pb-2"
                                aria-hidden="true"
                            >
                                <span className="h-1.5 w-1.5 rounded-full bg-muted-foreground/30" />
                            </div>
                        </>
                    )}
                    <NavList items={section.items} scope={scope} onClose={onClose} />
                </div>
            ))}

            {/* Header showcase menus collapse here on mobile (the bar is desktop-only). */}
            {scope === 'mobile' &&
                (features.megaMenus.quick ||
                    features.megaMenus.resources ||
                    features.megaMenus.mega ||
                    features.megaMenus.multilevel) && <MegaMobileNav onNavigate={onClose} />}
        </>
    )
}

function SidebarContent({scope, onClose}: {scope: string; onClose?: () => void}) {
    const {t} = useTranslation(['nav'])
    const [query, setQuery] = useState('')
    return (
        <>
            <div className="sidebar-brand flex h-16 items-center justify-between gap-2 px-6">
                <a href="/" className="flex min-w-0 items-center" aria-label={brand.name}>
                    <BrandLockup />
                </a>
                {onClose && (
                    <button
                        onClick={onClose}
                        className="rounded-lg p-1.5 text-muted-foreground hover:bg-surface-muted lg:hidden"
                    >
                        <X className="h-5 w-5" />
                    </button>
                )}
            </div>

            {features.sidebar.search && <SidebarSearch value={query} onChange={setQuery} />}

            <nav
                className="custom-scroll flex-1 space-y-6 overflow-y-auto px-3 pb-6 pt-3"
                aria-label={t('nav:main')}
            >
                <NavBody scope={scope} query={query} onClose={onClose} />
            </nav>

            {features.sidebar.userCard && <SidebarUserCard />}
        </>
    )
}

/** Index of the menu section that contains the given path (defaults to 0). */
function sectionForPath(pathname: string, menu: import('@/data/menu').MenuSection[]): number {
    const idx = menu.findIndex((s) =>
        s.items.some((it) => it.to === pathname || it.children?.some((c) => c.to === pathname)),
    )
    return idx === -1 ? 0 : idx
}

/** Desktop dual layout: icon rail (Favorites + sections, tooltips) + secondary panel. */
function DualSidebar({secOpen, setSecOpen}: {secOpen: boolean; setSecOpen: (v: boolean) => void}) {
    const {t} = useTranslation(['nav'])
    const {pathname} = useLocation()
    const menu = usePermissionMenu()
    const allLeaves = menu.flatMap((s) => flattenLeaves(s.items))
    const routeSection = sectionForPath(pathname, menu)
    // The active rail item: a menu-section index, or the special 'fav' (Favorites) menu.
    const [active, setActive] = useState<number | 'fav'>(routeSection)
    // Follow the route, but let a rail click override the visible section.
    useEffect(() => setActive(routeSection), [routeSection])
    const {favorites} = useFavorites()
    const favItems = favorites
        .filter((path) => allLeaves.some((item) => item.to === path))
        .map(favWithIcon)
        .filter(Boolean) as MenuItem[]
    const showingFav = active === 'fav'
    const section = typeof active === 'number' ? menu[active] : null
    // Short sections (groups + their items) fit without scrolling → expand all
    // dropdowns; longer ones fall back to the accordion behavior.
    const expandAll = !!section && countItems(section.items) <= 16

    function railClass(isActive: boolean) {
        return cn(
            'flex h-10 w-10 items-center justify-center rounded-lg transition-colors',
            isActive && secOpen
                ? 'bg-primary/10 text-primary'
                : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground',
        )
    }

    return (
        <>
            <div className="app-rail">
                <a href="/" className="flex h-16 items-center justify-center" aria-label={brand.name}>
                    <BrandMark />
                </a>
                <nav className="flex flex-1 flex-col items-center gap-1 py-2">
                    {/* Favorites — its own menu, first in the rail. */}
                    {features.sidebar.favorites && (
                        <Tooltip label={t('nav:favorites')}>
                            <button
                                onClick={() => {
                                    setActive('fav')
                                    if (!secOpen) setSecOpen(true)
                                }}
                                aria-label={t('nav:favorites')}
                                aria-current={showingFav ? 'true' : undefined}
                                className={railClass(showingFav)}
                            >
                                <Star className={cn('h-5 w-5', showingFav && 'fill-current')} />
                            </button>
                        </Tooltip>
                    )}

                    {menu.map((s, i) => (
                        <Tooltip key={s.key} label={t(`nav:${s.key}`)}>
                            <button
                                // Clicking a rail icon selects its section and re-opens the panel if hidden.
                                onClick={() => {
                                    setActive(i)
                                    if (!secOpen) setSecOpen(true)
                                }}
                                aria-label={t(`nav:${s.key}`)}
                                aria-current={i === active ? 'true' : undefined}
                                className={railClass(i === active)}
                            >
                                <s.icon className="h-5 w-5" />
                            </button>
                        </Tooltip>
                    ))}
                </nav>

                {/* Single hide/show toggle at the bottom of the rail (both states). */}
                <div className="flex justify-center pb-3">
                    <Tooltip label={secOpen ? t('nav:hidePanel') : t('nav:showPanel')}>
                        <motion.button
                            type="button"
                            whileTap={{scale: 0.9}}
                            onClick={() => setSecOpen(!secOpen)}
                            aria-label={secOpen ? t('nav:hidePanel') : t('nav:showPanel')}
                            className="flex h-10 w-10 items-center justify-center overflow-hidden rounded-lg text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground"
                        >
                            <AnimatePresence mode="wait" initial={false}>
                                <motion.span
                                    key={secOpen ? 'close' : 'open'}
                                    initial={{rotate: -90, opacity: 0}}
                                    animate={{rotate: 0, opacity: 1}}
                                    exit={{rotate: 90, opacity: 0}}
                                    transition={spring}
                                >
                                    {secOpen ? (
                                        <PanelLeftClose className="h-5 w-5" />
                                    ) : (
                                        <PanelLeftOpen className="h-5 w-5" />
                                    )}
                                </motion.span>
                            </AnimatePresence>
                        </motion.button>
                    </Tooltip>
                </div>
            </div>

            {secOpen && (
                <div className="app-secondary">
                    <div className="flex h-16 items-center px-5">
                        <span className="text-base font-semibold tracking-tight text-foreground">
                            {showingFav ? t('nav:favorites') : t(`nav:${section!.key}`)}
                        </span>
                    </div>
                    <nav className="custom-scroll flex-1 overflow-y-auto px-3 pb-6 pt-1">
                        {showingFav ? (
                            favItems.length > 0 ? (
                                <ul className="space-y-1">
                                    {favItems.map((item, idx) => (
                                        <NavItem
                                            key={`fav-${item.key}`}
                                            item={item}
                                            scope="dual-fav"
                                            index={idx}
                                        />
                                    ))}
                                </ul>
                            ) : (
                                <div className="flex flex-col items-center gap-3 px-4 py-10 text-center">
                                    <svg viewBox="0 0 96 96" className="h-20 w-20" fill="none" aria-hidden>
                                        <rect
                                            x="6"
                                            y="6"
                                            width="84"
                                            height="84"
                                            rx="16"
                                            className="stroke-border"
                                            strokeWidth="2"
                                            strokeDasharray="6 7"
                                        />
                                        <path
                                            d="M48 30l5.4 11 12.1 1.8-8.8 8.5 2.1 12-10.8-5.7-10.8 5.7 2.1-12-8.8-8.5 12.1-1.8z"
                                            className="fill-primary/10 stroke-primary"
                                            strokeWidth="2.5"
                                            strokeLinejoin="round"
                                        />
                                        <circle cx="78" cy="26" r="2.5" className="fill-primary/40" />
                                        <circle cx="20" cy="64" r="2" className="fill-primary/30" />
                                    </svg>
                                    <p className="text-sm font-medium text-foreground">
                                        {t('nav:noFavorites')}
                                    </p>
                                    <p className="max-w-[12rem] whitespace-normal text-xs leading-snug text-muted-foreground">
                                        {t('nav:noFavoritesHint')}
                                    </p>
                                </div>
                            )
                        ) : (
                            <NavList items={section!.items} scope="dual" expandAll={expandAll} openFirst />
                        )}
                    </nav>
                    {features.sidebar.userCard && <SidebarUserCard />}
                </div>
            )}
        </>
    )
}

interface SidebarProps {
    open: boolean
    onClose: () => void
}

export function Sidebar({open, onClose}: SidebarProps) {
    const {t} = useTranslation('header')
    const {config} = useLayout()
    const {theme} = useTheme()
    const [secOpen, setSecOpen] = useState(true)
    // Dark sidebar on a light page: re-scope the base `.dark` tokens to the
    // sidebar subtree (no override needed when the whole app is already dark).
    // `sidebar-oled` upgrades that to pure-black neutrals.
    const darkSide = config.darkSidebar && theme !== 'dark'
    const sidebarClass = cn(darkSide && 'dark', darkSide && config.oledSidebar && 'sidebar-oled')
    return (
        <>
            {/* Desktop: dual (rail + secondary) or the standard inner panel */}
            <aside
                className={cn('app-sidebar', sidebarClass)}
                data-rail-only={config.dualSidebar && !secOpen ? 'true' : undefined}
            >
                <div className="app-sidebar__inner">
                    {config.dualSidebar ? (
                        <DualSidebar secOpen={secOpen} setSecOpen={setSecOpen} />
                    ) : (
                        <SidebarContent scope="desktop" />
                    )}
                </div>
            </aside>

            {/* Mobile: animated drawer */}
            <AnimatePresence>
                {open && (
                    <div className="lg:hidden">
                        <motion.div
                            variants={fade}
                            initial="hidden"
                            animate="visible"
                            exit="exit"
                            onClick={onClose}
                            className="fixed inset-0 z-40 bg-black/40"
                            aria-hidden
                        />
                        <motion.aside
                            role="dialog"
                            aria-label={t('header:openMenu')}
                            variants={slideInLeft}
                            initial="hidden"
                            animate="visible"
                            exit="exit"
                            className={cn(
                                'fixed inset-y-0 left-0 z-50 flex w-64 flex-col border-r border-border bg-surface',
                                sidebarClass,
                            )}
                        >
                            <SidebarContent scope="mobile" onClose={onClose} />
                        </motion.aside>
                    </div>
                )}
            </AnimatePresence>
        </>
    )
}
