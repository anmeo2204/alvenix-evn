import {useCallback, useState} from 'react'
import {ArrowLeft} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {Alert, Badge, Button, Card, Modal, Pagination} from '@/components/ui'
import {ActionLink, ActionsTh, EmptyState, Table, Td, Th, THead, Tr} from '@/components/DataTable'
import {ApiErrorAlert, LoadState} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {ApiError} from '@/lib/api'
import {useLoad} from '@/lib/useLoad'
import {listDeletedContents, purgeContent, statusTone, undeleteContent, type DeletedContent} from './api'

export function ContentTrash() {
    const {t, i18n} = useTranslation('content')
    const can = usePermission()
    const allowed = can('content.restore')
    const [page, setPage] = useState(1)
    const load = useCallback((signal: AbortSignal) => listDeletedContents(page, signal), [page])
    const {data, loading, error, reload} = useLoad(load, allowed)
    const [busy, setBusy] = useState<string>()
    const [target, setTarget] = useState<DeletedContent>()
    const [actionError, setActionError] = useState<unknown>()
    const [blocked, setBlocked] = useState(false)
    const [notice, setNotice] = useState('')

    async function run(item: DeletedContent, action: () => Promise<unknown>, done?: string) {
        setBusy(item.id)
        setActionError(undefined)
        setBlocked(false)
        setNotice('')
        try {
            await action()
            if (done) setNotice(done)
        } catch (e) {
            if (e instanceof ApiError && e.status === 409) setBlocked(true)
            else setActionError(e)
        } finally {
            setBusy(undefined)
            // Page may now be empty (last row gone, or 404 because it left the trash): step back.
            if (data && data.items.length === 1 && page > 1) setPage(page - 1)
            else reload()
        }
    }
    const purge = () => {
        const item = target
        setTarget(undefined)
        if (item) void run(item, () => purgeContent(item.id))
    }

    return (
        <>
            <PageHeader
                title={t('trashTitle')}
                action={
                    <ActionLink to="/contents">
                        <ArrowLeft aria-hidden className="h-3.5 w-3.5" />
                        {t('backToContent')}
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
                        <p>{t('purgeBlocked')}</p>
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
                                <Th>{t('titleField')}</Th>
                                <Th>{t('status')}</Th>
                                <Th>{t('deletedAt')}</Th>
                                <ActionsTh />
                            </THead>
                            <tbody>
                                {data.items.map((item) => (
                                    <Tr key={item.id}>
                                        <Td>{item.title}</Td>
                                        <Td>
                                            <Badge tone={statusTone[item.status]} variant="dot">
                                                {t(`status_${item.status}`)}
                                            </Badge>
                                        </Td>
                                        <Td className="text-muted-foreground">
                                            {new Date(item.deleted_at).toLocaleString(i18n.language)}
                                        </Td>
                                        <Td className="text-right">
                                            {allowed && (
                                                <div className="flex justify-end gap-2">
                                                    <Button
                                                        size="sm"
                                                        aria-label={t('restoreLabel', {title: item.title})}
                                                        disabled={busy === item.id}
                                                        onClick={() =>
                                                            void run(
                                                                item,
                                                                () => undeleteContent(item.id),
                                                                t('restored', {title: item.title}),
                                                            )
                                                        }
                                                    >
                                                        {t('restore')}
                                                    </Button>
                                                    {can('content.purge') && (
                                                        <Button
                                                            size="sm"
                                                            tone="danger"
                                                            aria-label={t('purgeLabel', {title: item.title})}
                                                            disabled={busy === item.id}
                                                            onClick={() => setTarget(item)}
                                                        >
                                                            {t('purge')}
                                                        </Button>
                                                    )}
                                                </div>
                                            )}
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
                        <Button onClick={() => setTarget(undefined)}>{t('cancel')}</Button>
                        <Button tone="danger" variant="solid" onClick={purge}>
                            {t('confirm')}
                        </Button>
                    </>
                }
            >
                <p>{t('purgeConfirm', {title: target?.title})}</p>
            </Modal>
        </>
    )
}
