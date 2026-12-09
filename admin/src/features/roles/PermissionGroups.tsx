import type {ReactNode} from 'react'
import {groupByResource} from './api'

export function PermissionGroups<T>({
    items,
    name,
    children,
}: {
    items: T[]
    name: (item: T) => string
    children: (item: T) => ReactNode
}) {
    return (
        <div className="space-y-4">
            {groupByResource(items, name).map(([resource, group]) => (
                <div key={resource} className="space-y-2">
                    <h4 className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                        {resource}
                    </h4>
                    <div className="grid gap-2 sm:grid-cols-2">
                        {group.map((item) => (
                            <div key={name(item)}>{children(item)}</div>
                        ))}
                    </div>
                </div>
            ))}
        </div>
    )
}
