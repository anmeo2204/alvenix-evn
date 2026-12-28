import {
    createContext,
    useContext,
    useId,
    useState,
    type KeyboardEvent as ReactKeyboardEvent,
    type ReactNode,
} from 'react'
import {motion} from 'motion/react'
import {spring} from '@/lib/motion'
import {cn} from '@/lib/cn'

/** Visual style: sliding `underline` (default), solid `pills`,
 *  a `segmented` control on a muted track, or `boxed` card-top tabs. */
export type TabsVariant = 'underline' | 'pills' | 'segmented' | 'boxed'

interface TabsCtx {
    value: string
    setValue: (v: string) => void
    layoutId: string
    variant: TabsVariant
}

const TabsContext = createContext<TabsCtx | null>(null)
const useTabs = () => {
    const ctx = useContext(TabsContext)
    if (!ctx) throw new Error('Tabs.* must be used inside <Tabs>')
    return ctx
}

export interface TabsProps {
    defaultValue: string
    value?: string
    onValueChange?: (v: string) => void
    variant?: TabsVariant
    children: ReactNode
    className?: string
}

/** Controlled or uncontrolled tab group. Pair `TabList`/`Tab` with `TabPanel`. */
export function Tabs({
    defaultValue,
    value,
    onValueChange,
    variant = 'underline',
    children,
    className,
}: TabsProps) {
    const [internal, setInternal] = useState(defaultValue)
    const layoutId = useId()
    const current = value ?? internal
    const setValue = (v: string) => {
        if (value === undefined) setInternal(v)
        onValueChange?.(v)
    }
    return (
        <TabsContext.Provider value={{value: current, setValue, layoutId, variant}}>
            <div className={className}>{children}</div>
        </TabsContext.Provider>
    )
}

const listVariants: Record<TabsVariant, string> = {
    underline: 'flex gap-1 border-b border-border',
    pills: 'flex flex-wrap gap-1.5',
    segmented: 'inline-flex gap-1 rounded-xl bg-surface-muted p-1',
    boxed: 'flex gap-1 border-b border-border',
}

export function TabList({children, className}: {children: ReactNode; className?: string}) {
    const {variant} = useTabs()

    // Arrow / Home / End move focus between tabs (WAI-ARIA tabs pattern, automatic activation).
    // Left/Up → previous, Right/Down → next, wrapping — orientation-agnostic since the primitive
    // renders both horizontal and vertical (column) layouts. Focusing + clicking the target both
    // moves focus and selects it (which flips the roving tabindex to the newly-active tab).
    const onKeyDown = (e: ReactKeyboardEvent<HTMLDivElement>) => {
        const prev = e.key === 'ArrowLeft' || e.key === 'ArrowUp'
        const next = e.key === 'ArrowRight' || e.key === 'ArrowDown'
        if (!prev && !next && e.key !== 'Home' && e.key !== 'End') return
        const tabs = Array.from(
            e.currentTarget.querySelectorAll<HTMLButtonElement>('[role="tab"]:not([disabled])'),
        )
        const idx = tabs.indexOf(document.activeElement as HTMLButtonElement)
        if (idx === -1) return
        e.preventDefault()
        const target =
            e.key === 'Home'
                ? tabs[0]
                : e.key === 'End'
                  ? tabs[tabs.length - 1]
                  : tabs[(idx + (prev ? -1 : 1) + tabs.length) % tabs.length]
        target.focus()
        target.click()
    }

    return (
        <div role="tablist" onKeyDown={onKeyDown} className={cn(listVariants[variant], className)}>
            {children}
        </div>
    )
}

export function Tab({value, children}: {value: string; children: ReactNode}) {
    const {value: active, setValue, layoutId, variant} = useTabs()
    const selected = active === value

    // `isolate` gives the button its own stacking context so the -z-10 sliding
    // highlight sits behind the label but never behind the panel background.
    const base = 'relative isolate text-sm font-medium transition-colors'
    const byVariant: Record<TabsVariant, string> = {
        underline: cn(
            'px-3.5 py-2',
            selected ? 'text-primary' : 'text-muted-foreground hover:text-foreground',
        ),
        pills: cn(
            'rounded-full px-4 py-1.5',
            selected
                ? 'text-primary-foreground'
                : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground',
        ),
        segmented: cn(
            'rounded-lg px-3.5 py-1.5',
            selected ? 'text-foreground' : 'text-muted-foreground hover:text-foreground',
        ),
        boxed: cn(
            '-mb-px rounded-t-lg border px-4 py-2',
            selected
                ? 'border-border border-b-surface bg-surface text-foreground'
                : 'border-transparent text-muted-foreground hover:bg-surface-muted hover:text-foreground',
        ),
    }

    return (
        <button
            type="button"
            role="tab"
            aria-selected={selected}
            // Roving tabindex: only the active tab is in the Tab sequence; arrows move within.
            tabIndex={selected ? 0 : -1}
            onClick={() => setValue(value)}
            className={cn(base, byVariant[variant], 'inline-flex items-center gap-1.5')}
        >
            {/* Sliding highlight sits behind the label for pill/segmented styles. */}
            {selected && variant === 'pills' && (
                <motion.span
                    layoutId={layoutId}
                    transition={spring}
                    className="absolute inset-0 -z-10 rounded-full bg-primary shadow-sm"
                />
            )}
            {selected && variant === 'segmented' && (
                <motion.span
                    layoutId={layoutId}
                    transition={spring}
                    className="absolute inset-0 -z-10 rounded-lg bg-surface shadow-sm"
                />
            )}
            {children}
            {selected && variant === 'underline' && (
                <motion.span
                    layoutId={layoutId}
                    transition={spring}
                    className="absolute inset-x-0 -bottom-px h-0.5 rounded-full bg-primary"
                />
            )}
        </button>
    )
}

export function TabPanel({
    value,
    children,
    className,
}: {
    value: string
    children: ReactNode
    className?: string
}) {
    const {value: active} = useTabs()
    if (active !== value) return null
    return (
        <motion.div
            initial={{opacity: 0, y: 6}}
            animate={{opacity: 1, y: 0}}
            transition={{duration: 0.2}}
            role="tabpanel"
            className={className}
        >
            {children}
        </motion.div>
    )
}
