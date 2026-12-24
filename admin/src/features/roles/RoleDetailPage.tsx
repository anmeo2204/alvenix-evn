import {useCallback} from 'react'
import {useNavigate, useParams} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {Card} from '@/components/ui'
import {EmptyState} from '@/components/DataTable'
import {PageHeader} from '@/layout/PageHeader'
import {RequirePermission, usePermission} from '@/features/identity/PermissionGate'
import {useAuth} from '@/features/identity/useAuth'
import {getAssignments} from '@/features/users/api'
import {getRoles, getPermissions, rolePath} from './api'
import {RoleEditor} from './RoleEditor'
import {LoadState} from './shared'
import {useRoleLoad} from './useRoleLoad'

/** `/roles/:id` (edit) and `/roles/new` (create, `creating`). */
export function RoleDetailPage({creating = false}: {creating?: boolean}) {
    return (
        <RequirePermission requiredPermission="roles.read">
            <Detail creating={creating} />
        </RequirePermission>
    )
}
function Detail({creating}: {creating: boolean}) {
    const {t} = useTranslation('roles')
    const {id} = useParams()
    const navigate = useNavigate()
    const auth = useAuth()
    const can = usePermission()
    // The API has no single-role GET, so the detail reads the list.
    const load = useRoleLoad(getRoles, can('roles.read'), auth.permissions)
    const catalog = useRoleLoad(getPermissions, can('roles.read'), auth.permissions)
    const assignments = useRoleLoad(
        useCallback((signal: AbortSignal) => getAssignments(auth.user!.id, signal), [auth.user]),
        can('users.roles.read'),
    )
    const role = creating ? undefined : load.data?.find((r) => r.id === id)
    const catalogData = !catalog.loading && !catalog.error ? catalog.data : undefined
    const title = role?.name ?? t('newRole')
    return (
        <>
            <PageHeader title={title} breadcrumbs={[{label: t('roles'), to: '/roles'}, {label: title}]} />
            <div className="space-y-6">
                <LoadState {...load} />
                <LoadState {...catalog} />
                {can('users.roles.read') && <LoadState {...assignments} />}
                {creating && can('roles.manage') && (
                    <RoleEditor
                        catalog={catalogData}
                        onCreated={(created) => navigate(rolePath(created.id))}
                        onDeleted={() => {}}
                    />
                )}
                {!creating && load.data && !role && (
                    <Card>
                        <EmptyState message={t('roleNotFound')} />
                    </Card>
                )}
                {role && (
                    <RoleEditor
                        key={role.id}
                        initial={role}
                        catalog={catalogData}
                        held={can('users.roles.read') && assignments.data?.some((r) => r.id === role.id)}
                        onDeleted={() => navigate('/roles')}
                    />
                )}
            </div>
        </>
    )
}
