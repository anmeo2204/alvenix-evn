import type {ReactNode} from 'react'
import {Label} from './Label'
import {cn} from '@/lib/cn'

export interface FieldProps {
    label?: ReactNode
    htmlFor?: string
    required?: boolean
    /** Helper text shown below the control (hidden when `error` is set). */
    hint?: ReactNode
    /** Error text; when set it replaces the hint and colours danger. */
    error?: ReactNode
    className?: string
    children: ReactNode
}

/** Label + control + hint/error wrapper for consistent form rows. */
export function Field({label, htmlFor, required, hint, error, className, children}: FieldProps) {
    return (
        <div className={className}>
            {label && (
                <Label htmlFor={htmlFor} required={required}>
                    {label}
                </Label>
            )}
            {children}
            {(error || hint) && (
                <p className={cn('mt-1 text-xs', error ? 'text-danger' : 'text-muted-foreground')}>
                    {error || hint}
                </p>
            )}
        </div>
    )
}
