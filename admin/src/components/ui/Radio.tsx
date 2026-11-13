import {forwardRef, type InputHTMLAttributes, type ReactNode} from 'react'
import {cn} from '@/lib/cn'

export interface RadioProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type'> {
    label?: ReactNode
}

/** Token-styled radio — same peer pattern as Checkbox, with a filled dot. */
export const Radio = forwardRef<HTMLInputElement, RadioProps>(
    ({className, label, disabled, ...props}, ref) => (
        <label
            className={cn(
                'inline-flex items-center gap-2 text-sm text-foreground',
                disabled ? 'cursor-not-allowed opacity-50' : 'cursor-pointer',
                className,
            )}
        >
            <span className="relative inline-flex h-[18px] w-[18px] shrink-0">
                <input ref={ref} type="radio" disabled={disabled} className="peer sr-only" {...props} />
                <span className="absolute inset-0 rounded-full border border-border bg-surface transition-colors peer-checked:border-primary peer-focus-visible:ring-2 peer-focus-visible:ring-ring peer-focus-visible:ring-offset-2 peer-focus-visible:ring-offset-background" />
                <span className="pointer-events-none absolute inset-0 m-auto h-2 w-2 scale-0 rounded-full bg-primary transition-transform peer-checked:scale-100" />
            </span>
            {label && <span>{label}</span>}
        </label>
    ),
)
Radio.displayName = 'Radio'
