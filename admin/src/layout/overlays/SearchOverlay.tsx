import {useEffect, useMemo, useRef, useState, type ComponentType} from 'react'
import {useNavigate} from 'react-router-dom'
import {AnimatePresence, motion} from 'motion/react'
import {
    Search,
    CornerDownLeft,
    Moon,
    Sun,
    Palette,
    PanelLeft,
    Columns2,
    PinIcon,
    Compass,
    Clock,
} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {menu} from '@/data/menu'
import {Typewriter} from '@/components/motion'
import {useTheme} from '@/hooks/useTheme'
import {useLayout, SKINS} from '@/context/LayoutContext'
import {useRecentRoutes} from '@/hooks/useRecentRoutes'
import {fade, scaleIn, spring} from '@/lib/motion'
import {track} from '@/lib/analytics'

interface SearchOverlayProps {
    open: boolean
    onClose: () => void
}

type Group = 'Recent' | 'Navigation' | 'Appearance' | 'Layout'

interface Command {
    id: string
    label: string
    hint?: string
    desc?: string
    group: Group
    icon: ComponentType<{className?: string}>
    keywords?: string
    run: () => void
}

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

/**
 * ⌘K command palette — filter + grouped commands, full keyboard nav, a
 * layoutId highlight that slides between items, and layout-animated reflow.
 * Wired to real app actions (navigate, theme, skin, layout).
 */
