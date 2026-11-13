import type {LabelHTMLAttributes} from 'react'
import {cn} from '@/lib/cn'

export interface LabelProps extends LabelHTMLAttributes<HTMLLabelElement> {
    /** Show a danger asterisk after the text. */
    required?: boolean
}

export function Label({className, required, children, ...props}: LabelProps) {
    return (
        <label className={cn('mb-1.5 block text-sm font-medium text-foreground', className)} {...props}>
            {children}
            {required && <span className="ml-0.5 text-danger">*</span>}
        </label>
    )
}
