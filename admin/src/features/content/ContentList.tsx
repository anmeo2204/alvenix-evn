import {useCallback, useState} from 'react'
import {Link} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {Badge, Button, Card, CardBody, Select} from '@/components/ui'
import {LoadState} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {flattenTree, getCategoryTree, listTags} from '@/features/taxonomy/api'
import {useLoad} from '@/lib/useLoad'
import {contentStatuses, listContents, type ContentQuery} from './api'

export function ContentList() {
    const {t} = useTranslation('content')
    const can = usePermission()
    const [query, setQuery] = useState<ContentQuery>({page: 1, status: '', category_id: '', tag_id: ''})
    const load = useCallback((signal: AbortSignal) => listContents(query, signal), [query])
    const {data, loading, error, reload} = useLoad(load, can('content.read'))
    // Filter candidates need the taxonomy read permissions; without them the filter is hidden.
    const categories = useLoad(getCategoryTree, can('categories.read'))
    const loadTags = useCallback((signal: AbortSignal) => listTags(1, signal, 100), [])
    const tags = useLoad(loadTags, can('tags.read'))
    const filter = (patch: Partial<ContentQuery>) => setQuery({...query, ...patch, page: 1})
    return (
        <>
            <PageHeader title={t('title')} />
            <Card>
                <CardBody className="space-y-4">
                    {can('content.create') && <Link to="/contents/new">{t('new')}</Link>}
                    <div className="flex flex-wrap gap-3">
                        <Select
                            aria-label={t('status')}
                            value={query.status}
                            options={[
                                {value: '', label: t('allStatuses')},
                                ...contentStatuses.map((s) => ({value: s, label: t(`status_${s}`)})),
                            ]}
                            onChange={(status) => filter({status})}
                        />
                        {can('categories.read') && (
                            <Select
                                aria-label={t('category')}
                                value={query.category_id}
                                options={[
                                    {value: '', label: t('allCategories')},
                                    ...flattenTree(categories.data ?? []).map(({category, depth}) => ({
                                        value: category.id,
                                        label: `${'— '.repeat(depth)}${category.name}`,
                                    })),
                                ]}
                                onChange={(category_id) => filter({category_id})}
                            />
                        )}
                        {can('tags.read') && (
                            <Select
                                aria-label={t('tag')}
                                value={query.tag_id}
                                options={[
                                    {value: '', label: t('allTags')},
                                    ...(tags.data?.items ?? []).map((tag) => ({
                                        value: tag.id,
                                        label: tag.name,
                                    })),
                                ]}
                                onChange={(tag_id) => filter({tag_id})}
                            />
                        )}
                    </div>
                    <LoadState loading={loading} error={error} reload={reload} />
                    {data && (
                        <>
                            {data.items.length === 0 ? (
                                <p>{t('empty')}</p>
                            ) : (
                                <table className="w-full text-left text-sm">
                                    <thead>
                                        <tr>
                                            <th>{t('titleField')}</th>
                                            <th>{t('status')}</th>
                                            <th>{t('updated')}</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {data.items.map((item) => (
                                            <tr key={item.id} className="border-t border-border">
                                                <td className="py-3">
                                                    <Link to={`/contents/${item.id}`}>{item.title}</Link>
                                                </td>
                                                <td>
                                                    <Badge>{t(`status_${item.status}`)}</Badge>
                                                </td>
                                                <td>{item.updated_at}</td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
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
