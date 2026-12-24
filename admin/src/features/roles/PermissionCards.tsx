import {useState} from 'react'
import {useTranslation} from 'react-i18next'
import {ChevronDown, Lock} from 'lucide-react'
import {Checkbox, Input} from '@/components/ui'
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
 * One collapsible card per resource (Filament Shield layout): a select-all toggle
 * and a 4-column grid of actions. `disabledReason` returns why a cell is locked
 * (shown as a tooltip), or '' when it is editable.
 */
export function PermissionCards({
    names,
    selected,
    onChange,
    disabledReason,
    labelFor,
    isProtected,
}: {
    names: string[]
    selected: string[]
    onChange: (next: string[]) => void
    disabledReason: (permission: string) => string
    /** Accessible name of a checkbox: the full permission name. */
    labelFor: (permission: string) => string
    isProtected: (permission: string) => boolean
}) {
    const {t} = useTranslation('roles')
    const [query, setQuery] = useState('')
    const [closed, setClosed] = useState<string[]>([])
    const resourceLabel = (r: string) => t(`resource.${r}`, {defaultValue: r})
    const actionLabel = (p: string) => t(`action.${actionOf(p)}`, {defaultValue: actionOf(p)})
    const q = query.trim().toLowerCase()
    const groups = groupByResource(names, (p) => p).filter(
        ([r]) => !q || r.includes(q) || resourceLabel(r).toLowerCase().includes(q),
    )
    const enabled = (perms: string[]) => perms.filter((p) => !disabledReason(p))
    const allOn = (perms: string[]) =>
        enabled(perms).length > 0 && enabled(perms).every((p) => selected.includes(p))
    const toggle = (perms: string[]) => {
        const e = enabled(perms)
        onChange(allOn(perms) ? selected.filter((p) => !e.includes(p)) : [...new Set([...selected, ...e])])
    }
    const everything = groups.flatMap(([, perms]) => perms)
    // Hidden when nothing in it is editable (read-only roles show no controls).
    const bulk = (perms: string[], label: string) =>
        enabled(perms).length > 0 && (
            <button
                type="button"
                aria-label={label}
                disabled={enabled(perms).length === 0}
                onClick={() => toggle(perms)}
                className="text-sm font-medium text-primary hover:underline disabled:cursor-not-allowed disabled:opacity-50"
            >
                {allOn(perms) ? t('deselectAll') : t('selectAll')}
            </button>
        )

    return (
        <div className="space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-3">
                <Input
                    aria-label={t('searchResource')}
                    placeholder={t('searchResource')}
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    className="max-w-xs"
                />
                {bulk(everything, t('selectEverything'))}
            </div>
            {groups.map(([resource, perms]) => {
                const open = !closed.includes(resource)
                const sorted = [...perms].sort((a, b) => rank(a) - rank(b))
                return (
                    <section key={resource} className="rounded-xl border border-border bg-surface">
                        <button
                            type="button"
                            aria-expanded={open}
                            onClick={() =>
                                setClosed(open ? [...closed, resource] : closed.filter((r) => r !== resource))
                            }
                            className="flex w-full items-center justify-between gap-3 px-4 py-3 text-left"
                        >
                            <span>
                                <span className="block font-semibold text-foreground">
                                    {resourceLabel(resource)}
                                </span>
                                <span className="block text-xs text-muted-foreground">{resource}.*</span>
                            </span>
                            <ChevronDown
                                className={cn('h-4 w-4 transition-transform', open && 'rotate-180')}
                            />
                        </button>
                        {open && (
                            <div className="space-y-3 border-t border-border px-4 py-3">
                                {bulk(perms, t('selectRow', {resource: resourceLabel(resource)}))}
                                <div className="grid gap-x-4 gap-y-2 sm:grid-cols-2 lg:grid-cols-4">
                                    {sorted.map((p) => {
                                        const reason = disabledReason(p)
                                        return (
                                            <span
                                                key={p}
                                                title={reason || undefined}
                                                className="inline-flex items-center gap-1.5"
                                            >
                                                <Checkbox
                                                    aria-label={labelFor(p)}
                                                    label={actionLabel(p)}
                                                    checked={selected.includes(p)}
                                                    disabled={!!reason}
                                                    onChange={(e) =>
                                                        onChange(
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
                                            </span>
                                        )
                                    })}
                                </div>
                            </div>
                        )}
                    </section>
                )
            })}
        </div>
    )
}