export function SearchOverlay({open, onClose}: SearchOverlayProps) {
    const inputRef = useRef<HTMLInputElement>(null)
    const navigate = useNavigate()
    const {theme, toggleTheme} = useTheme()
    const {config, update, setSkin} = useLayout()
    const {recents} = useRecentRoutes()
    const {t} = useTranslation(['search', 'nav', 'customizer'])
    const [query, setQuery] = useState('')
    const [active, setActive] = useState(0)

    // Build the command set from the app's real navigation + settings.
    const commands = useMemo<Command[]>(() => {
        const nav: Command[] = []
        const walk = (items: (typeof menu)[number]['items']) => {
            for (const it of items) {
                if (it.to) {
                    const to = it.to
                    nav.push({
                        id: `nav:${to}`,
                        label: t(`nav:${it.key}`),
                        hint: to,
                        desc: t('search:goToPage', {label: t(`nav:${it.key}`)}),
                        group: 'Navigation',
                        icon: it.icon ?? Compass,
                        run: () => navigate(to),
                    })
                }
                if (it.children) walk(it.children)
            }
        }
        menu.forEach((s) => walk(s.items))

        const appearance: Command[] = [
            {
                id: 'theme',
                label: theme === 'dark' ? t('search:switchToLight') : t('search:switchToDark'),
                desc: t('search:themeDesc'),
                group: 'Appearance',
                icon: theme === 'dark' ? Sun : Moon,
                keywords: 'theme dark light mode',
                run: toggleTheme,
            },
            ...SKINS.map((s) => ({
                id: `skin:${s}`,
                label: t('search:skinPrefix', {name: t(`customizer:skin${cap(s)}Label`)}),
                desc: t(`customizer:skin${cap(s)}Hint`),
                group: 'Appearance' as Group,
                icon: Palette,
                keywords: `skin theme design ${s}`,
                run: () => setSkin(s),
            })),
        ]

        const layout: Command[] = [
            {
                id: 'minSidebar',
                label: t('search:toggleMinSidebar'),
                desc: t('search:descMinSidebar'),
                group: 'Layout',
                icon: PanelLeft,
                keywords: 'sidebar collapse mini',
                run: () => update({minSidebar: !config.minSidebar, dualSidebar: false}),
            },
            {
                id: 'dualSidebar',
                label: t('search:toggleDualSidebar'),
                desc: t('search:descDualSidebar'),
                group: 'Layout',
                icon: Columns2,
                keywords: 'sidebar dual rail secondary',
                run: () => update({dualSidebar: !config.dualSidebar, minSidebar: false}),
            },
            {
                id: 'fixedNav',
                label: t('search:toggleFixedHeader'),
                desc: t('search:descFixedHeader'),
                group: 'Layout',
                icon: PinIcon,
                keywords: 'header nav fixed sticky',
                run: () => update({fixedNav: !config.fixedNav}),
            },
        ]

        // Recently-visited pages — mapped from the nav commands, in recency order.
        const navByPath = new Map(nav.map((c) => [c.hint!, c]))
        const recent: Command[] = recents
            .map((p) => navByPath.get(p))
            .filter((c): c is Command => Boolean(c))
            .map((c) => ({...c, id: `recent:${c.hint}`, group: 'Recent' as Group, icon: Clock, desc: c.hint}))

        return [...recent, ...nav, ...appearance, ...layout]
    }, [
        navigate,
        theme,
        toggleTheme,
        config.minSidebar,
        config.dualSidebar,
        config.fixedNav,
        update,
        setSkin,
        t,
        recents,
    ])

    const groupLabels: Record<Group, string> = {
        Recent: t('search:groupRecent'),
        Navigation: t('search:groupNavigation'),
        Appearance: t('search:groupAppearance'),
        Layout: t('search:groupLayout'),
    }

    // Filter + group.
    const groups = useMemo(() => {
        const q = query.trim().toLowerCase()
        const match = (c: Command) =>
            !q || c.label.toLowerCase().includes(q) || c.keywords?.toLowerCase().includes(q)
        const order: Group[] = ['Recent', 'Navigation', 'Appearance', 'Layout']
        return order
            .map((group) => ({group, items: commands.filter((c) => c.group === group && match(c))}))
            .filter((g) => g.items.length > 0)
    }, [commands, query])

    const flat = useMemo(() => groups.flatMap((g) => g.items), [groups])

    // Reset focus on open + when the query changes.
    useEffect(() => {
        if (!open) return
        setQuery('')
        setActive(0)
        const id = requestAnimationFrame(() => inputRef.current?.focus())
        return () => cancelAnimationFrame(id)
    }, [open])

    useEffect(() => setActive(0), [query])

    const runCommand = (cmd: Command) => {
        track('command_run', {command: cmd.label, group: cmd.group, search_term: query.trim() || undefined})
        cmd.run()
        onClose()
    }

    const runActive = () => {
        const cmd = flat[active]
        if (cmd) runCommand(cmd)
    }

    const onKeyDown = (e: React.KeyboardEvent) => {
        if (e.key === 'ArrowDown') {
            e.preventDefault()
            setActive((a) => (a + 1) % Math.max(flat.length, 1))
        } else if (e.key === 'ArrowUp') {
            e.preventDefault()
            setActive((a) => (a - 1 + flat.length) % Math.max(flat.length, 1))
        } else if (e.key === 'Enter') {
            e.preventDefault()
            runActive()
        } else if (e.key === 'Escape') {
            onClose()
        }
    }

    return (
        <AnimatePresence>
            {open && (
                <div className="fixed inset-0 z-50 flex items-start justify-center px-4 pt-[12vh]">
                    <motion.div
                        variants={fade}
                        initial="hidden"
                        animate="visible"
                        exit="exit"
                        onClick={onClose}
                        className="absolute inset-0 bg-black/40 backdrop-blur-[2px]"
                        aria-hidden
                    />
                    <motion.div
                        variants={scaleIn}
                        initial="hidden"
                        animate="visible"
                        exit="exit"
                        role="dialog"
                        aria-label={t('search:commandPalette')}
                        className="relative w-full max-w-2xl overflow-hidden rounded-2xl border border-border bg-surface shadow-2xl"
                    >
                        <div className="flex items-center gap-3 border-b border-border px-4">
                            <Search className="h-5 w-5 shrink-0 text-muted-foreground" />
                            <input
                                ref={inputRef}
                                value={query}
                                onChange={(e) => setQuery(e.target.value)}
                                onKeyDown={onKeyDown}
                                placeholder={t('search:placeholder')}
                                className="h-14 w-full bg-transparent text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
                            />
                            <kbd className="hidden rounded border border-border px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground sm:block">
                                {t('search:esc')}
                            </kbd>
                        </div>

                        <motion.div
                            layout="position"
                            className="customizer-scroll max-h-80 overflow-y-auto p-2"
                        >
                            {flat.length === 0 ? (
                                <div className="px-3 py-8 text-center text-sm text-muted-foreground">
                                    <p>{t('search:noResults', {query})}</p>
                                    <p className="mt-1 text-xs">
                                        {t('search:tryLabel')}{' '}
                                        <Typewriter
                                            className="font-medium text-foreground"
                                            words={[t('nav:customers'), t('nav:charts'), t('nav:settings')]}
                                        />
                                    </p>
                                </div>
                            ) : (
                                groups.map((g) => (
                                    <motion.div layout="position" key={g.group} className="mb-1">
                                        <p className="px-3 py-1.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground/70">
                                            {groupLabels[g.group]}
                                        </p>
                                        <ul>
                                            {g.items.map((cmd) => {
                                                const i = flat.indexOf(cmd)
                                                const isActive = i === active
                                                return (
                                                    <motion.li layout="position" key={cmd.id}>
                                                        <button
                                                            type="button"
                                                            onMouseMove={() => setActive(i)}
                                                            onClick={() => runCommand(cmd)}
                                                            className="relative flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-left text-sm"
                                                        >
                                                            {isActive && (
                                                                <motion.span
                                                                    layoutId="cmd-active"
                                                                    transition={spring}
                                                                    className="absolute inset-0 rounded-lg bg-surface-muted"
                                                                />
                                                            )}
                                                            <span
                                                                className={`relative z-10 flex h-9 w-9 shrink-0 items-center justify-center rounded-lg ${isActive ? 'bg-primary/10 text-primary' : 'bg-surface-muted text-muted-foreground'}`}
                                                            >
                                                                <cmd.icon className="h-[18px] w-[18px]" />
                                                            </span>
                                                            <span className="relative z-10 flex min-w-0 flex-1 flex-col">
                                                                <span
                                                                    className={`truncate ${isActive ? 'text-foreground' : 'text-foreground/90'}`}
                                                                >
                                                                    {cmd.label}
                                                                </span>
                                                                {cmd.desc && (
                                                                    <span className="truncate text-xs text-muted-foreground">
                                                                        {cmd.desc}
                                                                    </span>
                                                                )}
                                                            </span>
                                                            {cmd.hint && (
                                                                <span className="relative z-10 hidden text-xs text-muted-foreground sm:block">
                                                                    {cmd.hint}
                                                                </span>
                                                            )}
                                                            {isActive && (
                                                                <CornerDownLeft className="relative z-10 h-3.5 w-3.5 shrink-0 text-muted-foreground" />
                                                            )}
                                                        </button>
                                                    </motion.li>
                                                )
                                            })}
                                        </ul>
                                    </motion.div>
                                ))
                            )}
                        </motion.div>
                    </motion.div>
                </div>
            )}
        </AnimatePresence>
    )
}
