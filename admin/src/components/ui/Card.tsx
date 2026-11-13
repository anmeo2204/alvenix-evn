import type {HTMLAttributes, ReactNode} from 'react'
import {cn} from '@/lib/cn'

interface CardProps extends HTMLAttributes<HTMLDivElement> {
    /** Subtle shadow raise on hover (no layout movement). */
    hover?: boolean
}

export function Card({className, hover = false, ...props}: CardProps) {
    return (
        <div
            className={cn(
                'rounded-xl border border-border bg-surface shadow-sm',
                hover && 'transition-shadow duration-200 hover:shadow-md',
                className,
            )}
            {...props}
        />
    )
}

interface CardHeaderProps extends Omit<HTMLAttributes<HTMLDivElement>, 'title'> {
    title?: ReactNode
    subtitle?: ReactNode
    action?: ReactNode
}

export function CardHeader({title, subtitle, action, className, children, ...props}: CardHeaderProps) {
    return (
        <div
            className={cn(
                'flex items-start justify-between gap-4 px-5 py-4 border-b border-border',
                className,
            )}
            {...props}
        >
            <div>
                {title && <h3 className="text-sm font-semibold text-foreground">{title}</h3>}
                {subtitle && <p className="mt-0.5 text-xs text-muted-foreground">{subtitle}</p>}
                {children}
            </div>
            {action}
        </div>
    )
}

export function CardBody({className, ...props}: HTMLAttributes<HTMLDivElement>) {
    return <div className={cn('p-5', className)} {...props} />
}
