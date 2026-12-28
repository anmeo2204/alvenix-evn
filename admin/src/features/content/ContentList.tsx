import {useCallback, useState} from 'react'
import {Plus, Trash2} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {Badge, Card, Pagination, Select} from '@/components/ui'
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
import {LoadState} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {flattenTree, getCategoryTree, listTags} from '@/features/taxonomy/api'
import {useLoad} from '@/lib/useLoad'
import {contentStatuses, listContents, statusTone, type ContentQuery} from './api'

export function ContentList() {
    const {t, i18n} = useTranslation('content')
    const can = usePermission()
    const [query, setQuery] = useState<ContentQuery>({page: 1, status: '', category_id: '', tag_id: ''})
    const load = useCallback((signal: AbortSignal) => listContents(query, signal), [query])
    const {data, loading, error, reload} = useLoad(load, can('content.list'))
    // Filter candidates need the taxonomy read permissions; without them the filter is hidden.
    const categories = useLoad(getCategoryTree, can('categories.list'))
    const loadTags = useCallback((signal: AbortSignal) => listTags(1, signal, 100), [])
    const tags = useLoad(loadTags, can('tags.list'))
    const filter = (patch: Partial<ContentQuery>) => setQuery({...query, ...patch, page: 1})
    return (
        <>
            <PageHeader
                title={t('title')}
                action={
                    <div className="flex items-center gap-2">
                        {can('content.restore') && (
                            <ActionLink to="/contents/trash">
                                <Trash2 aria-hidden className="h-3.5 w-3.5" />
                                {t('trash')}
                            </ActionLink>
                        )}
                        {can('content.create') && (
                            <ActionLink to="/contents/new">
                                <Plus aria-hidden className="h-3.5 w-3.5" />
                                {t('new')}
                            </ActionLink>
                        )}
                    </div>
                }
            />
            <Card>
                <Toolbar>
                    <Select
                        aria-label={t('status')}
                        value={query.status}
                        options={[
                            {value: '', label: t('allStatuses')},
                            ...contentStatuses.map((s) => ({value: s, label: t(`status_${s}`)})),
                        ]}
                        onChange={(status) => filter({status})}
                    />
                    {can('categories.list') && (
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
                    {can('tags.list') && (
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
                </Toolbar>
                <LoadState loading={loading} error={error} reload={reload} />
                {data &&
                    (data.items.length === 0 ? (
                        <EmptyState message={t('empty')} />
                    ) : (
                        <Table>
                            <THead>
                                <Th>{t('titleField')}</Th>
                                <Th>{t('status')}</Th>
                                <Th>{t('updated')}</Th>
                                <ActionsTh />
                            </THead>
                            <tbody>
                                {data.items.map((item) => (
                                    <Tr key={item.id} to={`/contents/${item.id}`}>
                                        <Td>
                                            <RowLink to={`/contents/${item.id}`}>{item.title}</RowLink>
                                        </Td>
                                        <Td>
                                            <Badge tone={statusTone[item.status]} variant="dot">
                                                {t(`status_${item.status}`)}
                                            </Badge>
                                        </Td>
                                        <Td className="text-muted-foreground">
                                            {new Date(item.updated_at).toLocaleString(i18n.language)}
                                        </Td>
                                        <Td className="text-right">
                                            <ViewAction to={`/contents/${item.id}`} />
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
