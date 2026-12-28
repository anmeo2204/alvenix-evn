import {useCallback, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Plus} from 'lucide-react'
import {Badge, Card, Input, Pagination, Select} from '@/components/ui'
import {
    ActionLink,
    ActionsTh,
    EmptyState,
    RowLink,
    THead,
    Table,
    Td,
    Th,
    Toolbar,
    Tr,
    ViewAction,
} from '@/components/DataTable'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {listUsers, type UserQuery} from './api'
import {useUserLoad} from './useUserLoad'
import {LoadState} from './shared'

export function UsersList() {
    const {t, i18n} = useTranslation('users')
    const can = usePermission()
    const [query, setQuery] = useState<UserQuery>({q: '', active: '', page: 1})
    const load = useCallback((signal: AbortSignal) => listUsers(query, signal), [query])
    const {data, loading, error, reload} = useUserLoad(load, can('users.read'))
    return (
        <>
            <PageHeader
                title={t('title')}
                action={
                    can('users.manage') && (
                        <ActionLink to="/users/new">
                            <Plus aria-hidden className="h-3.5 w-3.5" />
                            {t('new')}
                        </ActionLink>
                    )
                }
            />
            <Card>
                <Toolbar>
                    <Input
                        aria-label={t('search')}
                        placeholder={t('search')}
                        value={query.q}
                        onChange={(e) => setQuery({...query, q: e.target.value, page: 1})}
                    />
                    {can('users.read') && (
                        <Select
                            aria-label={t('status')}
                            value={query.active}
                            options={[
                                {value: '', label: t('all')},
                                {value: 'true', label: t('active')},
                                {value: 'false', label: t('inactive')},
                            ]}
                            onChange={(active) => setQuery({...query, active, page: 1})}
                        />
                    )}
                </Toolbar>
                <LoadState loading={loading} error={error} retry={reload} />
                {data &&
                    (data.items.length === 0 ? (
                        <EmptyState message={t('empty')} />
                    ) : (
                        <Table>
                            <THead>
                                <Th>{t('email')}</Th>
                                <Th>{t('status')}</Th>
                                <Th>{t('created')}</Th>
                                <ActionsTh />
                            </THead>
                            <tbody>
                                {data.items.map((user) => (
                                    <Tr key={user.id} to={`/users/${user.id}`}>
                                        <Td>
                                            <RowLink to={`/users/${user.id}`}>{user.email}</RowLink>
                                        </Td>
                                        <Td>
                                            <Badge tone={user.active ? 'success' : 'neutral'} variant="dot">
                                                {t(user.active ? 'active' : 'inactive')}
                                            </Badge>
                                        </Td>
                                        <Td className="text-muted-foreground">
                                            {new Date(user.created_at).toLocaleString(i18n.language)}
                                        </Td>
                                        <Td className="text-right">
                                            <ViewAction to={`/users/${user.id}`} />
                                        </Td>
                                    </Tr>
                                ))}
                            </tbody>
                        </Table>
                    ))}
                {data && (
                    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border px-4 py-3">
                        <p role="status" className="text-sm text-muted-foreground">
                            {t('total', {count: data.pagination.total})}
                        </p>
                        <Pagination
                            page={query.page}
                            pageCount={data.pagination.total_pages}
                            onPageChange={(page) => !loading && setQuery({...query, page})}
                        />
                    </div>
                )}
            </Card>
        </>
    )
}
