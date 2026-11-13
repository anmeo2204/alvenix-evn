import type {ReactNode} from 'react'
import {StaggerItem} from '@/components/motion'

export interface SectionHeadingProps {
    title: ReactNode
    hint?: ReactNode
    /** Optional leading icon, shown in a primary-tinted chip. */
    icon?: ReactNode
    /** Wrapper class — defaults to spanning both columns of a 2-col Stagger grid. */
    className?: string
}

/**
 * Section divider heading — an icon chip + title with a muted hint — used to group panels within a
 * page's `Stagger` grid. Token-only (re-skins/dark-modes). Renders a `StaggerItem` so it drops
 * straight into the grid; override `className` for non-2-col grids (e.g. `lg:col-span-3`).
 */
export function SectionHeading({title, hint, icon, className = 'lg:col-span-2'}: SectionHeadingProps) {
    return (
        <StaggerItem className={className}>
            <div className="flex items-center gap-3 border-b border-border pb-3">
                {icon && (
                    <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-primary/10 text-primary ring-1 ring-inset ring-primary/15">
                        {icon}
                    </span>
                )}
                <div className="min-w-0">
                    <h2 className="font-display text-lg font-semibold tracking-tight text-foreground">
                        {title}
                    </h2>
                    {hint && <p className="text-sm text-muted-foreground">{hint}</p>}
                </div>
            </div>
        </StaggerItem>
    )
}
