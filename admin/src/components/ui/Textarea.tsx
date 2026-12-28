import {forwardRef, type TextareaHTMLAttributes} from 'react'
import {fieldBase, type InputSize} from './Input'
import {cn} from '@/lib/cn'

const TEXTAREA_SIZE: Record<InputSize, string> = {
    sm: 'min-h-[64px] py-1.5 text-xs',
    md: 'min-h-[80px] py-2 text-sm',
    lg: 'min-h-[96px] py-2.5 text-base',
}

export interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
    invalid?: boolean
    inputSize?: InputSize
}

export const Textarea = forwardRef<HTMLTextAreaElement, TextareaProps>(
    ({className, invalid, inputSize = 'md', rows = 4, ...props}, ref) => (
        <textarea
            ref={ref}
            rows={rows}
            aria-invalid={invalid || undefined}
            className={cn(fieldBase, 'resize-y leading-relaxed', TEXTAREA_SIZE[inputSize], className)}
            {...props}
        />
    ),
)
Textarea.displayName = 'Textarea'
