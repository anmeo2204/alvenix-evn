import type {ReactNode} from 'react'
import {Check} from 'lucide-react'
import {cn} from '@/lib/cn'

export type OptionCardVariant = 'default' | 'horizontal' | 'filled' | 'plain'

export interface OptionCardProps {
    selected: boolean
    onSelect: () => void
    title: ReactNode
    description?: ReactNode
    /** Optional leading icon. */
    icon?: ReactNode
    variant?: OptionCardVariant
    disabled?: boolean
    className?: string
    'aria-label'?: string
}

/** Small circular check indicator (outlined → filled when selected). */
function CheckDot({selected}: {selected: boolean}) {
    return (
        <span
            className={cn(
                'flex h-5 w-5 shrink-0 items-center justify-center rounded-full border transition-colors',
                selected
                    ? 'border-primary bg-primary text-primary-foreground'
                    : 'border-border text-transparent',
            )}
        >
            <Check className="h-3 w-3" strokeWidth={3} />
        </span>
    )
}

/** Corner check badge (top-right). */
function CornerCheck() {
    return (
        <span className="absolute right-3 top-3 flex h-5 w-5 items-center justify-center rounded-full bg-primary text-primary-foreground">
            <Check className="h-3 w-3" strokeWidth={3} />
        </span>
    )
}

/**
 * Selectable card/tile with **no visible checkbox or radio** — the card itself is the control.
 * Four `variant`s (default / horizontal / filled / plain). Uses `aria-pressed`; the parent drives
 * single- or multi-select. Token-only, so it re-skins + dark-modes.
 */
export function OptionCard({
    selected,
    onSelect,
    title,
    description,
    icon,
    variant = 'default',
    disabled,
    className,
    'aria-label': ariaLabel,
}: OptionCardProps) {
    const base = cn(
        'relative rounded-xl border p-4 text-left transition-colors',
        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background',
        disabled && 'pointer-events-none opacity-50',
    )
    const common = {
        type: 'button' as const,
        'aria-pressed': selected,
        'aria-label': ariaLabel,
        disabled,
        onClick: onSelect,
    }

    // FILLED — the whole tile fills with the primary colour when selected.
    if (variant === 'filled') {
        return (
            <button
                {...common}
                className={cn(
                    base,
                    'flex flex-col items-center gap-2 text-center',
                    selected
                        ? 'border-primary bg-primary text-primary-foreground'
                        : 'border-border hover:border-muted-foreground/40',
                    className,
                )}
            >
                {icon && (
                    <span
                        className={cn(
                            'flex h-9 w-9 items-center justify-center rounded-lg transition-colors',
                            selected ? 'bg-primary-foreground/15' : 'bg-surface-muted text-muted-foreground',
                        )}
                    >
                        {icon}
                    </span>
                )}
                <div>
                    <p className="text-sm font-medium">{title}</p>
                    {description && (
                        <p
                            className={cn(
                                'text-xs',
                                selected ? 'text-primary-foreground/80' : 'text-muted-foreground',
                            )}
                        >
                            {description}
                        </p>
                    )}
                </div>
            </button>
        )
    }

    // HORIZONTAL — icon left, text middle, check-circle indicator on the right.
    if (variant === 'horizontal') {
        return (
            <button
                {...common}
                className={cn(
                    base,
                    'flex items-center gap-3',
                    selected
                        ? 'border-primary bg-primary/5'
                        : 'border-border hover:border-muted-foreground/40',
                    className,
                )}
            >
                {icon && (
                    <span
                        className={cn(
                            'flex h-10 w-10 shrink-0 items-center justify-center rounded-full transition-colors',
                            selected
                                ? 'bg-primary text-primary-foreground'
                                : 'bg-surface-muted text-muted-foreground',
                        )}
                    >
                        {icon}
                    </span>
                )}
                <div className="min-w-0 flex-1">
                    <p className="text-sm font-medium text-foreground">{title}</p>
                    {description && <p className="text-xs text-muted-foreground">{description}</p>}
                </div>
                <CheckDot selected={selected} />
            </button>
        )
    }

    // PLAIN — no icon; text-forward with a left accent bar + corner check when selected.
    if (variant === 'plain') {
        return (
            <button
                {...common}
                className={cn(
                    base,
                    'overflow-hidden',
                    selected
                        ? 'border-primary bg-primary/5'
                        : 'border-border hover:border-muted-foreground/40',
                    className,
                )}
            >
                {selected && <span className="absolute inset-y-0 left-0 w-1 bg-primary" />}
                <div className="pl-1">
                    <p className="text-sm font-medium text-foreground">{title}</p>
                    {description && <p className="text-xs text-muted-foreground">{description}</p>}
                </div>
                {selected && <CornerCheck />}
            </button>
        )
    }

    // DEFAULT — vertical; icon tile on top; corner check badge.
    return (
        <button
            {...common}
            className={cn(
                base,
                'flex flex-col gap-2',
                selected ? 'border-primary bg-primary/5' : 'border-border hover:border-muted-foreground/40',
                className,
            )}
        >
            {icon && (
                <span
                    className={cn(
                        'flex h-9 w-9 items-center justify-center rounded-lg transition-colors',
                        selected
                            ? 'bg-primary text-primary-foreground'
                            : 'bg-surface-muted text-muted-foreground',
                    )}
                >
                    {icon}
                </span>
            )}
            <div>
                <p className="text-sm font-medium text-foreground">{title}</p>
                {description && <p className="text-xs text-muted-foreground">{description}</p>}
            </div>
            {selected && <CornerCheck />}
        </button>
    )
}
