import {useCallback, useState} from 'react'
import {ArrowLeft} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {Alert, Badge, Button, Card, Modal, Pagination} from '@/components/ui'
import {ActionLink, EmptyState, Table, Td, Th, THead, Tr} from '@/components/DataTable'
import {ApiErrorAlert, LoadState} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {ApiError} from '@/lib/api'
import {useLoad} from '@/lib/useLoad'
import {listDeletedMedia, purgeMedia, restoreMedia, type DeletedMedia} from './api'

export function MediaTrash() {
    const {t, i18n} = useTranslation('media')
    const can = usePermission()
    const canRestore = can('media.restore')
    const [page, setPage] = useState(1)
    const load = useCallback((signal: AbortSignal) => listDeletedMedia(page, signal), [page])
    const {data, loading, error, reload} = useLoad(load, canRestore)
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
            <Card>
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
                <LoadState loading={loading} error={error} reload={reload} />
                {data &&
                    (data.items.length === 0 ? (
                        <EmptyState message={t('trashEmpty')} />
                    ) : (
                        <Table>
                            <THead>
                                <Th>{t('name')}</Th>
                                <Th>{t('kind')}</Th>
                                <Th>{t('deletedAt')}</Th>
                                <Th>{t('retentionUntil')}</Th>
                                <Th>{t('actions')}</Th>
                            </THead>
                            <tbody>
                                {data.items.map((item) => {
                                    const until = item.retention_until && new Date(item.retention_until)
                                    const expired = !until || until.getTime() <= Date.now()
                                    return (
                                        <Tr key={item.id}>
                                            <Td>{item.name}</Td>
                                            <Td>{t(item.kind)}</Td>
                                            <Td className="text-muted-foreground">
                                                {new Date(item.deleted_at).toLocaleString(i18n.language)}
                                            </Td>
                                            <Td className="text-muted-foreground">
                                                {!until || expired ? (
                                                    <Badge tone="warning" variant="dot">
                                                        {t('expired')}
                                                    </Badge>
                                                ) : (
                                                    until.toLocaleString(i18n.language)
                                                )}
                                            </Td>
                                            <Td>
                                                <div className="flex gap-2">
                                                    {canRestore && (
                                                        <Button
                                                            size="sm"
                                                            aria-label={t('restoreLabel', {name: item.name})}
                                                            disabled={busy === item.id || expired}
                                                            onClick={() =>
                                                                void run(
                                                                    item,
                                                                    () => restoreMedia(item.id),
                                                                    t('restored', {name: item.name}),
                                                                    t('restoreBlocked'),
                                                                )
                                                            }
                                                        >
                                                            {t('restore')}
                                                        </Button>
                                                    )}
                                                    {can('media.delete') && (
                                                        <Button
                                                            size="sm"
                                                            tone="danger"
                                                            aria-label={t('purgeLabel', {name: item.name})}
                                                            disabled={busy === item.id}
                                                            onClick={() => setTarget(item)}
                                                        >
                                                            {t('purge')}
                                                        </Button>
                                                    )}
                                                </div>
                                            </Td>
                                        </Tr>
                                    )
                                })}
                            </tbody>
                        </Table>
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
