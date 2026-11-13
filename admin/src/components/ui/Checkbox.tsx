import {forwardRef, type InputHTMLAttributes, type ReactNode} from 'react'
import {Check} from 'lucide-react'
import {cn} from '@/lib/cn'

export interface CheckboxProps extends Omit<InputHTMLAttributes<HTMLInputElement>, 'type'> {
    label?: ReactNode
}

/**
 * Token-styled checkbox. The native input is visually hidden (`peer`); the box +
 * checkmark are general siblings, so `peer-checked:` drives their state. The
 * checkmark fades/scales in via CSS transition.
 */
export const Checkbox = forwardRef<HTMLInputElement, CheckboxProps>(
    ({className, label, disabled, ...props}, ref) => (
        <label
            className={cn(
                'inline-flex items-center gap-2 text-sm text-foreground',
                disabled ? 'cursor-not-allowed opacity-50' : 'cursor-pointer',
                className,
            )}
        >
            <span className="relative inline-flex h-[18px] w-[18px] shrink-0">
                <input ref={ref} type="checkbox" disabled={disabled} className="peer sr-only" {...props} />
                <span className="absolute inset-0 rounded-[5px] border border-border bg-surface transition-colors peer-checked:border-primary peer-checked:bg-primary peer-focus-visible:ring-2 peer-focus-visible:ring-ring peer-focus-visible:ring-offset-2 peer-focus-visible:ring-offset-background" />
                <Check
                    className="pointer-events-none absolute inset-0 m-auto h-3 w-3 scale-50 text-primary-foreground opacity-0 transition peer-checked:scale-100 peer-checked:opacity-100"
                    strokeWidth={3}
                    aria-hidden
                />
            </span>
            {label && <span>{label}</span>}
        </label>
    ),
)
Checkbox.displayName = 'Checkbox'
