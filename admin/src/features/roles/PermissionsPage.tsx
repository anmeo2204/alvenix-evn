import {useAuth} from '@/features/identity/useAuth'
import {Card, CardBody} from '@/components/ui'
import {PageHeader} from '@/layout/PageHeader'
import {RequirePermission, usePermission} from '@/features/identity/PermissionGate'
import {getPermissions} from './api'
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
    const can = usePermission()
    const load = useRoleLoad(getPermissions, can('roles.read'), useAuth().permissions)
    return (
        <>
            <PageHeader title="Permissions" />
            <Card>
                <CardBody>
                    <p>Read-only permission catalog</p>
                    <LoadState {...load} />
                    {!load.loading && load.data?.length === 0 && <p>No permissions.</p>}
                    <dl>
                        {load.data?.map((p) => (
                            <div key={p.name}>
                                <dt>{p.name}</dt>
                                <dd>{p.description}</dd>
                            </div>
                        ))}
                    </dl>
                </CardBody>
            </Card>
        </>
    )
}
