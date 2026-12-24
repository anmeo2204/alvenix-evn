import type {MouseEvent, ReactNode, ThHTMLAttributes, TdHTMLAttributes} from 'react'
import {Link, useNavigate, type LinkProps} from 'react-router-dom'
import {Eye, Inbox} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {cn} from '@/lib/cn'

/** Table styling from the template's BasicTablePage: muted uppercase head, hover rows. */
export function Table({children, className}: {children: ReactNode; className?: string}) {
    // relative: keeps sr-only labels (absolute) inside the scroll box instead of widening the page
    return (
        <div className="relative overflow-x-auto">
            <table className={cn('w-full border-collapse text-left text-sm', className)}>{children}</table>
        </div>
    )
}

export function THead({children}: {children: ReactNode}) {
    return (
        <thead>
            <tr className="border-b border-border text-xs uppercase tracking-wider text-muted-foreground">
                {children}
            </tr>
        </thead>
    )
}

export function Th({className, ...props}: ThHTMLAttributes<HTMLTableCellElement>) {
    return <th className={cn('px-4 py-3 font-semibold', className)} {...props} />
}

/**
 * List row. With `to`, a click anywhere on the row opens the record; clicks on
 * links, buttons and inputs inside keep their own action. Keyboard users reach
 * the record through the row's `RowLink` / `ViewAction`.
 */
export function Tr({children, className, to}: {children: ReactNode; className?: string; to?: string}) {
    const navigate = useNavigate()
    const open = (e: MouseEvent<HTMLTableRowElement>) => {
        if (
            !to ||
            (e.target as HTMLElement).closest('a, button, input, select, textarea, label, [role="menuitem"]')
        )
            return
        // Respect text selection: dragging to copy a value is not a click.
        if (window.getSelection()?.toString()) return
        navigate(to)
    }
    return (
        <tr
            onClick={to ? open : undefined}
            className={cn(
                'border-b border-border transition-colors last:border-0 hover:bg-surface-muted',
                to && 'cursor-pointer',
                className,
            )}
        >
            {children}
        </tr>
    )
}

export function Td({className, ...props}: TdHTMLAttributes<HTMLTableCellElement>) {
    return <td className={cn('px-4 py-3 text-foreground', className)} {...props} />
}

/** Row title link: the primary way to open a record from a list. */
export function RowLink({className, ...props}: LinkProps) {
    return (
        <Link
            className={cn('font-medium text-foreground hover:text-primary hover:underline', className)}
            {...props}
        />
    )
}

/** Right-aligned "Actions" column header. */
export function ActionsTh() {
    const {t} = useTranslation('common')
    return <Th className="w-px whitespace-nowrap text-right">{t('actions')}</Th>
}

/** Icon link that opens the record: the row's "View" action. */
export function ViewAction({to, label}: {to: string; label?: string}) {
    const {t} = useTranslation('common')
    return (
        <Link
            to={to}
            aria-label={label ?? t('view')}
            title={label ?? t('view')}
            className="inline-flex h-8 w-8 items-center justify-center rounded-lg text-muted-foreground transition-colors hover:bg-surface-muted hover:text-primary"
        >
            <Eye aria-hidden className="h-4 w-4" />
        </Link>
    )
}

/** Navigation styled as the primary button (navigation stays a link for a11y). */
export function ActionLink({className, ...props}: LinkProps) {
    return (
        <Link
            className={cn(
                'inline-flex h-8 items-center gap-1.5 rounded-lg bg-primary px-3 text-xs font-medium text-primary-foreground shadow-sm transition-colors hover:bg-primary-hover',
                className,
            )}
            {...props}
        />
    )
}

export function EmptyState({message, action}: {message: string; action?: ReactNode}) {
    return (
        <div className="flex flex-col items-center gap-3 px-4 py-12 text-center">
            <Inbox aria-hidden className="h-10 w-10 text-muted-foreground/60" />
            <p className="text-sm text-muted-foreground">{message}</p>
            {action}
        </div>
    )
}

/** Filters row above a list; wraps on narrow screens. */
export function Toolbar({children}: {children: ReactNode}) {
    return (
        <div className="flex flex-wrap items-end gap-3 border-b border-border p-4 [&>*]:min-w-48">
            {children}
        </div>
    )
}
