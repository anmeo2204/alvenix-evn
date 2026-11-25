import {useCallback, useState} from 'react'
import {Link} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, Input, Select} from '@/components/ui'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {listUsers, type UserQuery} from './api'
import {useUserLoad} from './useUserLoad'
import {LoadState} from './shared'

export function UsersList() {
    const {t} = useTranslation('users')
    const can = usePermission()
    const [query, setQuery] = useState<UserQuery>({q: '', active: '', page: 1})
    const load = useCallback((signal: AbortSignal) => listUsers(query, signal), [query])
    const {data, loading, error, reload} = useUserLoad(load, can('users.read'))
    return (
        <>
            <PageHeader title={t('title')} />
            <Card>
                <CardBody className="space-y-4">
                    {can('users.manage') && <Link to="/users/new">{t('new')}</Link>}
                    <Input
                        aria-label={t('search')}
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
                    <LoadState loading={loading} error={error} retry={reload} />
                    {data && (
                        <>
                            <p role="status">{t('total', {count: data.pagination.total})}</p>
                            {data.items.length === 0 ? (
                                <p>{t('empty')}</p>
                            ) : (
                                <div className="overflow-x-auto">
                                    <table className="w-full text-left text-sm">
                                        <thead>
                                            <tr>
                                                <th>{t('email')}</th>
                                                <th>{t('status')}</th>
                                                <th>{t('created')}</th>
                                            </tr>
                                        </thead>
                                        <tbody>
                                            {data.items.map((user) => (
                                                <tr key={user.id} className="border-t border-border">
                                                    <td className="py-3">
                                                        <Link to={`/users/${user.id}`}>{user.email}</Link>
                                                    </td>
                                                    <td>{t(user.active ? 'active' : 'inactive')}</td>
                                                    <td>{user.created_at}</td>
                                                </tr>
                                            ))}
                                        </tbody>
                                    </table>
                                </div>
                            )}
                            <nav aria-label={t('pagination')} className="flex items-center gap-3">
                                <Button
                                    disabled={query.page <= 1 || loading}
                                    onClick={() => setQuery({...query, page: query.page - 1})}
                                >
                                    {t('previous')}
                                </Button>
                                <span>
                                    {t('page', {page: query.page, pages: data.pagination.total_pages})}
                                </span>
                                <Button
                                    disabled={query.page >= data.pagination.total_pages || loading}
                                    onClick={() => setQuery({...query, page: query.page + 1})}
                                >
                                    {t('next')}
                                </Button>
                            </nav>
                        </>
                    )}
                </CardBody>
            </Card>
        </>
    )
}
