import {ChevronLeft, ChevronRight} from 'lucide-react'
import {Trans, useTranslation} from 'react-i18next'
import {cn} from '@/lib/cn'

/** Visual style: spaced `default` buttons, rounded `pill`s, a joined
 *  `outline` group, or `minimal` prev/next with a "Page X of Y" readout. */
export type PaginationVariant = 'default' | 'pill' | 'outline' | 'minimal'
export type PaginationSize = 'sm' | 'md'

export interface PaginationProps {
    /** Current page (1-based). */
    page: number
    pageCount: number
    onPageChange: (page: number) => void
    /** Sibling pages shown either side of the current one. */
    siblings?: number
    variant?: PaginationVariant
    size?: PaginationSize
    className?: string
}

/** Build the page list with `…` gaps around the current page. */
function pageRange(page: number, pageCount: number, siblings: number): (number | 'gap')[] {
    const range: (number | 'gap')[] = []
    const first = 1
    const last = pageCount
    const start = Math.max(first + 1, page - siblings)
    const end = Math.min(last - 1, page + siblings)
    range.push(first)
    if (start > first + 1) range.push('gap')
    for (let i = start; i <= end; i++) range.push(i)
    if (end < last - 1) range.push('gap')
    if (last > first) range.push(last)
    return range
}

export function Pagination({
    page,
    pageCount,
    onPageChange,
    siblings = 1,
    variant = 'default',
    size = 'md',
    className,
}: PaginationProps) {
    const {t} = useTranslation('common')
    if (pageCount <= 1) return null
    const items = pageRange(page, pageCount, siblings)
    const go = (p: number) => onPageChange(Math.max(1, Math.min(pageCount, p)))

    const dims = size === 'sm' ? 'h-8 min-w-8 px-1.5 text-xs' : 'h-9 min-w-9 px-2 text-sm'
    const joined = variant === 'outline'
    const base = cn(
        'inline-flex items-center justify-center font-medium transition-colors disabled:pointer-events-none disabled:opacity-40',
        dims,
        variant === 'pill' ? 'rounded-full' : joined ? 'rounded-none' : 'rounded-lg',
    )

    const activeClass =
        variant === 'outline' ? 'bg-primary/10 text-primary' : 'bg-primary text-primary-foreground shadow-sm'
    const idleClass = 'text-foreground hover:bg-surface-muted'
    const chevronClass = 'text-muted-foreground hover:bg-surface-muted'

    /* Minimal — chevrons + textual "Page X of Y", no number buttons. */
    if (variant === 'minimal') {
        return (
            <nav aria-label={t('common:pagination')} className={cn('flex items-center gap-3', className)}>
                <button
                    className={cn(base, 'rounded-lg border border-border', chevronClass)}
                    onClick={() => go(page - 1)}
                    disabled={page === 1}
                    aria-label={t('common:prevPage')}
                >
                    <ChevronLeft className="h-4 w-4" />
                </button>
                <span
                    className={cn(
                        'tabular-nums text-muted-foreground',
                        size === 'sm' ? 'text-xs' : 'text-sm',
                    )}
                >
                    <Trans
                        i18nKey="common:pageOf"
                        values={{page, total: pageCount}}
                        components={{b: <span className="font-semibold text-foreground" />}}
                    />
                </span>
                <button
                    className={cn(base, 'rounded-lg border border-border', chevronClass)}
                    onClick={() => go(page + 1)}
                    disabled={page === pageCount}
                    aria-label={t('common:nextPage')}
                >
                    <ChevronRight className="h-4 w-4" />
                </button>
            </nav>
        )
    }

    return (
        <nav
            aria-label={t('common:pagination')}
            className={cn(
                'flex items-center',
                joined
                    ? 'divide-x divide-border overflow-hidden rounded-lg border border-border shadow-sm'
                    : 'gap-1',
                className,
            )}
        >
            <button
                className={cn(base, chevronClass)}
                onClick={() => go(page - 1)}
                disabled={page === 1}
                aria-label={t('common:prevPage')}
            >
                <ChevronLeft className="h-4 w-4" />
            </button>
            {items.map((it, i) =>
                it === 'gap' ? (
                    <span
                        key={`gap-${i}`}
                        className={cn(
                            'text-muted-foreground',
                            joined ? cn(base, 'pointer-events-none') : 'px-1',
                        )}
                    >
                        …
                    </span>
                ) : (
                    <button
                        key={it}
                        onClick={() => go(it)}
                        aria-current={it === page ? 'page' : undefined}
                        className={cn(base, it === page ? activeClass : idleClass)}
                    >
                        {it}
                    </button>
                ),
            )}
            <button
                className={cn(base, chevronClass)}
                onClick={() => go(page + 1)}
                disabled={page === pageCount}
                aria-label={t('common:nextPage')}
            >
                <ChevronRight className="h-4 w-4" />
            </button>
        </nav>
    )
}
