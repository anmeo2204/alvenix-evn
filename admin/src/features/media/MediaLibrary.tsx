import {useCallback, useState, type ChangeEvent, type FormEvent} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, Input, Select} from '@/components/ui'
import {ApiErrorAlert, LoadState} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {useLoad} from '@/lib/useLoad'
import {
    createFolder,
    deleteFolder,
    deleteMedia,
    listFolders,
    listMedia,
    mediaFileUrl,
    moveMedia,
    renameFolder,
    setMediaVisibility,
    uploadMedia,
    type Folder,
    type Media,
    type MediaQuery,
} from './api'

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
            <PageHeader title={t('title')} />
            <Card>
                <CardBody className="space-y-4">
                    {can('media.upload') && (
                        <label className="block">
                            {t('upload')}
                            <input
                                type="file"
                                aria-label={t('upload')}
                                disabled={uploading}
                                onChange={(e) => void upload(e)}
                            />
                        </label>
                    )}
                    <div className="flex flex-wrap gap-3">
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
                    </div>
                    <LoadState loading={media.loading} error={media.error} reload={media.reload} />
                    <ApiErrorAlert error={actionError} />
                    {media.data && media.data.items.length === 0 && <p>{t('empty')}</p>}
                    <ul className="grid grid-cols-2 gap-4 sm:grid-cols-4">
                        {media.data?.items.map((m) => (
                            <MediaItem
                                key={m.id}
                                media={m}
                                folderOptions={can('media.manage') ? folderOptions(t('noFolder')) : undefined}
                                act={act}
                            />
                        ))}
                    </ul>
                    {media.data && (
                        <nav aria-label={t('pagination')} className="flex items-center gap-3">
                            <Button
                                disabled={query.page <= 1 || media.loading}
                                onClick={() => setQuery({...query, page: query.page - 1})}
                            >
                                {t('previous')}
                            </Button>
                            <span>
                                {t('page', {page: query.page, pages: media.data.pagination.total_pages})}
                            </span>
                            <Button
                                disabled={query.page >= media.data.pagination.total_pages || media.loading}
                                onClick={() => setQuery({...query, page: query.page + 1})}
                            >
                                {t('next')}
                            </Button>
                        </nav>
                    )}
                </CardBody>
            </Card>
            {can('media.manage') && <Folders folders={folders} onChange={folders.reload} />}
        </>
    )
}

function MediaItem({
    media: m,
    folderOptions,
    act,
}: {
    media: Media
    folderOptions?: {value: string; label: string}[]
    act: (action: () => Promise<unknown>) => Promise<boolean>
}) {
    const {t} = useTranslation('media')
    const can = usePermission()
    return (
        <li className="space-y-1 text-sm">
            {m.kind === 'image' && m.status === 'ready' && (
                <img src={mediaFileUrl(m.id)} alt={m.name} className="h-24 w-full object-cover" />
            )}
            <p className="truncate">{m.name}</p>
            <p className="text-xs text-muted-foreground">
                {m.kind} · {m.status} · {m.visibility}
            </p>
            {can('media.update') && folderOptions && (
                <Select
                    aria-label={`${t('moveTo')} ${m.name}`}
                    value={m.folder_id ?? ''}
                    options={folderOptions}
                    onChange={(id) => void act(() => moveMedia(m.id, id || null))}
                />
            )}
            {can('media.publish') && (
                <Button
                    size="sm"
                    variant="outline"
                    onClick={() => void act(() => setMediaVisibility(m.id, m.visibility !== 'public'))}
                >
                    {m.visibility === 'public' ? t('unpublish') : t('publish')}
                    <span className="sr-only"> {m.name}</span>
                </Button>
            )}
            {can('media.delete') && (
                <Button size="sm" variant="danger" onClick={() => void act(() => deleteMedia(m.id))}>
                    {t('delete')}
                    <span className="sr-only"> {m.name}</span>
                </Button>
            )}
        </li>
    )
}

function Folders({
    folders,
    onChange,
}: {
    folders: {data?: Folder[]; loading: boolean; error?: unknown; reload: () => void}
    onChange: () => void
}) {
    const {t} = useTranslation('media')
    const [name, setName] = useState('')
    const [renaming, setRenaming] = useState<Folder | null>(null)
    const [error, setError] = useState<unknown>()
    async function run(action: () => Promise<unknown>) {
        setError(undefined)
        try {
            await action()
            setName('')
            setRenaming(null)
            onChange()
        } catch (e) {
            setError(e)
        }
    }
    function submit(e: FormEvent) {
        e.preventDefault()
        void run(() => (renaming ? renameFolder(renaming.id, name) : createFolder({name})))
    }
    return (
        <Card className="mt-4">
            <CardBody className="space-y-3">
                <h2>{t('folders')}</h2>
                <LoadState loading={folders.loading} error={folders.error} reload={folders.reload} />
                <ul className="space-y-1">
                    {folders.data?.map((f) => (
                        <li key={f.id} className="flex items-center gap-3">
                            <span>{f.name}</span>
                            <Button
                                size="sm"
                                variant="outline"
                                onClick={() => {
                                    setRenaming(f)
                                    setName(f.name)
                                }}
                            >
                                {t('rename')}
                                <span className="sr-only"> {f.name}</span>
                            </Button>
                            <Button
                                size="sm"
                                variant="danger"
                                onClick={() => void run(() => deleteFolder(f.id))}
                            >
                                {t('delete')}
                                <span className="sr-only"> {f.name}</span>
                            </Button>
                        </li>
                    ))}
                </ul>
                <form onSubmit={submit} className="flex items-end gap-3">
                    <label className="block">
                        {t('folderName')}
                        <Input required value={name} onChange={(e) => setName(e.target.value)} />
                    </label>
                    <Button type="submit">{renaming ? t('saveFolder') : t('createFolder')}</Button>
                    {renaming && (
                        <Button
                            type="button"
                            onClick={() => {
                                setRenaming(null)
                                setName('')
                            }}
                        >
                            {t('cancel')}
                        </Button>
                    )}
                </form>
                <ApiErrorAlert error={error} />
            </CardBody>
        </Card>
    )
}
