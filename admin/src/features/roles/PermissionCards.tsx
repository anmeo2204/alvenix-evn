import {useState, type ReactNode} from 'react'
import {useTranslation} from 'react-i18next'
import {ChevronDown, ChevronsDownUp, ChevronsUpDown, Lock} from 'lucide-react'
import {Badge, Checkbox, Input} from '@/components/ui'
import {cn} from '@/lib/cn'
import {groupByResource} from './api'

/** Filament Shield order: standard actions first, then optional ones, then module-specific. */
const ORDER = [
    'list',
    'read',
    'create',
    'update',
    'delete',
    'delete_any',
    'restore',
    'restore_any',
    'purge',
    'purge_any',
    'replicate',
    'reorder',
]
const actionOf = (p: string) => (p.includes('.') ? p.slice(p.indexOf('.') + 1) : p)
const rank = (p: string) => {
    const i = ORDER.indexOf(actionOf(p))
    return i < 0 ? ORDER.length : i
}

/**
 * Filament Shield layout: one card per resource with a select-all toggle and a
 * grid of actions, under a sticky toolbar (search, select all, expand/collapse,
 * counter, `toolbar` slot). `disabledReason` returns why a cell is locked
 * (tooltip), or '' when editable. `readOnly` renders the catalog without inputs.
 */
