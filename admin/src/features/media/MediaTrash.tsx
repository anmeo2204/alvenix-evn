import {useCallback, useState} from 'react'
import {ArrowLeft} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {Alert, Badge, Button, Card, DropdownItem, Modal, Pagination} from '@/components/ui'
import {ActionLink} from '@/components/DataTable'
import {ApiErrorAlert} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {ApiError} from '@/lib/api'
import {useLoad} from '@/lib/useLoad'
import {MediaCard, MediaEmpty, MediaGridSkeleton, MediaList, MediaMenu, MediaToolbar} from './MediaParts'
import {viewMedia, type MediaSort} from './mediaView'
import {listDeletedMedia, purgeMedia, restoreMedia, type DeletedMedia} from './api'

export function MediaTrash() {
    const {t, i18n} = useTranslation('media')
    const {t: tc} = useTranslation('common')
    const can = usePermission()
    const canRestore = can('media.restore')
    const [page, setPage] = useState(1)
    const load = useCallback((signal: AbortSignal) => listDeletedMedia(page, signal), [page])
    const {data, loading, error, reload} = useLoad(load, canRestore)
    const [search, setSearch] = useState('')
    const [sort, setSort] = useState<MediaSort>('newest')
    const items = data && viewMedia(data.items, search, sort)
    const [busy, setBusy] = useState<string>()
    const [target, setTarget] = useState<DeletedMedia>()
    const [actionError, setActionError] = useState<unknown>()
    const [blocked, setBlocked] = useState('')
    const [notice, setNotice] = useState('')

    async function run(item: DeletedMedia, action: () => Promise<unknown>, done: string, conflict: string) {
        setBusy(item.id)
        setActionError(undefined)
        setBlocked('')
        setNotice('')
        try {
            await action()
            setNotice(done)
        } catch (e) {
            if (e instanceof ApiError && e.status === 409) setBlocked(conflict)
            else setActionError(e)
        } finally {
            setBusy(undefined)
            // The page may now be empty (last row gone, or 404 because it left the trash): step back.
            if (data && data.items.length === 1 && page > 1) setPage(page - 1)
            else reload()
        }
    }
    const purge = () => {
        const item = target
        setTarget(undefined)
        if (item) void run(item, () => purgeMedia(item.id), '', t('purgeBlocked'))
    }

    return (
        <>
            <PageHeader
                title={t('trashTitle')}
                action={
                    <ActionLink to="/media">
                        <ArrowLeft aria-hidden className="h-3.5 w-3.5" />
                        {t('backToMedia')}
                    </ActionLink>
                }
            />
            <p className="mb-4 text-sm text-muted-foreground">{t('trashDescription')}</p>
            <Card>
                <MediaToolbar search={search} onSearch={setSearch} sort={sort} onSort={setSort} />
                {notice && (
                    <Alert tone="success">
                        <p role="status">{notice}</p>
                    </Alert>
                )}
                {blocked && (
                    <Alert tone="danger">
                        <p>{blocked}</p>
                    </Alert>
                )}
                <ApiErrorAlert error={actionError} />
                <ApiErrorAlert
                    error={error}
                    action={
                        <Button size="sm" variant="outline" onClick={reload}>
                            {tc('retry')}
                        </Button>
                    }
                />
                {loading && !data && <MediaGridSkeleton />}
                {items &&
                    (items.length === 0 ? (
                        <MediaEmpty
                            filtered={!!search.trim()}
                            message={t('trashEmpty')}
                            onClear={() => setSearch('')}
                        />
                    ) : (
                        <MediaList view="grid">
                            {items.map((item) => {
                                const until = item.retention_until && new Date(item.retention_until)
                                const expired = !until || until.getTime() <= Date.now()
                                const name = <span className="sr-only"> {item.name}</span>
                                return (
                                    <MediaCard
                                        key={item.id}
                                        media={item}
                                        meta={
                                            <p className="truncate text-xs text-muted-foreground">
                                                {t('deletedAt')}:{' '}
                                                {new Date(item.deleted_at).toLocaleDateString(i18n.language)}
                                            </p>
                                        }
                                        badge={
                                            expired ? (
                                                <Badge tone="warning" variant="dot">
                                                    {t('expired')}
                                                </Badge>
                                            ) : (
                                                <p className="truncate text-xs text-muted-foreground">
                                                    {t('retentionUntil')}:{' '}
                                                    {until.toLocaleString(i18n.language)}
                                                </p>
                                            )
                                        }
                                        menu={
                                            (canRestore || can('media.delete')) && (
                                                <MediaMenu label={t('actionsFor', {name: item.name})}>
                                                    {canRestore && (
                                                        <DropdownItem
                                                            disabled={busy === item.id || expired}
                                                            onSelect={() =>
                                                                void run(
                                                                    item,
                                                                    () => restoreMedia(item.id),
                                                                    t('restored', {name: item.name}),
                                                                    t('restoreBlocked'),
                                                                )
                                                            }
                                                        >
                                                            {t('restore')}
                                                            {name}
                                                        </DropdownItem>
                                                    )}
                                                    {can('media.delete') && (
                                                        <DropdownItem
                                                            tone="danger"
                                                            disabled={busy === item.id}
                                                            onSelect={() => setTarget(item)}
                                                        >
                                                            {t('purge')}
                                                            {name}
                                                        </DropdownItem>
                                                    )}
                                                </MediaMenu>
                                            )
                                        }
                                    />
                                )
                            })}
                        </MediaList>
                    ))}
                {data && (
                    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border px-4 py-3">
                        <p role="status" className="text-sm text-muted-foreground">
                            {t('total', {count: data.pagination.total})}
                        </p>
                        <Pagination
                            page={page}
                            pageCount={data.pagination.total_pages}
                            onPageChange={(next) => !loading && setPage(next)}
                        />
                    </div>
                )}
            </Card>
            <Modal
                open={!!target}
                title={t('purgeTitle')}
                onClose={() => setTarget(undefined)}
                footer={
                    <>
                        <Button variant="outline" onClick={() => setTarget(undefined)}>
                            {t('cancel')}
                        </Button>
                        <Button tone="danger" variant="solid" onClick={purge}>
                            {t('confirm')}
                        </Button>
                    </>
                }
            >
                <p>{t('purgeConfirm', {name: target?.name})}</p>
            </Modal>
        </>
    )
}
