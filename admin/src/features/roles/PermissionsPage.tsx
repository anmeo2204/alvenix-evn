import {useTranslation} from 'react-i18next'
import {useAuth} from '@/features/identity/useAuth'
import {Card} from '@/components/ui'
import {EmptyState} from '@/components/DataTable'
import {PageHeader} from '@/layout/PageHeader'
import {RequirePermission, usePermission} from '@/features/identity/PermissionGate'
import {getPermissions} from './api'
import {PermissionCards} from './PermissionCards'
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
                    <div className="p-4">
                        <PermissionCards
                            readOnly
                            names={load.data.map((p) => p.name)}
                            describe={(name) => load.data?.find((p) => p.name === name)?.description ?? ''}
                        />
                    </div>
                )}
            </Card>
        </>
    )
}
