import {useState} from 'react'
import {Star} from 'lucide-react'
import {cn} from '@/lib/cn'

export interface RatingProps {
    value: number
    onChange?: (value: number) => void
    /** Number of stars. */
    max?: number
    readOnly?: boolean
    size?: 'sm' | 'md' | 'lg'
    /** Clicking the current value again resets to 0. */
    clearable?: boolean
    'aria-label'?: string
    className?: string
}

const SIZE: Record<NonNullable<RatingProps['size']>, string> = {
    sm: 'h-4 w-4',
    md: 'h-5 w-5',
    lg: 'h-6 w-6',
}

/** Star rating — interactive (with hover preview) or read-only. Token-coloured, i18n-agnostic. */
export function Rating({
    value,
    onChange,
    max = 5,
    readOnly,
    size = 'md',
    clearable,
    'aria-label': ariaLabel,
    className,
}: RatingProps) {
    const [hover, setHover] = useState<number | null>(null)
    const interactive = !readOnly && !!onChange
    const shown = hover ?? value

    return (
        <div
            role={interactive ? 'radiogroup' : 'img'}
            aria-label={ariaLabel}
            className={cn('inline-flex items-center gap-0.5', className)}
        >
            {Array.from({length: max}, (_, i) => i + 1).map((n) => (
                <button
                    key={n}
                    type="button"
                    disabled={!interactive}
                    role={interactive ? 'radio' : undefined}
                    aria-checked={interactive ? value === n : undefined}
                    aria-label={`${n}`}
                    onMouseEnter={() => interactive && setHover(n)}
                    onMouseLeave={() => interactive && setHover(null)}
                    onClick={() => interactive && onChange?.(clearable && value === n ? 0 : n)}
                    className={cn(
                        'transition-transform',
                        interactive ? 'cursor-pointer hover:scale-110' : 'cursor-default',
                    )}
                >
                    <Star
                        className={cn(SIZE[size], n <= shown ? 'fill-warning text-warning' : 'text-border')}
                    />
                </button>
            ))}
        </div>
    )
}
