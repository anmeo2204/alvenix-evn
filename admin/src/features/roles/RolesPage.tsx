import {useCallback, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Badge, Button, Card} from '@/components/ui'
import {EmptyState, Table, Td, Th, THead, Tr} from '@/components/DataTable'
import {PageHeader} from '@/layout/PageHeader'
import {RequirePermission, usePermission} from '@/features/identity/PermissionGate'
import {useAuth} from '@/features/identity/useAuth'
import {getAssignments} from '@/features/users/api'
import {getRoles, getPermissions} from './api'
import {RoleEditor} from './RoleEditor'
import {LoadState} from './shared'
import {useRoleLoad} from './useRoleLoad'

export function RolesPage() {
    return (
        <RequirePermission requiredPermission="roles.read">
            <Roles />
        </RequirePermission>
    )
}
function Roles() {
    const {t} = useTranslation('roles')
    const auth = useAuth()
    const can = usePermission()
    const load = useRoleLoad(getRoles, can('roles.read'), auth.permissions)
    const catalog = useRoleLoad(getPermissions, can('roles.read'), auth.permissions)
    const assignments = useRoleLoad(
        useCallback((signal: AbortSignal) => getAssignments(auth.user!.id, signal), [auth.user]),
        can('users.roles.read'),
    )
    const [creating, setCreating] = useState(false)
    const [selectedId, setSelectedId] = useState<string>()
    const roles = load.data
    const current = roles?.find((r) => r.id === selectedId)?.id ?? roles?.[0]?.id
    const catalogData = !catalog.loading && !catalog.error ? catalog.data : undefined
    return (
        <>
            <PageHeader
                title={t('roles')}
                action={
                    can('roles.manage') && <Button onClick={() => setCreating(true)}>{t('newRole')}</Button>
                }
            />
            <div className="grid gap-6 lg:grid-cols-3">
                <Card className="self-start">
                    <LoadState {...load} />
                    {!load.loading && roles?.length === 0 && <EmptyState message={t('noRoles')} />}
                    {!!roles?.length && (
                        <Table>
                            <THead>
                                <Th>{t('role')}</Th>
                            </THead>
                            <tbody>
                                {roles.map((role) => (
                                    <Tr
                                        key={role.id}
                                        className={role.id === current ? 'bg-surface-muted' : ''}
                                    >
                                        <Td>
                                            <button
                                                type="button"
                                                aria-current={role.id === current && !creating}
                                                className="flex w-full items-center justify-between gap-2 text-left font-medium hover:text-primary"
                                                onClick={() => {
                                                    setCreating(false)
                                                    setSelectedId(role.id)
                                                }}
                                            >
                                                {role.name}
                                                {role.is_system && (
                                                    <Badge tone="neutral">{t('system')}</Badge>
                                                )}
                                            </button>
                                        </Td>
                                    </Tr>
                                ))}
                            </tbody>
                        </Table>
                    )}
                </Card>
                <div className="space-y-6 lg:col-span-2">
                    <LoadState {...catalog} />
                    {can('users.roles.read') && <LoadState {...assignments} />}
                    {creating && (
                        <RoleEditor
                            onCreated={(role) => {
                                setCreating(false)
                                setSelectedId(role.id)
                                load.reload()
                            }}
                            onDeleted={() => {}}
                            catalog={catalogData}
                        />
                    )}
                    {/* Every editor stays mounted so unsaved drafts survive switching roles. */}
                    {roles?.map((role) => (
                        <div key={role.id} className={creating || role.id !== current ? 'hidden' : undefined}>
                            <RoleEditor
                                initial={role}
                                catalog={catalogData}
                                held={
                                    can('users.roles.read') && assignments.data?.some((r) => r.id === role.id)
                                }
                                onDeleted={load.reload}
                            />
                        </div>
                    ))}
                </div>
            </div>
        </>
    )
}
