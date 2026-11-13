import type {ReactNode} from 'react'
import {cn} from '@/lib/cn'

interface TooltipProps {
    label: string
    children: ReactNode
    side?: 'right' | 'left' | 'top' | 'bottom'
    className?: string
}

/**
 * Lightweight CSS-only tooltip — shows on hover and *keyboard* focus, no deps.
 * Uses `:has(:focus-visible)` rather than `focus-within` so a mouse click on the
 * trigger doesn't pin the tooltip open (it would otherwise linger after the
 * cursor leaves, e.g. clicking a dual-sidebar rail icon). Wrap a trigger; the
 * label floats to the chosen side.
 */
export function Tooltip({label, children, side = 'right', className}: TooltipProps) {
    return (
        <span className={cn('group/tt relative inline-flex', className)}>
            {children}
            <span
                role="tooltip"
                className={cn(
                    'pointer-events-none absolute z-50 whitespace-nowrap rounded-md bg-foreground px-2 py-1 text-xs font-medium text-background opacity-0 scale-95 shadow-md transition duration-150',
                    'group-hover/tt:opacity-100 group-hover/tt:scale-100 group-[:has(:focus-visible)]/tt:opacity-100 group-[:has(:focus-visible)]/tt:scale-100',
                    side === 'right' && 'left-full top-1/2 ml-2 -translate-y-1/2 origin-left',
                    side === 'left' && 'right-full top-1/2 mr-2 -translate-y-1/2 origin-right',
                    side === 'top' && 'bottom-full left-1/2 mb-2 -translate-x-1/2 origin-bottom',
                    side === 'bottom' && 'top-full left-1/2 mt-2 -translate-x-1/2 origin-top',
                )}
            >
                {label}
            </span>
        </span>
    )
}
