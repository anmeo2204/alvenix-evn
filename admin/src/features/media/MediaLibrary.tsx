import {useCallback, useState, type ChangeEvent} from 'react'
import {useTranslation} from 'react-i18next'
import {Trash2, Upload} from 'lucide-react'
import {Card, Pagination, Select} from '@/components/ui'
import {ActionLink, EmptyState, Toolbar} from '@/components/DataTable'
import {ApiErrorAlert, LoadState} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {useLoad} from '@/lib/useLoad'
import {listFolders, listMedia, uploadMedia, type MediaQuery} from './api'
import {MediaItem} from './MediaItem'
import {Folders} from './MediaFolders'

export function MediaLibrary() {
    const {t} = useTranslation('media')
    const can = usePermission()
    const [query, setQuery] = useState<MediaQuery>({page: 1})
    const load = useCallback((signal: AbortSignal) => listMedia(query, signal), [query])
    const media = useLoad(load, can('media.read'))
    const folders = useLoad(listFolders, can('media.manage'))
    const [actionError, setActionError] = useState<unknown>()
    const [uploading, setUploading] = useState(false)

    async function act(action: () => Promise<unknown>) {
        setActionError(undefined)
        try {
            await action()
            media.reload()
            return true
        } catch (e) {
            setActionError(e)
            return false
        }
    }
    async function upload(e: ChangeEvent<HTMLInputElement>) {
        const file = e.target.files?.[0]
        e.target.value = ''
        if (!file) return
        setUploading(true)
        // New uploads sort into page 1; jump there so the file is visible at once.
        const ok = await act(() => uploadMedia(file))
        if (ok && query.page !== 1) setQuery({...query, page: 1})
        setUploading(false)
    }
    const folderOptions = (empty: string) => [
        {value: '', label: empty},
        ...(folders.data ?? []).map((f) => ({value: f.id, label: f.name})),
    ]
    return (
        <>
            <PageHeader
                title={t('title')}
                action={
                    <div className="flex items-center gap-2">
                        {can('media.restore') && (
                            <ActionLink to="/media/trash">
                                <Trash2 aria-hidden className="h-3.5 w-3.5" />
                                {t('trash')}
                            </ActionLink>
                        )}
                        {can('media.upload') && (
                            <label className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg bg-primary px-3 text-xs font-medium text-primary-foreground shadow-sm transition-colors focus-within:ring-2 focus-within:ring-primary/50 hover:bg-primary-hover has-[:disabled]:cursor-not-allowed has-[:disabled]:opacity-60">
                                <Upload aria-hidden className="h-3.5 w-3.5" />
                                {t('upload')}
                                <input
                                    type="file"
                                    aria-label={t('upload')}
                                    className="sr-only"
                                    disabled={uploading}
                                    onChange={(e) => void upload(e)}
                                />
                            </label>
                        )}
                    </div>
                }
            />
            <div className="grid gap-6 lg:grid-cols-4">
                <Card className={can('media.manage') ? 'lg:col-span-3' : 'lg:col-span-4'}>
                    <Toolbar>
                        <Select
                            aria-label={t('kind')}
                            value={query.kind ?? ''}
                            options={[
                                {value: '', label: t('allKinds')},
                                {value: 'image', label: t('image')},
                                {value: 'pdf', label: t('pdf')},
                                {value: 'document', label: t('document')},
                            ]}
                            onChange={(kind) => setQuery({...query, kind, page: 1})}
                        />
                        <Select
                            aria-label={t('status')}
                            value={query.status ?? ''}
                            options={[
                                {value: '', label: t('allStatuses')},
                                {value: 'ready', label: t('ready')},
                                {value: 'processing', label: t('processing')},
                                {value: 'failed', label: t('failed')},
                            ]}
                            onChange={(status) => setQuery({...query, status, page: 1})}
                        />
                        {can('media.manage') && (
                            <Select
                                aria-label={t('folder')}
                                value={query.folder_id ?? ''}
                                options={folderOptions(t('allFolders'))}
                                onChange={(folder_id) => setQuery({...query, folder_id, page: 1})}
                            />
                        )}
                    </Toolbar>
                    <LoadState loading={media.loading} error={media.error} reload={media.reload} />
                    <ApiErrorAlert error={actionError} />
                    {media.data &&
                        (media.data.items.length === 0 ? (
                            <EmptyState message={t('empty')} />
                        ) : (
                            <ul className="grid grid-cols-2 gap-4 p-4 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-6">
                                {media.data.items.map((m) => (
                                    <MediaItem
                                        key={m.id}
                                        media={m}
                                        folderOptions={
                                            can('media.manage') ? folderOptions(t('noFolder')) : undefined
                                        }
                                        act={act}
                                    />
                                ))}
                            </ul>
                        ))}
                    {media.data && (
                        <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border px-4 py-3">
                            <p role="status" className="text-sm text-muted-foreground">
                                {t('total', {count: media.data.pagination.total})}
                            </p>
                            <Pagination
                                page={query.page}
                                pageCount={media.data.pagination.total_pages}
                                onPageChange={(page) => !media.loading && setQuery({...query, page})}
                            />
                        </div>
                    )}
                </Card>
                {can('media.manage') && <Folders folders={folders} onChange={folders.reload} />}
            </div>
        </>
    )
}
