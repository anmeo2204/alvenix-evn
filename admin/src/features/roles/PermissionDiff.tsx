import {Minus, Plus} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {Badge} from '@/components/ui'

/** Groups "content.read" style names by resource, keeping the order they were given in. */
function groupByResource(perms: string[]) {
    const groups = new Map<string, string[]>()
    for (const p of perms) {
        const dot = p.indexOf('.')
        const resource = dot < 0 ? '' : p.slice(0, dot)
        groups.set(resource, [...(groups.get(resource) ?? []), dot < 0 ? p : p.slice(dot + 1)])
    }
    return [...groups]
}

function Section({kind, perms}: {kind: 'added' | 'removed'; perms: string[]}) {
    const {t} = useTranslation('roles')
    if (perms.length === 0) return null
    const added = kind === 'added'
    const Icon = added ? Plus : Minus
    return (
        <section className="space-y-2">
            <h3
                className={`flex items-center gap-1.5 text-sm font-semibold ${added ? 'text-success' : 'text-danger'}`}
            >
                <Icon aria-hidden className="h-4 w-4" />
                {t(added ? 'addedTitle' : 'removedTitle', {count: perms.length})}
            </h3>
            <ul className="space-y-1.5 rounded-lg border border-border bg-surface-muted/40 p-3">
                {groupByResource(perms).map(([resource, actions]) => (
                    <li key={resource} className="flex flex-wrap items-center gap-x-3 gap-y-1">
                        <span className="min-w-28 text-sm font-medium text-foreground">
                            {resource ? t(`resource.${resource}`, {defaultValue: resource}) : '-'}
                        </span>
                        <span className="flex flex-wrap gap-1">
                            {actions.map((a) => (
                                <Badge key={a} tone={added ? 'success' : 'danger'}>
                                    {t(`action.${a}`, {defaultValue: a})}
                                </Badge>
                            ))}
                        </span>
                    </li>
                ))}
            </ul>
        </section>
    )
}

/** Confirmation body for a full permission replacement: what is added, what is removed, what stays. */
export function PermissionDiff({current, next}: {current: string[]; next: string[]}) {
    const {t} = useTranslation('roles')
    const added = next.filter((p) => !current.includes(p))
    const removed = current.filter((p) => !next.includes(p))
    return (
        <div className="space-y-4">
            <p className="text-sm text-muted-foreground">
                {next.length === 0 ? t('emptySet') : t('replaceSummary', {total: next.length})}{' '}
                {t('keptCount', {count: next.length - added.length})}
            </p>
            <Section kind="added" perms={added} />
            <Section kind="removed" perms={removed} />
        </div>
    )
}