export function PermissionCards({
    names,
    selected = [],
    original,
    onChange,
    disabledReason = () => 'readOnly',
    labelFor = (p) => p,
    isProtected = () => false,
    describe,
    readOnly = false,
    toolbar,
}: {
    names: string[]
    selected?: string[]
    /** Saved selection; cells that differ get a change marker. */
    original?: string[]
    onChange?: (next: string[]) => void
    disabledReason?: (permission: string) => string
    /** Accessible name of a checkbox: the full permission name. */
    labelFor?: (permission: string) => string
    isProtected?: (permission: string) => boolean
    describe?: (permission: string) => string
    readOnly?: boolean
    toolbar?: ReactNode
}) {
    const {t} = useTranslation('roles')
    const [query, setQuery] = useState('')
    const [closed, setClosed] = useState<string[]>([])
    const resourceLabel = (r: string) => t(`resource.${r}`, {defaultValue: r})
    const actionLabel = (p: string) => t(`action.${actionOf(p)}`, {defaultValue: actionOf(p)})
    const q = query.trim().toLowerCase()
    const all = groupByResource(names, (p) => p)
    const groups = all.filter(([r]) => !q || r.includes(q) || resourceLabel(r).toLowerCase().includes(q))
    const enabled = (perms: string[]) => (readOnly ? [] : perms.filter((p) => !disabledReason(p)))
    const allOn = (perms: string[]) =>
        enabled(perms).length > 0 && enabled(perms).every((p) => selected.includes(p))
    const toggle = (perms: string[]) => {
        const e = enabled(perms)
        onChange?.(allOn(perms) ? selected.filter((p) => !e.includes(p)) : [...new Set([...selected, ...e])])
    }
    const changed = (p: string) => original !== undefined && original.includes(p) !== selected.includes(p)
    // Hidden when nothing in it is editable (read-only roles show no controls).
    const bulk = (perms: string[], label: string) =>
        enabled(perms).length > 0 && (
            <button
                type="button"
                aria-label={label}
                onClick={() => toggle(perms)}
                className="text-sm font-medium text-primary hover:underline"
            >
                {allOn(perms) ? t('deselectAll') : t('selectAll')}
            </button>
        )
    const allOpen = closed.length === 0
    const visible = groups.flatMap(([, perms]) => perms)

    return (
        <div className="space-y-4">
            <div className="permission-toolbar sticky z-10 -mx-1 flex flex-wrap items-center gap-3 rounded-xl border border-border bg-surface/95 px-3 py-2 backdrop-blur">
                <Input
                    aria-label={t('searchResource')}
                    placeholder={t('searchResource')}
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    className="w-56"
                />
                {bulk(visible, t('selectEverything'))}
                {!readOnly && (
                    <span className="text-sm text-muted-foreground" aria-live="polite">
                        {t('selectedCount', {
                            count: selected.filter((p) => names.includes(p)).length,
                            total: names.length,
                        })}
                    </span>
                )}
                <div className="ml-auto flex items-center gap-2">
                    {!readOnly && (
                        <button
                            type="button"
                            aria-expanded={allOpen}
                            onClick={() => setClosed(allOpen ? all.map(([r]) => r) : [])}
                            className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
                        >
                            {allOpen ? (
                                <ChevronsDownUp className="h-4 w-4" />
                            ) : (
                                <ChevronsUpDown className="h-4 w-4" />
                            )}
                            {allOpen ? t('collapseAll') : t('expandAll')}
                        </button>
                    )}
                    {toolbar}
                </div>
            </div>
            {groups.length === 0 && <p className="text-sm text-muted-foreground">{t('noResourceMatch')}</p>}
            {!readOnly && (
                <p className="flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted-foreground">
                    <span className="inline-flex items-center gap-1.5">
                        <Lock aria-hidden className="h-3.5 w-3.5" />
                        {t('protectedHint')}
                    </span>
                    <span className="inline-flex items-center gap-1.5">
                        <span aria-hidden className="h-1.5 w-1.5 rounded-full bg-warning" />
                        {t('unsaved')}
                    </span>
                </p>
            )}
            <div className="space-y-4">
                {groups.map(([resource, perms]) => {
                    // The read-only catalog has no controls at all: cards always open.
                    const open = readOnly || !closed.includes(resource)
                    const sorted = [...perms].sort((a, b) => rank(a) - rank(b))
                    const on = perms.filter((p) => selected.includes(p)).length
                    return (
                        <section key={resource} className="rounded-xl border border-border bg-surface">
                            <Header
                                readOnly={readOnly}
                                open={open}
                                onToggle={() =>
                                    setClosed(
                                        open ? [...closed, resource] : closed.filter((r) => r !== resource),
                                    )
                                }
                            >
                                <span>
                                    <span className="block font-semibold text-foreground">
                                        {resourceLabel(resource)}
                                    </span>
                                    <span className="block text-xs text-muted-foreground">{resource}.*</span>
                                </span>
                                <span className="flex items-center gap-2">
                                    <Badge tone={on ? 'primary' : 'neutral'}>
                                        {readOnly ? perms.length : `${on}/${perms.length}`}
                                    </Badge>
                                    {!readOnly && (
                                        <ChevronDown
                                            className={cn(
                                                'h-4 w-4 transition-transform',
                                                open && 'rotate-180',
                                            )}
                                        />
                                    )}
                                </span>
                            </Header>
                            {open && (
                                <div className="space-y-3 border-t border-border px-4 py-3">
                                    {bulk(perms, t('selectRow', {resource: resourceLabel(resource)}))}
                                    <div
                                        className={cn(
                                            'grid gap-x-4 gap-y-2',
                                            readOnly ? 'md:grid-cols-2' : 'sm:grid-cols-2 lg:grid-cols-4',
                                        )}
                                    >
                                        {sorted.map((p) =>
                                            readOnly ? (
                                                <div
                                                    key={p}
                                                    className="flex flex-wrap items-baseline gap-x-2 text-sm"
                                                >
                                                    <span className="font-medium text-foreground">
                                                        {actionLabel(p)}
                                                    </span>
                                                    <code className="text-xs text-muted-foreground">{p}</code>
                                                    {describe && (
                                                        <span className="w-full text-muted-foreground">
                                                            {describe(p)}
                                                        </span>
                                                    )}
                                                </div>
                                            ) : (
                                                <span
                                                    key={p}
                                                    title={disabledReason(p) || undefined}
                                                    className="inline-flex items-center gap-1.5"
                                                >
                                                    <Checkbox
                                                        aria-label={labelFor(p)}
                                                        label={actionLabel(p)}
                                                        checked={selected.includes(p)}
                                                        disabled={!!disabledReason(p)}
                                                        onChange={(e) =>
                                                            onChange?.(
                                                                e.target.checked
                                                                    ? [...selected, p]
                                                                    : selected.filter((v) => v !== p),
                                                            )
                                                        }
                                                    />
                                                    {isProtected(p) && (
                                                        <Lock
                                                            className="h-3.5 w-3.5 text-muted-foreground"
                                                            aria-label={t('protectedHint')}
                                                        />
                                                    )}
                                                    {changed(p) && (
                                                        <span
                                                            className="h-1.5 w-1.5 rounded-full bg-warning"
                                                            aria-label={t('unsaved')}
                                                            title={t('unsaved')}
                                                        />
                                                    )}
                                                </span>
                                            ),
                                        )}
                                    </div>
                                </div>
                            )}
                        </section>
                    )
                })}
            </div>
        </div>
    )
}

function Header({
    readOnly,
    open,
    onToggle,
    children,
}: {
    readOnly: boolean
    open: boolean
    onToggle: () => void
    children: ReactNode
}) {
    const className = 'flex w-full items-center justify-between gap-3 px-4 py-3 text-left'
    if (readOnly) return <div className={className}>{children}</div>
    return (
        <button type="button" aria-expanded={open} onClick={onToggle} className={className}>
            {children}
        </button>
    )
}
