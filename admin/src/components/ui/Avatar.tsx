import {useState, type ReactNode} from 'react'
import {cn} from '@/lib/cn'

type Size = 'xs' | 'sm' | 'md' | 'lg' | 'xl'
type Status = 'online' | 'away' | 'busy' | 'offline'

const sizes: Record<Size, string> = {
    xs: 'h-6 w-6 text-[10px]',
    sm: 'h-8 w-8 text-xs',
    md: 'h-10 w-10 text-sm',
    lg: 'h-12 w-12 text-base',
    xl: 'h-16 w-16 text-lg',
}

const statusColor: Record<Status, string> = {
    online: 'bg-success',
    away: 'bg-warning',
    busy: 'bg-danger',
    offline: 'bg-muted-foreground',
}

function initials(name: string) {
    return name
        .split(' ')
        .map((p) => p[0])
        .filter(Boolean)
        .slice(0, 2)
        .join('')
        .toUpperCase()
}

export interface AvatarProps {
    src?: string
    name: string
    size?: Size
    status?: Status
    className?: string
}

/** Image avatar with initials fallback (on missing/broken src) + optional presence dot. */
export function Avatar({src, name, size = 'md', status, className}: AvatarProps) {
    const [failed, setFailed] = useState(false)
    const showImg = src && !failed
    return (
        <span className={cn('relative inline-flex shrink-0', className)}>
            {showImg ? (
                <img
                    src={src}
                    alt={name}
                    onError={() => setFailed(true)}
                    loading="lazy"
                    decoding="async"
                    className={cn('rounded-full object-cover', sizes[size])}
                />
            ) : (
                <span
                    aria-label={name}
                    className={cn(
                        'inline-flex items-center justify-center rounded-full bg-primary/15 font-semibold text-primary',
                        sizes[size],
                    )}
                >
                    {initials(name)}
                </span>
            )}
            {status && (
                <span
                    className={cn(
                        'absolute bottom-0 right-0 rounded-full ring-2 ring-surface',
                        size === 'xs' || size === 'sm' ? 'h-2 w-2' : 'h-2.5 w-2.5',
                        statusColor[status],
                    )}
                />
            )}
        </span>
    )
}

export interface AvatarGroupProps {
    /** Max avatars shown before a “+N” chip. */
    max?: number
    size?: Size
    children: ReactNode
    className?: string
}

/** Overlapping avatar stack; overflow collapses into a +N counter. */
export function AvatarGroup({max = 4, size = 'md', children, className}: AvatarGroupProps) {
    const items = Array.isArray(children) ? children.flat() : [children]
    const shown = items.slice(0, max)
    const extra = items.length - shown.length
    return (
        <div className={cn('flex items-center -space-x-2', className)}>
            {shown.map((child, i) => (
                <span key={i} className="inline-flex rounded-full ring-2 ring-surface">
                    {child}
                </span>
            ))}
            {extra > 0 && (
                <span
                    className={cn(
                        'inline-flex items-center justify-center rounded-full bg-surface-muted font-semibold text-muted-foreground ring-2 ring-surface',
                        sizes[size],
                    )}
                >
                    +{extra}
                </span>
            )}
        </div>
    )
}
