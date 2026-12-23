import {useId, useRef, type KeyboardEvent, type MouseEvent, type ReactElement, type ReactNode} from 'react'
import {useTranslation} from 'react-i18next'
import {LayoutGrid, List, MoreHorizontal, Search} from 'lucide-react'
import {Button, Checkbox, Dropdown, Input, Select, Skeleton, ToggleGroup} from '@/components/ui'
import {EmptyState} from '@/components/DataTable'
import {cn} from '@/lib/cn'
import type {Media} from './api'
import {MediaThumb} from './MediaThumb'
import {formatSize, type MediaSort, type MediaView} from './mediaView'

/** Auto-fill columns of at least 13rem: the count follows the width, with roomier row/column gaps. */
const gridClass = 'grid grid-cols-[repeat(auto-fill,minmax(13rem,1fr))] gap-x-5 gap-y-6'

/** Search + sort (and optional extra controls) shared by library, trash and picker. */
export function MediaToolbar({
    search,
    onSearch,
    sort,
    onSort,
    children,
}: {
    search: string
    onSearch: (v: string) => void
    sort?: MediaSort
    onSort?: (v: MediaSort) => void
    children?: ReactNode
}) {
    const {t} = useTranslation('media')
    return (
        <div className="space-y-2 border-b border-border p-4">
            <div className="flex flex-wrap items-center gap-3">
                <div className="w-full sm:w-64">
                    <Input
                        type="search"
                        inputSize="sm"
                        aria-label={t('search')}
                        placeholder={t('searchPlaceholder')}
                        leadingIcon={<Search aria-hidden className="h-3.5 w-3.5" />}
                        value={search}
                        onChange={(e) => onSearch(e.target.value)}
                    />
                </div>
                {sort && onSort && (
                    <div className="w-40">
                        <Select
                            size="sm"
                            aria-label={t('sort')}
                            value={sort}
                            options={(['newest', 'oldest', 'name', 'size'] as const).map((v) => ({
                                value: v,
                                label: t(`sort_${v}`),
                            }))}
                            onChange={(v) => onSort(v as MediaSort)}
                        />
                    </div>
                )}
                {children}
            </div>
            <p className="text-xs text-muted-foreground">{t('pageScope')}</p>
        </div>
    )
}

export function ViewToggle({value, onChange}: {value: MediaView; onChange: (v: MediaView) => void}) {
    const {t} = useTranslation('media')
    return (
        <ToggleGroup
            size="sm"
            aria-label={t('view')}
            value={value}
            onChange={(v) => onChange(v as MediaView)}
            options={[
                {
                    value: 'grid',
                    label: <span className="sr-only">{t('viewGrid')}</span>,
                    icon: <LayoutGrid aria-hidden className="h-3.5 w-3.5" />,
                },
                {
                    value: 'list',
                    label: <span className="sr-only">{t('viewList')}</span>,
                    icon: <List aria-hidden className="h-3.5 w-3.5" />,
                },
            ]}
        />
    )
}

export function MediaGridSkeleton({view = 'grid'}: {view?: MediaView}) {
    const {t} = useTranslation('common')
    return (
        <div role="status" aria-busy="true" className={cn('p-4', view === 'grid' ? gridClass : 'space-y-3')}>
            <span className="sr-only">{t('loading')}…</span>
            {Array.from({length: 10}, (_, i) =>
                view === 'grid' ? (
                    <div key={i} className="space-y-2">
                        <Skeleton className="aspect-square w-full" />
                        <Skeleton variant="text" className="w-3/4" />
                    </div>
                ) : (
                    <Skeleton key={i} className="h-14 w-full" />
                ),
            )}
        </div>
    )
}

/** Distinguishes "no files at all" from "filters matched nothing", with a way out of the second. */
export function MediaEmpty({
    filtered,
    message,
    onClear,
}: {
    filtered: boolean
    message: string
    onClear: () => void
}) {
    const {t} = useTranslation('media')
    return filtered ? (
        <EmptyState
            message={t('emptyFiltered')}
            action={
                <Button size="sm" variant="outline" onClick={onClear}>
                    {t('clearFilters')}
                </Button>
            }
        />
    ) : (
        <EmptyState message={message} />
    )
}

export function MediaList({view, children}: {view: MediaView; children: ReactNode}) {
    return (
        <ul className={cn('p-4', view === 'grid' ? gridClass : 'space-y-2')} data-view={view}>
            {children}
        </ul>
    )
}

