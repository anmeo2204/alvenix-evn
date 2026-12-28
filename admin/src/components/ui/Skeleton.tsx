import {cn} from '@/lib/cn'

export interface SkeletonProps {
    /** Shape preset. `text` is a rounded line; `circle` a round avatar block. */
    variant?: 'text' | 'circle' | 'rect'
    className?: string
}

/** Loading placeholder with a shimmer sweep (`.skeleton` in `_skeleton.scss`). */
export function Skeleton({variant = 'rect', className}: SkeletonProps) {
    return (
        <span
            aria-hidden
            className={cn(
                'skeleton block',
                variant === 'text' && 'h-4 w-full rounded',
                variant === 'circle' && 'aspect-square rounded-full',
                variant === 'rect' && 'rounded-lg',
                className,
            )}
        />
    )
}
