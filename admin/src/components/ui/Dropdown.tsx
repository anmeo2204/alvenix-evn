import {
    createContext,
    useContext,
    useLayoutEffect,
    useRef,
    useState,
    type KeyboardEvent as ReactKeyboardEvent,
    type ReactElement,
    type ReactNode,
} from 'react'
import {AnimatePresence, motion, useReducedMotion} from 'motion/react'
import {ChevronRight} from 'lucide-react'
import {DURATION, EASE_OUT} from '@/lib/motion'
import {Popover} from './Popover'
import {cn} from '@/lib/cn'

const CloseContext = createContext<() => void>(() => {})

export interface DropdownProps {
    trigger: ReactElement<Record<string, unknown>>
    children: ReactNode
    align?: 'start' | 'end'
    /** Open above the trigger instead of below. */
    side?: 'top' | 'bottom'
    /** Portal the menu to `document.body` so it isn't clipped by an overflow ancestor. */
    portal?: boolean
    className?: string
}

/** A menu dropdown — `DropdownItem`s auto-close the menu when selected. */
export function Dropdown({
    trigger,
    children,
    align = 'start',
    side = 'bottom',
    portal = false,
    className,
}: DropdownProps) {
    return (
        <Popover trigger={trigger} align={align} side={side} portal={portal} className={className}>
            {(close) => (
                <CloseContext.Provider value={close}>
                    <div role="menu" className="flex flex-col">
                        {children}
                    </div>
                </CloseContext.Provider>
            )}
        </Popover>
    )
}

export interface DropdownItemProps {
    children: ReactNode
    onSelect?: () => void
    icon?: ReactNode
    tone?: 'default' | 'danger'
    disabled?: boolean
    /** Keep the menu open after selecting — for checkbox/filter menus. */
    closeOnSelect?: boolean
}

export function DropdownItem({
    children,
    onSelect,
    icon,
    tone = 'default',
    disabled,
    closeOnSelect = true,
}: DropdownItemProps) {
    const close = useContext(CloseContext)
    return (
        <button
            type="button"
            role="menuitem"
            disabled={disabled}
            onClick={() => {
                onSelect?.()
                if (closeOnSelect) close()
            }}
            className={cn(
                'flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm transition-colors disabled:pointer-events-none disabled:opacity-50',
                tone === 'danger'
                    ? 'text-danger hover:bg-danger/10'
                    : 'text-foreground hover:bg-surface-muted',
            )}
        >
            {icon && <span className="shrink-0 [&>svg]:h-4 [&>svg]:w-4">{icon}</span>}
            <span className="flex-1">{children}</span>
        </button>
    )
}

export interface DropdownSubProps {
    /** Row label. */
    label: ReactNode
    icon?: ReactNode
    /** Nested `DropdownItem` / `DropdownSub` — recurse for up to 3 levels. */
    children: ReactNode
    disabled?: boolean
}

/**
 * A submenu row that flies out a nested menu on hover / click / ArrowRight. The flyout is a normal
 * DOM child (not its own portal) so it stays inside the parent's dismiss scope and selecting a leaf
 * still closes the whole menu via `CloseContext`. It opens to the right, flipping left near the
 * viewport edge. Nest `DropdownSub` inside itself for deeper (up to 3-level) menus.
 */