/** Card (grid) or row (list) shared by library, trash and picker. */
export function MediaCard({
    media: m,
    view = 'grid',
    onOpen,
    onFrameClick,
    select,
    menu,
    meta,
    footer,
    selected,
    badge,
}: {
    media: Media
    view?: MediaView
    /** Makes the file name a button that opens the detail modal (in every mode). */
    onOpen?: () => void
    /** Pointer click anywhere on the card frame (the keyboard uses the name and the checkbox). */
    onFrameClick?: () => void
    select?: {checked: boolean; onChange: (checked: boolean) => void; always: boolean}
    menu?: ReactNode
    meta?: ReactNode
    footer?: ReactNode
    selected?: boolean
    badge?: ReactNode
}) {
    const {t, i18n} = useTranslation('media')
    const list = view === 'list'
    const stop = (e: MouseEvent) => e.stopPropagation()
    const nameClass = 'block w-full truncate text-left text-xs font-medium text-foreground'
    return (
        // The frame click is a pointer shortcut; every action has a keyboard path (name button, checkbox).
        <li
            onClick={onFrameClick}
            className={cn(
                'group relative min-w-0 rounded-lg text-sm',
                onFrameClick && 'cursor-pointer',
                selected && 'ring-2 ring-primary ring-offset-2 ring-offset-background',
                list ? 'flex items-center gap-3 p-1' : 'space-y-1.5',
            )}
        >
            {select && (
                <span onClick={stop} className="absolute left-1.5 top-1.5 z-10">
                    <Checkbox
                        aria-label={t('selectFile', {name: m.name})}
                        checked={select.checked}
                        onChange={(e) => select.onChange(e.target.checked)}
                        className={cn(
                            'rounded bg-surface/80 p-0.5 transition-opacity focus-within:opacity-100 group-hover:opacity-100 [@media(pointer:coarse)]:opacity-100',
                            select.always || select.checked ? 'opacity-100' : 'opacity-0',
                        )}
                    />
                </span>
            )}
            <MediaThumb media={m} className={list ? 'h-14 w-14 shrink-0' : undefined} />
            <div className={cn('flex min-w-0 items-start gap-1', list && 'flex-1')}>
                <div className="min-w-0 flex-1">
                    {onOpen ? (
                        <button
                            type="button"
                            title={m.name}
                            aria-label={t('openDetails', {name: m.name})}
                            onClick={(e) => {
                                stop(e)
                                onOpen()
                            }}
                            className={cn(
                                nameClass,
                                'rounded hover:text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
                            )}
                        >
                            {m.name}
                        </button>
                    ) : (
                        <p className={nameClass} title={m.name}>
                            {m.name}
                        </p>
                    )}
                    <p className="truncate text-xs text-muted-foreground">
                        {t(m.kind)} · {formatSize(m.bytes, i18n.language)}
                    </p>
                    {meta}
                    {badge}
                </div>
                {menu}
            </div>
            {footer}
        </li>
    )
}

/**
 * "..." menu. Portaled (cards sit in clipping containers), so keyboard support is added here:
 * focus moves into the menu on open, arrows move between items, Escape returns focus to the trigger.
 */
export function MediaMenu({
    label,
    children,
    trigger: custom,
    side,
}: {
    label: string
    children: ReactNode
    trigger?: ReactElement<Record<string, unknown>>
    side?: 'top' | 'bottom'
}) {
    const wrap = useRef<HTMLDivElement>(null)
    const panel = `media-menu-${useId().replace(/\W/g, '')}`
    const trigger = () => wrap.current?.querySelector<HTMLElement>('[aria-haspopup]')
    const items = (from: Element) =>
        Array.from(from.closest('[role="menu"]')?.querySelectorAll<HTMLElement>('[role="menuitem"]') ?? [])
    function focusFirst(tries = 10) {
        const first = document.querySelector<HTMLElement>(`.${panel} [role="menuitem"]:not(:disabled)`)
        if (first && getComputedStyle(first).visibility !== 'hidden') first.focus()
        else if (tries > 0) requestAnimationFrame(() => focusFirst(tries - 1))
    }
    function onKeyDown(e: KeyboardEvent) {
        const target = e.target as HTMLElement
        if (e.key === 'Escape') trigger()?.focus()
        else if (e.key === 'ArrowDown' && target === trigger()) {
            e.preventDefault()
            if (target.getAttribute('aria-expanded') === 'true') focusFirst()
        } else if (
            target.getAttribute('role') === 'menuitem' &&
            /^(ArrowDown|ArrowUp|Home|End)$/.test(e.key)
        ) {
            e.preventDefault()
            const list = items(target).filter((i) => !(i as HTMLButtonElement).disabled)
            const at = list.indexOf(target)
            const next =
                e.key === 'Home'
                    ? 0
                    : e.key === 'End'
                      ? list.length - 1
                      : at + (e.key === 'ArrowDown' ? 1 : -1)
            list[(next + list.length) % list.length]?.focus()
        }
    }
    return (
        // The wrapper catches bubbled events from the portaled panel (React bubbles through portals).
        <div
            ref={wrap}
            className="shrink-0"
            onKeyDown={onKeyDown}
            onClick={(e) => {
                const t = e.target as HTMLElement
                if (
                    t.closest('[aria-haspopup]') &&
                    t.closest('[aria-haspopup]')?.getAttribute('aria-expanded') === 'false'
                )
                    requestAnimationFrame(() => focusFirst())
            }}
        >
            <Dropdown
                align="end"
                portal
                side={side}
                className={panel}
                trigger={
                    custom ?? (
                        <Button size="icon-sm" variant="ghost" aria-label={label}>
                            <MoreHorizontal aria-hidden className="h-4 w-4" />
                        </Button>
                    )
                }
            >
                {children}
            </Dropdown>
        </div>
    )
}
