import {useNavigate} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {Badge, Button, Card} from '@/components/ui'
import {ActionsTh, EmptyState, RowLink, Table, Td, Th, THead, Tr, ViewAction} from '@/components/DataTable'
import {PageHeader} from '@/layout/PageHeader'
import {RequirePermission, usePermission} from '@/features/identity/PermissionGate'
import {useAuth} from '@/features/identity/useAuth'
import {getRoles, rolePath} from './api'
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
    const navigate = useNavigate()
    const load = useRoleLoad(getRoles, can('roles.read'), auth.permissions)
    const roles = load.data
    return (
        <>
            <PageHeader
                title={t('roles')}
                action={
                    can('roles.manage') && (
                        <Button onClick={() => navigate('/roles/new')}>{t('newRole')}</Button>
                    )
                }
            />
            <Card>
                <LoadState {...load} />
                {!load.loading && roles?.length === 0 && <EmptyState message={t('noRoles')} />}
                {!!roles?.length && (
                    <Table>
                        <THead>
                            <Th>{t('role')}</Th>
                            <Th>{t('description')}</Th>
                            <Th>{t('permissionCount')}</Th>
                            <Th>{t('type')}</Th>
                            <ActionsTh />
                        </THead>
                        <tbody>
                            {roles.map((role) => (
                                <Tr key={role.id} to={rolePath(role.id)}>
                                    <Td>
                                        <RowLink to={rolePath(role.id)}>{role.name}</RowLink>
                                    </Td>
                                    <Td className="text-muted-foreground">{role.description || '–'}</Td>
                                    <Td>
                                        {role.name.toLowerCase() === 'developer'
                                            ? t('allPermissions')
                                            : role.permissions.length}
                                    </Td>
                                    <Td>
                                        <Badge tone={role.is_system ? 'primary' : 'neutral'}>
                                            {role.is_system ? t('system') : t('custom')}
                                        </Badge>
                                    </Td>
                                    <Td className="text-right">
                                        <ViewAction to={rolePath(role.id)} />
                                    </Td>
                                </Tr>
                            ))}
                        </tbody>
                    </Table>
                )}
            </Card>
        </>
    )
}