export function DropdownSub({label, icon, children, disabled}: DropdownSubProps) {
    const reduce = useReducedMotion()
    const [open, setOpen] = useState(false)
    const [flip, setFlip] = useState({left: false, up: false})
    const wrapRef = useRef<HTMLDivElement>(null)
    const flyoutRef = useRef<HTMLDivElement>(null)
    const closeTimer = useRef<ReturnType<typeof setTimeout>>(undefined)

    const openSub = () => {
        clearTimeout(closeTimer.current)
        setOpen(true)
    }
    // Short grace period so a diagonal mouse path across the row→flyout gap doesn't drop the menu;
    // re-entering either the row or the flyout cancels it (both call openSub on mouseenter).
    const scheduleClose = () => {
        clearTimeout(closeTimer.current)
        closeTimer.current = setTimeout(() => setOpen(false), 90)
    }
    const onKeyDown = (e: ReactKeyboardEvent) => {
        if (e.key === 'ArrowRight' || e.key === 'Enter' || e.key === ' ') {
            e.preventDefault()
            openSub()
        } else if (e.key === 'ArrowLeft' || e.key === 'Escape') {
            setOpen(false)
        }
    }

    // Once the flyout has mounted, measure it against the viewport and decide which corner it opens
    // from — flip left when it would overflow the right edge, flip up when it would overflow the
    // bottom. Runs before paint (useLayoutEffect), so the corrected position is never seen jumping.
    useLayoutEffect(() => {
        if (!open || !wrapRef.current || !flyoutRef.current) return
        const gap = 8
        const row = wrapRef.current.getBoundingClientRect()
        const pw = flyoutRef.current.offsetWidth
        const ph = flyoutRef.current.offsetHeight
        const vw = document.documentElement.clientWidth
        const vh = document.documentElement.clientHeight
        setFlip({
            left: row.right + pw + gap > vw && row.left - pw - gap > 0,
            // flyout is top-aligned to the row; flip up if it overflows the bottom and can fit above.
            up: row.top + ph + gap > vh && row.bottom - ph - gap > 0,
        })
    }, [open])

    // Flyout slides in from the parent edge (right by default, left when flipped) + fades/scales.
    const offset = flip.left ? 8 : -8

    return (
        <div ref={wrapRef} className="relative" onMouseEnter={openSub} onMouseLeave={scheduleClose}>
            <button
                type="button"
                role="menuitem"
                aria-haspopup="menu"
                aria-expanded={open}
                disabled={disabled}
                onClick={() => (open ? setOpen(false) : openSub())}
                onKeyDown={onKeyDown}
                className={cn(
                    'flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm text-foreground transition-colors hover:bg-surface-muted disabled:pointer-events-none disabled:opacity-50',
                    open && 'bg-surface-muted',
                )}
            >
                {icon && <span className="shrink-0 [&>svg]:h-4 [&>svg]:w-4">{icon}</span>}
                <span className="flex-1">{label}</span>
                <ChevronRight
                    className={cn(
                        'h-4 w-4 shrink-0 transition-colors',
                        open ? 'text-foreground' : 'text-muted-foreground',
                    )}
                />
            </button>
            <AnimatePresence>
                {open && (
                    <motion.div
                        ref={flyoutRef}
                        role="menu"
                        onMouseEnter={openSub}
                        onMouseLeave={scheduleClose}
                        initial={reduce ? {opacity: 0} : {opacity: 0, scale: 0.95, x: offset}}
                        animate={{opacity: 1, scale: 1, x: 0}}
                        exit={reduce ? {opacity: 0} : {opacity: 0, scale: 0.95, x: offset}}
                        transition={{duration: DURATION.fast, ease: EASE_OUT}}
                        style={{
                            transformOrigin: `${flip.up ? 'bottom' : 'top'} ${flip.left ? 'right' : 'left'}`,
                        }}
                        className={cn(
                            'absolute z-10 flex min-w-[12rem] flex-col rounded-xl border border-border bg-surface p-1.5 shadow-xl',
                            flip.left ? 'right-full mr-1' : 'left-full ml-1',
                            flip.up ? '-bottom-1.5' : '-top-1.5',
                        )}
                    >
                        {children}
                    </motion.div>
                )}
            </AnimatePresence>
        </div>
    )
}

export function DropdownSeparator() {
    return <div className="my-1 h-px bg-border" role="separator" />
}

export function DropdownLabel({children}: {children: ReactNode}) {
    return (
        <p className="px-2.5 pb-1 pt-2 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground/70">
            {children}
        </p>
    )
}
