import {useCallback, useEffect, useRef, useState, type ReactNode} from 'react'
import {createPortal} from 'react-dom'
import {AnimatePresence, motion} from 'motion/react'
import {ChevronDown, GripVertical, Maximize2, MoreHorizontal, Minimize2, RefreshCw, X} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {Collapse} from '@/components/motion'
import {Tooltip} from './Tooltip'
import {Dropdown} from './Dropdown'
import {useDismiss} from '@/hooks/useDismiss'
import {spring, DURATION, EASE_OUT} from '@/lib/motion'
import {cn} from '@/lib/cn'

/** Header chrome options — theme surface, tinted, forced-dark, true-black (OLED), or skin-accent. */
export type PanelHeaderVariant = 'default' | 'muted' | 'dark' | 'black' | 'skin'

export interface PanelProps {
    title: ReactNode
    /** Description under the title — **required** (project convention: no title-only panels). */
    subtitle: ReactNode
    children: ReactNode
    /** Chevron toggles the body via `<Collapse>`. */
    collapsible?: boolean
    /** Show a refresh button that spins while `onRefresh` runs. */
    refreshable?: boolean
    /** Show a maximize button that opens the panel full-screen. */
    maximizable?: boolean
    /** Show a close (✕) button that calls `onClose`. */
    closable?: boolean
    defaultCollapsed?: boolean
    /** Runs on refresh; the icon spins until it resolves (min ~800ms). */
    onRefresh?: () => void | Promise<void>
    onClose?: () => void
    /** `DropdownItem`s shown under a ⋯ overflow trigger. */
    menu?: ReactNode
    /** A custom element (e.g. a button) rendered in the header's right action area, before the icons. */
    action?: ReactNode
    /** dnd-kit `{...attributes, ...listeners}` — spread onto the grip handle. When set, a drag handle shows. */
    dragHandleProps?: Record<string, unknown>
    /** Header chrome: `default` (theme surface), `muted` (tinted), `dark` (forced-dark), `skin` (accent). */
    headerVariant?: PanelHeaderVariant
    /** Fill the container height (`h-full`) so panels in a grid row match the tallest. Per-panel
     *  override of the global equal-height setting — the caller decides the fallback. */
    fill?: boolean
    /** Extra classes for the body wrapper — e.g. adjust the default `p-5` padding. */
    bodyClassName?: string
    className?: string
}

interface PanelActionProps {
    label: string
    onClick: () => void
    children: ReactNode
    /** Button colour classes — varies with the header variant. */
    btnClass: string
}

/** A small square icon button used in the panel header toolbar. */
function PanelAction({label, onClick, children, btnClass}: PanelActionProps) {
    return (
        <Tooltip label={label} side="bottom">
            <button
                type="button"
                aria-label={label}
                onClick={onClick}
                className={cn(
                    'inline-flex h-7 w-7 items-center justify-center rounded-lg transition-colors',
                    btnClass,
                )}
            >
                {children}
            </button>
        </Tooltip>
    )
}

/** Loading overlay shown over the panel body while refreshing — reuses the
 *  minimal route-loader spinner so refresh feedback matches the rest of the app. */
function RefreshOverlay() {
    const {t} = useTranslation('common')
    return (
        <div
            role="status"
            aria-label={t('common:loading')}
            className="absolute inset-0 flex items-center justify-center rounded-b-lg bg-surface/70 backdrop-blur-[1px]"
        >
            <span className="h-6 w-6 animate-spin rounded-full border-2 border-border border-t-primary" />
        </div>
    )
}

/**
 * A collapsible "portlet" card with a header action toolbar — collapse/expand,
 * refresh, maximize (full-screen), close, an overflow ⋯ menu, and an optional
 * drag handle. Colors are token-based; motion is reduced-motion safe. The
 * component stays dnd-kit-agnostic: pass sortable listeners via `dragHandleProps`.
 */
