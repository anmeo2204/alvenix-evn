import {usePermissionMenu} from '@/features/identity/usePermissionMenu'
import {useState} from 'react'
import {AnimatePresence, motion} from 'motion/react'
import {Link} from 'react-router-dom'
import {ArrowRight, ChevronRight} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {Badge} from '@/components/ui'
import {DURATION, EASE_OUT} from '@/lib/motion'
import {trackNavigation} from '@/lib/analytics'
import {cn} from '@/lib/cn'
import {type MenuItem} from '@/data/menu'
import {
    type Accent,
    type MegaLink,
    megaFooterLinks,
    megaTabs,
    quickAccess,
    quickAccessFooter,
    resourcesMenu,
} from '@/data/megaMenu'

/** Accent → literal token classes (kept literal so Tailwind emits them). */
const accentTile: Record<Accent, string> = {
    primary: 'bg-primary/10 text-primary',
    success: 'bg-success/10 text-success',
    warning: 'bg-warning/10 text-warning',
    danger: 'bg-danger/10 text-danger',
    info: 'bg-info/10 text-info',
}

/** A colored icon-card row. `compact` halves the padding (Resources list). */
function AccentCard({item, close, compact}: {item: MegaLink; close: () => void; compact?: boolean}) {
    const {t} = useTranslation('nav')
    const accent = item.accent ?? 'primary'
    return (
        <Link
            to={item.to}
            onClick={() => {
                trackNavigation('megamenu', t(`nav:${item.labelKey}`), item.to)
                close()
            }}
            role="menuitem"
            className={cn(
                'group flex items-center gap-3 rounded-xl border border-transparent transition-colors hover:bg-surface-muted',
                compact ? 'p-1.5' : 'p-3',
            )}
        >
            {item.icon && (
                <span
                    className={cn(
                        'flex h-10 w-10 shrink-0 items-center justify-center rounded-lg',
                        accentTile[accent],
                    )}
                >
                    <item.icon className="h-5 w-5" />
                </span>
            )}
            <span className="flex min-w-0 flex-col">
                <span className="flex items-center gap-1.5 text-sm font-semibold text-foreground">
                    {t(`nav:${item.labelKey}`)}
                    {item.badgeKey && <Badge tone="primary">{t(`nav:${item.badgeKey}`)}</Badge>}
                    <ChevronRight className="h-3.5 w-3.5 -translate-x-1 text-muted-foreground opacity-0 transition-all group-hover:translate-x-0 group-hover:opacity-100" />
                </span>
                {item.descKey && (
                    <span className="truncate text-xs text-muted-foreground">{t(`nav:${item.descKey}`)}</span>
                )}
            </span>
        </Link>
    )
}

/** A compact icon card used in the mega menu's right-pane grid. */
function GridCard({item, close}: {item: MegaLink; close: () => void}) {
    const {t} = useTranslation('nav')
    return (
        <Link
            to={item.to}
            onClick={() => {
                trackNavigation('megamenu', t(`nav:${item.labelKey}`), item.to)
                close()
            }}
            role="menuitem"
            className="group flex h-full items-center gap-2.5 rounded-lg border border-border p-3 transition-colors hover:border-primary/40 hover:bg-surface-muted"
        >
            {item.icon && (
                <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-surface-muted text-muted-foreground transition-colors group-hover:bg-primary/10 group-hover:text-primary">
                    <item.icon className="h-4 w-4" />
                </span>
            )}
            <span className="flex min-w-0 flex-col">
                <span className="truncate text-sm font-medium text-foreground">
                    {t(`nav:${item.labelKey}`)}
                </span>
                {item.descKey && (
                    <span className="line-clamp-2 text-xs text-muted-foreground">
                        {t(`nav:${item.descKey}`)}
                    </span>
                )}
            </span>
            <ChevronRight className="ml-auto h-4 w-4 shrink-0 -translate-x-1 text-muted-foreground opacity-0 transition-all group-hover:translate-x-0 group-hover:opacity-100" />
        </Link>
    )
}

/* ── Variant A — Quick Access ─────────────────────────────────────────────── */
export function QuickAccessPanel({close}: {close: () => void}) {
    const {t} = useTranslation('nav')
    return (
        <div className="w-[600px]">
            <div className="pb-3">
                <h5 className="text-sm font-semibold text-foreground">{t('nav:mmQuickAccess')}</h5>
                <p className="mt-1 text-xs text-muted-foreground">{t('nav:mmQuickAccessDesc')}</p>
            </div>
            <div className="grid grid-cols-2 gap-2">
                {quickAccess.map((item, i) => (
                    <motion.div
                        key={item.key}
                        initial={{opacity: 0, y: 6}}
                        animate={{opacity: 1, y: 0}}
                        transition={{duration: DURATION.fast, ease: EASE_OUT, delay: 0.04 + i * 0.03}}
                    >
                        <AccentCard item={item} close={close} compact />
                    </motion.div>
                ))}
            </div>
            <div className="mt-3 flex items-center justify-between gap-3 rounded-xl border border-border bg-surface-muted px-4 py-3">
                <div className="flex min-w-0 flex-col">
                    <span className="text-sm font-semibold text-foreground">{t('nav:mmQaFooterTitle')}</span>
                    <span className="truncate text-xs text-muted-foreground">{t('nav:mmQaFooterDesc')}</span>
                </div>
                <Link
                    to={quickAccessFooter.to}
                    onClick={close}
                    className="inline-flex shrink-0 items-center gap-1 rounded-lg bg-primary px-3 py-1.5 text-sm font-medium text-primary-foreground"
                >
                    {t('nav:mmQaFooterCta')}
                </Link>
            </div>
        </div>
    )
}

