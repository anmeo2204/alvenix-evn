import {useTranslation} from 'react-i18next'
import {Checkbox} from '@/components/ui'
import {groupByResource} from './api'

/** Standard actions (Filament-style) get their own column; anything else lands in "Other". */
const STANDARD = ['list', 'read', 'create', 'update', 'delete', 'restore', 'purge']
const actionOf = (p: string) => p.slice(p.indexOf('.') + 1)

/**
 * Resource × action grid. Each cell is one permission; the row and column
 * headers select every enabled permission in that row or column.
 */
export function PermissionMatrix({
    names,
    selected,
    onChange,
    isDisabled,
    labelFor,
}: {
    names: string[]
    selected: string[]
    onChange: (next: string[]) => void
    isDisabled: (permission: string) => boolean
    /** Accessible name of a permission checkbox (the full permission name). */
    labelFor: (permission: string) => string
}) {
    const {t} = useTranslation('roles')
    const groups = groupByResource(names, (p) => p)
    const columns = STANDARD.filter((a) => names.some((p) => p.includes('.') && actionOf(p) === a))
    const hasOther = names.some((p) => !p.includes('.') || !STANDARD.includes(actionOf(p)))
    const resourceLabel = (r: string) => t(`resource.${r}`, {defaultValue: r})
    const actionLabel = (a: string) => t(`action.${a}`, {defaultValue: a})

    const toggle = (perms: string[], on: boolean) => {
        const enabled = perms.filter((p) => !isDisabled(p))
        onChange(on ? [...new Set([...selected, ...enabled])] : selected.filter((p) => !enabled.includes(p)))
    }
    const bulk = (perms: string[], label: string) => {
        const enabled = perms.filter((p) => !isDisabled(p))
        return (
            <Checkbox
                aria-label={label}
                checked={enabled.length > 0 && enabled.every((p) => selected.includes(p))}
                disabled={enabled.length === 0}
                onChange={(e) => toggle(perms, e.target.checked)}
            />
        )
    }
    const cell = (p: string) => (
        <Checkbox
            aria-label={labelFor(p)}
            checked={selected.includes(p)}
            disabled={isDisabled(p)}
            onChange={(e) => onChange(e.target.checked ? [...selected, p] : selected.filter((v) => v !== p))}
        />
    )
    const head = 'px-3 py-2 text-center text-xs font-semibold uppercase tracking-wider text-muted-foreground'

    return (
        <div className="overflow-x-auto">
            <table className="w-full border-collapse text-sm">
                <thead>
                    <tr className="border-b border-border">
                        <th scope="col" className={`${head} text-left`}>
                            {t('resource')}
                        </th>
                        {columns.map((a) => (
                            <th key={a} scope="col" className={head}>
                                <div className="flex flex-col items-center gap-1">
                                    {actionLabel(a)}
                                    {bulk(
                                        groups.flatMap(([, perms]) => perms.filter((p) => actionOf(p) === a)),
                                        t('selectColumn', {action: actionLabel(a)}),
                                    )}
                                </div>
                            </th>
                        ))}
                        {hasOther && (
                            <th scope="col" className={`${head} text-left`}>
                                {t('other')}
                            </th>
                        )}
                    </tr>
                </thead>
                <tbody>
                    {groups.map(([resource, perms]) => (
                        <tr key={resource} className="border-b border-border last:border-0">
                            <th scope="row" className="px-3 py-2 text-left font-medium">
                                <div className="flex items-center gap-2">
                                    {bulk(perms, t('selectRow', {resource: resourceLabel(resource)}))}
                                    {resourceLabel(resource)}
                                </div>
                            </th>
                            {columns.map((a) => {
                                const p = perms.find((q) => q.includes('.') && actionOf(q) === a)
                                return (
                                    <td key={a} className="px-3 py-2 text-center">
                                        {p ? cell(p) : <span className="text-muted-foreground">–</span>}
                                    </td>
                                )
                            })}
                            {hasOther && (
                                <td className="px-3 py-2">
                                    <div className="flex flex-wrap gap-x-4 gap-y-1">
                                        {perms
                                            .filter(
                                                (p) => !p.includes('.') || !STANDARD.includes(actionOf(p)),
                                            )
                                            .map((p) => (
                                                <span key={p} className="inline-flex items-center gap-1.5">
                                                    {cell(p)}
                                                    <span
                                                        className="text-xs text-muted-foreground"
                                                        aria-hidden
                                                    >
                                                        {actionOf(p)}
                                                    </span>
                                                </span>
                                            ))}
                                    </div>
                                </td>
                            )}
                        </tr>
                    ))}
                </tbody>
            </table>
        </div>
    )
}
