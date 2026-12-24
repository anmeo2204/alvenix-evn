import {Fragment} from 'react'
import {useTranslation} from 'react-i18next'
import {useAuth} from '@/features/identity/useAuth'
import {Card} from '@/components/ui'
import {EmptyState, Table, Td, Th, THead, Tr} from '@/components/DataTable'
import {PageHeader} from '@/layout/PageHeader'
import {RequirePermission, usePermission} from '@/features/identity/PermissionGate'
import {getPermissions, groupByResource} from './api'
import {LoadState} from './shared'
import {useRoleLoad} from './useRoleLoad'
export function PermissionsPage() {
    return (
        <RequirePermission requiredPermission="roles.read">
            <Catalog />
        </RequirePermission>
    )
}
function Catalog() {
    const {t} = useTranslation('roles')
    const can = usePermission()
    const load = useRoleLoad(getPermissions, can('roles.read'), useAuth().permissions)
    return (
        <>
            <PageHeader title={t('permissions')} />
            <Card>
                <p className="border-b border-border px-4 py-3 text-sm text-muted-foreground">
                    {t('catalogNote')}
                </p>
                <LoadState {...load} />
                {!load.loading && load.data?.length === 0 && <EmptyState message={t('noPermissions')} />}
                {!!load.data?.length && (
                    <Table>
                        <THead>
                            <Th>{t('permission')}</Th>
                            <Th>{t('description')}</Th>
                        </THead>
                        <tbody>
                            {groupByResource(load.data, (p) => p.name).map(([resource, items]) => (
                                <Fragment key={resource}>
                                    <tr className="bg-surface-muted">
                                        <th
                                            colSpan={2}
                                            scope="colgroup"
                                            className="px-4 py-2 text-left text-xs font-semibold uppercase tracking-wider text-muted-foreground"
                                        >
                                            {t(`resource.${resource}`, {defaultValue: resource})}
                                        </th>
                                    </tr>
                                    {items.map((p) => (
                                        <Tr key={p.name}>
                                            <Td className="font-medium">{p.name}</Td>
                                            <Td className="text-muted-foreground">{p.description}</Td>
                                        </Tr>
                                    ))}
                                </Fragment>
                            ))}
                        </tbody>
                    </Table>
                )}
            </Card>
        </>
    )
}