/* ── Variant B — multi-level flyout (right items as compact cards) ─────────── */
export function FlyoutMenuPanel({close}: {close: () => void}) {
    const {t} = useTranslation('nav')
    const [activeKey, setActiveKey] = useState(resourcesMenu[0].key)
    const active = resourcesMenu.find((c) => c.key === activeKey) ?? resourcesMenu[0]

    return (
        <div className="flex gap-3">
            <ul className="w-44 shrink-0 border-r border-border pr-3">
                {resourcesMenu.map((cat) => {
                    const isActive = cat.key === activeKey
                    return (
                        <li key={cat.key} role="none">
                            <button
                                role="menuitem"
                                onMouseEnter={() => setActiveKey(cat.key)}
                                onFocus={() => setActiveKey(cat.key)}
                                onClick={() => setActiveKey(cat.key)}
                                aria-current={isActive}
                                className={cn(
                                    'flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm transition-colors',
                                    isActive
                                        ? 'bg-primary/10 font-medium text-primary'
                                        : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground',
                                )}
                            >
                                <cat.icon className="h-4 w-4 shrink-0" />
                                <span className="flex-1">{t(`nav:${cat.labelKey}`)}</span>
                                <ChevronRight className="h-4 w-4 shrink-0 opacity-60" />
                            </button>
                        </li>
                    )
                })}
            </ul>

            <div className="min-h-56 w-80">
                <AnimatePresence mode="wait">
                    <motion.div
                        key={active.key}
                        initial={{opacity: 0, x: 8}}
                        animate={{opacity: 1, x: 0}}
                        exit={{opacity: 0, x: -8}}
                        transition={{duration: DURATION.fast, ease: EASE_OUT}}
                        className="flex flex-col gap-0.5"
                    >
                        {active.items.map((item, i) => (
                            <motion.div
                                key={item.key}
                                initial={{opacity: 0, x: 6}}
                                animate={{opacity: 1, x: 0}}
                                transition={{duration: DURATION.fast, ease: EASE_OUT, delay: 0.04 + i * 0.03}}
                            >
                                <AccentCard item={item} close={close} compact />
                            </motion.div>
                        ))}
                    </motion.div>
                </AnimatePresence>
            </div>
        </div>
    )
}

/* ── Variant C — tabbed Mega Menu ─────────────────────────────────────────── */
export function MegaMenuPanel({close}: {close: () => void}) {
    const {t} = useTranslation('nav')
    const [activeKey, setActiveKey] = useState(megaTabs[0].key)
    const active = megaTabs.find((tab) => tab.key === activeKey) ?? megaTabs[0]

    return (
        <div className="flex w-[min(64rem,calc(100vw-var(--sidebar-width,0px)-5rem))] gap-4">
            {/* Left — tab cards + footer links */}
            <div className="flex w-64 shrink-0 flex-col border-r border-border pr-3">
                <div className="px-1 pb-3">
                    <h5 className="text-sm font-semibold text-foreground">{t('nav:mmMegaMenu')}</h5>
                    <p className="mt-1 text-xs text-muted-foreground">{t('nav:mmMegaMenuDesc')}</p>
                </div>
                <div className="flex flex-1 flex-col gap-1.5">
                    {megaTabs.map((tab) => {
                        const isActive = tab.key === activeKey
                        const Icon = tab.icon
                        return (
                            <button
                                key={tab.key}
                                type="button"
                                onMouseEnter={() => setActiveKey(tab.key)}
                                onFocus={() => setActiveKey(tab.key)}
                                onClick={() => setActiveKey(tab.key)}
                                aria-current={isActive}
                                className={cn(
                                    'group flex items-center gap-3 rounded-xl border p-3 text-left transition-colors',
                                    isActive
                                        ? 'border-border bg-surface-muted'
                                        : 'border-transparent hover:bg-surface-muted',
                                )}
                            >
                                <span
                                    className={cn(
                                        'flex h-10 w-10 shrink-0 items-center justify-center rounded-lg',
                                        accentTile[tab.accent],
                                    )}
                                >
                                    <Icon className="h-5 w-5" />
                                </span>
                                <span className="flex min-w-0 flex-col">
                                    <span className="text-sm font-semibold text-foreground">
                                        {t(`nav:${tab.labelKey}`)}
                                    </span>
                                    <span className="text-xs text-muted-foreground">
                                        {t(`nav:${tab.descKey}`)}
                                    </span>
                                </span>
                            </button>
                        )
                    })}
                </div>
                <div className="mt-3 flex items-center gap-4 px-1 pt-3 text-xs text-muted-foreground">
                    {megaFooterLinks.map((l) => (
                        <Link
                            key={l.key}
                            to={l.to}
                            onClick={close}
                            className="transition-colors hover:text-foreground"
                        >
                            {t(`nav:${l.labelKey}`)}
                        </Link>
                    ))}
                </div>
            </div>

            {/* Right — active tab content (crossfade + staggered card reveal) */}
            <div className="min-w-0 flex-1 px-1">
                <AnimatePresence mode="wait">
                    <motion.div
                        key={active.key}
                        initial={{opacity: 0, y: 6}}
                        animate={{opacity: 1, y: 0}}
                        exit={{opacity: 0, y: -6}}
                        transition={{duration: DURATION.fast, ease: EASE_OUT}}
                    >
                        <h5 className="text-sm font-semibold text-foreground">
                            {t(`nav:${active.headingKey}`)}
                        </h5>
                        <p className="mb-4 mt-1 text-xs text-muted-foreground">
                            {t(`nav:${active.headingDescKey}`)}
                        </p>
                        <div className="grid grid-cols-3 gap-3">
                            {active.items.map((item, i) => (
                                <motion.div
                                    key={item.key}
                                    initial={{opacity: 0, y: 6}}
                                    animate={{opacity: 1, y: 0}}
                                    transition={{
                                        duration: DURATION.fast,
                                        ease: EASE_OUT,
                                        delay: 0.04 + i * 0.03,
                                    }}
                                >
                                    <GridCard item={item} close={close} />
                                </motion.div>
                            ))}
                        </div>
                        <Link
                            to="#"
                            onClick={close}
                            className="mt-4 inline-flex items-center gap-1.5 text-sm font-medium text-primary hover:underline"
                        >
                            {t('nav:mmSeeAll')}
                            <ArrowRight className="h-4 w-4" />
                        </Link>
                    </motion.div>
                </AnimatePresence>
            </div>
        </div>
    )
}

