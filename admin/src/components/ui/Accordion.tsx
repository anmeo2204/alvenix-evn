import {createContext, useContext, useState, type ReactNode} from 'react'
import {motion} from 'motion/react'
import {ChevronDown, Minus, Plus} from 'lucide-react'
import {Collapse} from '@/components/motion'
import {spring} from '@/lib/motion'
import {cn} from '@/lib/cn'

/** Visual treatment of the whole accordion. */
export type AccordionVariant = 'default' | 'separated' | 'filled' | 'flush'
/** Toggle indicator on the right of each header. */
export type AccordionIndicator = 'chevron' | 'plus'

interface AccordionCtx {
    isOpen: (v: string) => boolean
    toggle: (v: string) => void
    variant: AccordionVariant
    indicator: AccordionIndicator
}

const AccordionContext = createContext<AccordionCtx | null>(null)
const useAccordion = () => {
    const ctx = useContext(AccordionContext)
    if (!ctx) throw new Error('AccordionItem must be used inside <Accordion>')
    return ctx
}

export interface AccordionProps {
    /** `single` closes others when one opens; `multiple` allows many open. */
    type?: 'single' | 'multiple'
    /** Visual treatment: bordered `default`, spaced `separated`, tinted `filled`, borderless `flush`. */
    variant?: AccordionVariant
    /** Header toggle icon: rotating `chevron` (default) or swapping `plus`/minus. */
    indicator?: AccordionIndicator
    /** Initial open item(s) — uncontrolled mode. */
    defaultValue?: string | string[]
    /** Open item(s) — controlled mode (pair with `onValueChange`). Overrides `defaultValue`. */
    value?: string | string[]
    /** Fires with the next open-item array on every toggle (both modes). */
    onValueChange?: (open: string[]) => void
    children: ReactNode
    className?: string
}

const toArray = (v?: string | string[]) => (v ? (Array.isArray(v) ? v : [v]) : [])

/** Container className per variant (merged with the caller's `className`, which wins via tailwind-merge). */
const VARIANT_CONTAINER: Record<AccordionVariant, string> = {
    default: 'divide-y divide-border rounded-xl border border-border',
    flush: 'divide-y divide-border',
    separated: 'space-y-3',
    filled: 'space-y-2',
}

export function Accordion({
    type = 'single',
    variant = 'default',
    indicator = 'chevron',
    defaultValue,
    value,
    onValueChange,
    children,
    className,
}: AccordionProps) {
    const [internal, setInternal] = useState<string[]>(() => toArray(defaultValue))
    const controlled = value !== undefined
    const open = controlled ? toArray(value) : internal
    const isOpen = (v: string) => open.includes(v)
    const toggle = (v: string) => {
        const next = open.includes(v) ? open.filter((x) => x !== v) : type === 'single' ? [v] : [...open, v]
        if (!controlled) setInternal(next)
        onValueChange?.(next)
    }
    return (
        <AccordionContext.Provider value={{isOpen, toggle, variant, indicator}}>
            <div className={cn(VARIANT_CONTAINER[variant], className)}>{children}</div>
        </AccordionContext.Provider>
    )
}

export interface AccordionItemProps {
    value: string
    title: ReactNode
    children: ReactNode
    /** Optional leading icon shown before the title (e.g. a lucide icon). */
    icon?: ReactNode
    className?: string
}

/** Per-item wrapper className per variant — `separated`/`filled` items are self-contained cards. */
const VARIANT_ITEM: Record<AccordionVariant, string> = {
    default: '',
    flush: '',
    separated: 'overflow-hidden rounded-xl border border-border',
    filled: 'overflow-hidden rounded-lg bg-surface-muted',
}

export function AccordionItem({value, title, children, icon, className}: AccordionItemProps) {
    const {isOpen, toggle, variant, indicator} = useAccordion()
    const open = isOpen(value)
    return (
        <div className={cn(VARIANT_ITEM[variant], className)}>
            <button
                type="button"
                onClick={() => toggle(value)}
                aria-expanded={open}
                className={cn(
                    'flex w-full items-center justify-between gap-3 px-4 py-3 text-left text-sm font-medium text-foreground transition-colors',
                    // Only highlight on hover while closed — once open, the revealed content
                    // makes a header-only tint look like a detached pill floating over it.
                    // `filled` items sit on `--surface-muted`, so a subtle foreground overlay
                    // darkens (light) / lightens (dark); other variants tint up to muted.
                    !open && (variant === 'filled' ? 'hover:bg-foreground/[0.04]' : 'hover:bg-surface-muted'),
                )}
            >
                <span className="flex min-w-0 items-center gap-2.5">
                    {icon && (
                        <span className="shrink-0 text-muted-foreground [&>svg]:h-4 [&>svg]:w-4">{icon}</span>
                    )}
                    <span className="truncate">{title}</span>
                </span>
                {indicator === 'plus' ? (
                    <motion.span animate={{rotate: open ? 180 : 0}} transition={spring} className="shrink-0">
                        {open ? (
                            <Minus className="h-4 w-4 text-muted-foreground" />
                        ) : (
                            <Plus className="h-4 w-4 text-muted-foreground" />
                        )}
                    </motion.span>
                ) : (
                    <motion.span animate={{rotate: open ? 180 : 0}} transition={spring} className="shrink-0">
                        <ChevronDown className="h-4 w-4 text-muted-foreground" />
                    </motion.span>
                )}
            </button>
            <Collapse open={open}>
                <div className="px-4 pb-4 pt-1 text-sm text-muted-foreground">{children}</div>
            </Collapse>
        </div>
    )
}
