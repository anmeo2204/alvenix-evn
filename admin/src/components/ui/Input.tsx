import {forwardRef, type InputHTMLAttributes, type ReactNode} from 'react'
import {cn} from '@/lib/cn'

/** Shared field styling for text-like controls (Input, Textarea, Select). */
export const fieldBase =
    'w-full rounded-lg border border-border bg-surface px-3 text-sm text-foreground placeholder:text-muted-foreground transition-colors ' +
    'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background ' +
    'disabled:pointer-events-none disabled:opacity-50 ' +
    'aria-[invalid=true]:border-danger aria-[invalid=true]:ring-2 aria-[invalid=true]:ring-danger/30'

export type InputSize = 'sm' | 'md' | 'lg'

/** Height / horizontal padding / text size per control size. */
export const INPUT_SIZE: Record<InputSize, {h: string; pad: string; text: string}> = {
    sm: {h: 'h-8', pad: 'px-2.5', text: 'text-xs'},
    md: {h: 'h-10', pad: 'px-3', text: 'text-sm'},
    lg: {h: 'h-12', pad: 'px-3.5', text: 'text-base'},
}

export interface InputProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'prefix'> {
    invalid?: boolean
    inputSize?: InputSize
    /** Text/element addon flush to the left, inside the field border (e.g. "https://"). */
    prefix?: ReactNode
    /** Text/element addon flush to the right (e.g. ".00", a button). */
    suffix?: ReactNode
    /** Icon inside the field at the start. */
    leadingIcon?: ReactNode
    /** Icon inside the field at the end. */
    trailingIcon?: ReactNode
}

const addonSeg = 'flex items-center whitespace-nowrap bg-surface-muted px-3 text-muted-foreground'

export const Input = forwardRef<HTMLInputElement, InputProps>(
    ({className, invalid, inputSize = 'md', prefix, suffix, leadingIcon, trailingIcon, ...props}, ref) => {
        const s = INPUT_SIZE[inputSize]
        const hasGroup = prefix != null || suffix != null || leadingIcon != null || trailingIcon != null

        // Plain input — byte-identical to the original when no addon props are set.
        if (!hasGroup) {
            return (
                <input
                    ref={ref}
                    aria-invalid={invalid || undefined}
                    className={cn(fieldBase, s.h, s.pad, s.text, className)}
                    {...props}
                />
            )
        }

        // Input group: a focus-within wrapper carries the border/ring; the input is borderless.
        return (
            <div
                className={cn(
                    'flex items-stretch overflow-hidden rounded-lg border bg-surface transition-colors',
                    'focus-within:ring-2 focus-within:ring-ring focus-within:ring-offset-2 focus-within:ring-offset-background',
                    invalid ? 'border-danger ring-2 ring-danger/30' : 'border-border',
                    props.disabled && 'pointer-events-none opacity-50',
                    s.h,
                    className,
                )}
            >
                {prefix != null && <span className={cn(addonSeg, 'border-r border-border')}>{prefix}</span>}
                {leadingIcon != null && (
                    <span className="flex items-center pl-3 text-muted-foreground">{leadingIcon}</span>
                )}
                <input
                    ref={ref}
                    aria-invalid={invalid || undefined}
                    className={cn(
                        'h-full w-full min-w-0 bg-transparent text-foreground placeholder:text-muted-foreground focus:outline-none disabled:cursor-not-allowed',
                        s.text,
                        leadingIcon != null ? 'pl-2' : 'pl-3',
                        trailingIcon != null ? 'pr-2' : 'pr-3',
                    )}
                    {...props}
                />
                {trailingIcon != null && (
                    <span className="flex items-center pr-3 text-muted-foreground">{trailingIcon}</span>
                )}
                {suffix != null && <span className={cn(addonSeg, 'border-l border-border')}>{suffix}</span>}
            </div>
        )
    },
)
Input.displayName = 'Input'
