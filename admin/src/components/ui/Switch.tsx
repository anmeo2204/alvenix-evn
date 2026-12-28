import type {ReactNode} from 'react'
import {motion} from 'motion/react'
import {springSnappy} from '@/lib/motion'
import {cn} from '@/lib/cn'

interface SwitchProps {
    checked: boolean
    onChange: (checked: boolean) => void
    label?: string
    description?: string
    id?: string
    /** Optional leading icon shown before the label (inside the same button). */
    icon?: ReactNode
}

/**
 * Accessible toggle switch. The whole row is a single `role="switch"` button —
 * no nested label/control (which would double-fire the click).
 */
export function Switch({checked, onChange, label, description, id, icon}: SwitchProps) {
    // Base-UI-style toggle: the track flips `justify-content`, and the thumb is a
    // `layout` element so Motion springs it to the new edge automatically.
    const track = (
        <span
            className={cn(
                'flex h-6 w-11 shrink-0 items-center rounded-full px-0.5 transition-colors',
                checked ? 'justify-end bg-primary' : 'justify-start bg-surface-muted',
            )}
        >
            <motion.span
                layout
                variants={{pressed: {scaleX: 1.25}}}
                transition={springSnappy}
                className="h-5 w-5 rounded-full bg-white shadow"
            />
        </span>
    )

    return (
        <motion.button
            type="button"
            role="switch"
            aria-checked={checked}
            id={id}
            onClick={() => onChange(!checked)}
            whileTap="pressed"
            className={cn(
                'flex w-full items-center justify-between gap-4 text-left',
                'rounded-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-surface',
            )}
        >
            {icon || label ? (
                <span className="flex min-w-0 items-center gap-3">
                    {icon && (
                        <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-surface-muted text-muted-foreground">
                            {icon}
                        </span>
                    )}
                    {label && (
                        <span className="min-w-0">
                            <span className="block text-sm font-medium text-foreground">{label}</span>
                            {description && (
                                <span className="block text-xs text-muted-foreground">{description}</span>
                            )}
                        </span>
                    )}
                </span>
            ) : (
                <span className="sr-only">Toggle</span>
            )}
            {track}
        </motion.button>
    )
}