export function Panel({
    title,
    subtitle,
    children,
    collapsible = true,
    refreshable = false,
    maximizable = false,
    closable = false,
    defaultCollapsed = false,
    onRefresh,
    onClose,
    menu,
    action,
    dragHandleProps,
    headerVariant = 'default',
    fill = false,
    bodyClassName,
    className,
}: PanelProps) {
    const {t} = useTranslation('common')
    const [collapsed, setCollapsed] = useState(defaultCollapsed)
    const [refreshing, setRefreshing] = useState(false)
    const [maximized, setMaximized] = useState(false)
    const mounted = useRef(true)
    // Set true on mount / false on unmount. Must re-set true on mount (not only false on cleanup),
    // or StrictMode's dev mount→unmount→remount leaves it stuck false → refresh never clears.
    useEffect(() => {
        mounted.current = true
        return () => {
            mounted.current = false
        }
    }, [])

    const restore = useCallback(() => setMaximized(false), [])
    const overlayRef = useDismiss<HTMLDivElement>(maximized, restore)

    const handleRefresh = () => {
        if (refreshing) return
        setRefreshing(true)
        // Stop after `onRefresh` resolves, but never spin past 15s (safety cap if the work hangs);
        // keep a ~800ms minimum so a fast refresh doesn't just flash.
        const work = Promise.race([Promise.resolve(onRefresh?.()), new Promise((r) => setTimeout(r, 15_000))])
        const minSpin = new Promise((r) => setTimeout(r, 800))
        void Promise.all([work, minSpin]).finally(() => {
            if (mounted.current) setRefreshing(false)
        })
    }

    const skinHeader = headerVariant === 'skin'
    const headerClass = cn(
        'flex items-center gap-2 px-4 py-3',
        headerVariant !== 'default' && 'rounded-t-lg',
        headerVariant !== 'default' && collapsed && 'rounded-b-lg',
        headerVariant === 'muted' && 'bg-surface-muted',
        // `dark` re-scopes the base dark tokens (matches the dark sidebar); `black` adds
        // `sidebar-oled` for the pure-black tokens (matches the true-black/OLED sidebar).
        headerVariant === 'dark' && 'dark bg-surface',
        headerVariant === 'black' && 'dark sidebar-oled bg-surface',
        skinHeader && 'bg-primary text-primary-foreground',
    )
    const actionBtnClass = skinHeader
        ? 'text-primary-foreground/80 hover:bg-primary-foreground/10 hover:text-primary-foreground'
        : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground'

    const renderShell = (isMax: boolean) => (
        <div
            className={cn(
                'flex flex-col rounded-lg border border-border bg-surface shadow-sm',
                isMax && 'h-full w-full',
                !isMax && fill && 'h-full',
                !isMax && className,
            )}
        >
            <div className={headerClass}>
                {dragHandleProps && (
                    <button
                        type="button"
                        aria-label={t('common:dragReorder')}
                        className={cn(
                            '-ml-1 inline-flex h-7 w-7 shrink-0 cursor-grab touch-none items-center justify-center rounded-lg transition-colors active:cursor-grabbing',
                            skinHeader
                                ? 'text-primary-foreground/70 hover:bg-primary-foreground/10 hover:text-primary-foreground'
                                : 'text-muted-foreground/60 hover:bg-surface-muted hover:text-muted-foreground',
                        )}
                        {...dragHandleProps}
                    >
                        <GripVertical className="h-4 w-4" />
                    </button>
                )}
                <div className="min-w-0 flex-1">
                    <h3
                        className={cn(
                            'truncate text-sm font-semibold',
                            skinHeader ? 'text-primary-foreground' : 'text-foreground',
                        )}
                    >
                        {title}
                    </h3>
                    {subtitle && (
                        <p
                            className={cn(
                                'truncate text-xs',
                                skinHeader ? 'text-primary-foreground/70' : 'text-muted-foreground',
                            )}
                        >
                            {subtitle}
                        </p>
                    )}
                </div>
                <div className="flex shrink-0 items-center gap-0.5">
                    {action && <div className="mr-1">{action}</div>}
                    {menu && (
                        <Dropdown
                            align="end"
                            portal
                            trigger={
                                <button
                                    type="button"
                                    aria-label={t('common:moreOptions')}
                                    className={cn(
                                        'inline-flex h-7 w-7 items-center justify-center rounded-lg transition-colors',
                                        actionBtnClass,
                                    )}
                                >
                                    <MoreHorizontal className="h-4 w-4" />
                                </button>
                            }
                        >
                            {menu}
                        </Dropdown>
                    )}
                    {refreshable && (
                        <PanelAction
                            label={t('common:refresh')}
                            onClick={handleRefresh}
                            btnClass={actionBtnClass}
                        >
                            <RefreshCw
                                className={cn('h-4 w-4', refreshing && !skinHeader && 'text-primary')}
                            />
                        </PanelAction>
                    )}
                    {maximizable && (
                        <PanelAction
                            label={isMax ? t('common:restore') : t('common:maximize')}
                            onClick={() => setMaximized((m) => !m)}
                            btnClass={actionBtnClass}
                        >
                            {isMax ? <Minimize2 className="h-4 w-4" /> : <Maximize2 className="h-4 w-4" />}
                        </PanelAction>
                    )}
                    {collapsible && (
                        <PanelAction
                            label={collapsed ? t('common:expand') : t('common:collapse')}
                            onClick={() => setCollapsed((c) => !c)}
                            btnClass={actionBtnClass}
                        >
                            <motion.span
                                animate={{rotate: collapsed ? 0 : 180}}
                                transition={spring}
                                className="inline-flex"
                            >
                                <ChevronDown className="h-4 w-4" />
                            </motion.span>
                        </PanelAction>
                    )}
                    {closable && (
                        <PanelAction
                            label={t('common:close')}
                            onClick={() => onClose?.()}
                            btnClass={actionBtnClass}
                        >
                            <X className="h-4 w-4" />
                        </PanelAction>
                    )}
                </div>
            </div>

            {isMax ? (
                !collapsed && (
                    <div
                        className={cn(
                            'relative flex-1 overflow-auto border-t border-border p-5 text-sm text-muted-foreground',
                            bodyClassName,
                        )}
                    >
                        {children}
                        {refreshing && <RefreshOverlay />}
                    </div>
                )
            ) : (
                <Collapse open={!collapsed}>
                    <div
                        className={cn(
                            'relative border-t border-border p-5 text-sm text-muted-foreground',
                            bodyClassName,
                        )}
                    >
                        {children}
                        {refreshing && <RefreshOverlay />}
                    </div>
                </Collapse>
            )}
        </div>
    )

    return (
        <>
            {renderShell(false)}
            {maximizable &&
                createPortal(
                    <AnimatePresence>
                        {maximized && (
                            <motion.div
                                initial={{opacity: 0}}
                                animate={{opacity: 1}}
                                exit={{opacity: 0}}
                                transition={{duration: DURATION.base, ease: EASE_OUT}}
                                className="fixed inset-0 z-50 flex bg-foreground/40 p-4 backdrop-blur-sm sm:p-6"
                            >
                                <div ref={overlayRef} className="flex h-full w-full">
                                    {renderShell(true)}
                                </div>
                            </motion.div>
                        )}
                    </AnimatePresence>,
                    document.body,
                )}
        </>
    )
}