/* ── Variant D — full sidebar menu as a nested dropdown (flyout submenus) ──── */

const navRowClass =
    'flex w-full items-center justify-between gap-2 rounded-lg px-2.5 py-2 text-left text-sm text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground'

/** One menu node: a link, or a parent whose children fly out on hover (recursive). */
function FlyoutNode({item, close}: {item: MenuItem; close: () => void}) {
    const {t} = useTranslation('nav')
    const [open, setOpen] = useState(false)

    if (!item.children) {
        return (
            <li role="none">
                <Link
                    role="menuitem"
                    to={item.to ?? '#'}
                    onClick={() => {
                        trackNavigation('megamenu', t(`nav:${item.key}`), item.to ?? '#')
                        close()
                    }}
                    className={navRowClass}
                >
                    <span className="flex min-w-0 items-center gap-2.5">
                        {item.icon && <item.icon className="h-4 w-4 shrink-0" />}
                        <span className="truncate">{t(`nav:${item.key}`)}</span>
                    </span>
                </Link>
            </li>
        )
    }

    return (
        <li
            role="none"
            className="relative"
            onMouseEnter={() => setOpen(true)}
            onMouseLeave={() => setOpen(false)}
        >
            <button
                type="button"
                aria-haspopup="menu"
                aria-expanded={open}
                onFocus={() => setOpen(true)}
                className={cn(navRowClass, open && 'bg-surface-muted text-foreground')}
            >
                <span className="flex min-w-0 items-center gap-2.5">
                    {item.icon && <item.icon className="h-4 w-4 shrink-0" />}
                    <span className="truncate">{t(`nav:${item.key}`)}</span>
                </span>
                <ChevronRight className="h-4 w-4 shrink-0 opacity-60" />
            </button>
            <AnimatePresence>
                {open && (
                    <motion.ul
                        role="menu"
                        initial={{opacity: 0, x: -4}}
                        animate={{opacity: 1, x: 0}}
                        exit={{opacity: 0, x: -4}}
                        transition={{duration: DURATION.fast, ease: EASE_OUT}}
                        className="absolute left-full top-0 z-10 ml-1 min-w-[12rem] space-y-0.5 rounded-xl border border-border bg-surface p-1 shadow-2xl"
                    >
                        {item.children.map((child) => (
                            <FlyoutNode key={child.key} item={child} close={close} />
                        ))}
                    </motion.ul>
                )}
            </AnimatePresence>
        </li>
    )
}

/** Lists every sidebar item (grouped by section); parents reveal a flyout submenu. */
export function MultilevelPanel({close}: {close: () => void}) {
    const menu = usePermissionMenu()
    const {t} = useTranslation('nav')
    return (
        <div className="-my-2 w-56">
            {menu.map((section, i) => (
                <div key={section.key} className={cn(i > 0 && 'mt-1 border-t border-border pt-1')}>
                    <p className="px-2.5 pb-1 pt-2 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground/60">
                        {t(`nav:${section.key}`)}
                    </p>
                    <ul role="menu" className="space-y-0.5">
                        {section.items.map((item) => (
                            <FlyoutNode key={item.key} item={item} close={close} />
                        ))}
                    </ul>
                </div>
            ))}
        </div>
    )
}
