import {useCallback, useEffect, useRef, useState, type ChangeEvent, type KeyboardEvent} from 'react'
import {useTranslation} from 'react-i18next'
import {Trash2, Upload} from 'lucide-react'
import {Alert, Button, Card, Pagination, Select, ToggleGroup} from '@/components/ui'
import {ActionLink} from '@/components/DataTable'
import {ApiErrorAlert} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {useLoad} from '@/lib/useLoad'
import {apiUpload} from '@/lib/api'
import {deleteMedia, listFolders, listMedia, moveMedia, type Media, type MediaQuery} from './api'
import {MediaDetail} from './MediaDetail'
import {MediaItem} from './MediaItem'
import {MediaSelectionBar} from './MediaSelectionBar'
import {UploadCard, UploadPanel, type UploadEntry} from './MediaUpload'
import {Folders} from './MediaFolders'
import {MediaEmpty, MediaGridSkeleton, MediaList, MediaToolbar, ViewToggle} from './MediaParts'
import {downloadMedia, uploadTiming, viewMedia, type MediaSort, type MediaView} from './mediaView'

/** Images stay `processing` until the background worker publishes their variants. */
const pollMs = 3000

export function MediaLibrary() {
    const {t} = useTranslation('media')
    const {t: tc} = useTranslation('common')
    const can = usePermission()
    const [query, setQuery] = useState<MediaQuery>({page: 1})
    const load = useCallback((signal: AbortSignal) => listMedia(query, signal), [query])
    const media = useLoad(load, can('media.list'))
    const folders = useLoad(listFolders, can('media_folders.list'))
    const settling = media.data?.items.some((m) => m.status === 'processing' || m.status === 'uploading')
    const {refresh} = media
    useEffect(() => {
        if (!settling) return
        const timer = setInterval(refresh, pollMs)
        return () => clearInterval(timer)
    }, [settling, refresh])
    const [actionError, setActionError] = useState<unknown>()
    const [uploading, setUploading] = useState(false)
    const [uploads, setUploads] = useState<UploadEntry[]>([])
    const fileInput = useRef<HTMLInputElement>(null)
    // Finished placeholders stay until the reloaded list (with the real cards) has arrived.
    const dataRef = useRef(media.data)
    const dataAtEnd = useRef(media.data)
    useEffect(() => {
        dataRef.current = media.data
        if (!uploading && media.data !== dataAtEnd.current)
            setUploads((list) =>
                list.some((u) => u.status === 'done') ? list.filter((u) => u.status !== 'done') : list,
            )
    }, [media.data, uploading])
    const [search, setSearch] = useState('')
    const [sort, setSort] = useState<MediaSort>('newest')
    const [view, setView] = useState<MediaView>('grid')
    // Selection belongs to one filter/search/page combination; a different scope reads as empty.
    const scope = JSON.stringify([query, search])
    const [sel, setSel] = useState<{scope: string; ids: string[]}>({scope: '', ids: []})
    const selected = sel.scope === scope ? sel.ids : []
    const setSelected = (ids: string[]) => setSel({scope, ids})
    const [openId, setOpenId] = useState<string>()
    const [result, setResult] = useState<{tone: 'success' | 'danger'; text: string}>()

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
    /** Files go up one at a time; a failure is recorded on its own row and the rest continue. */
    async function upload(files: File[]) {
        if (files.length === 0 || uploading) return
        setUploading(true)
        const entries: UploadEntry[] = files.map((f, id) => ({
            id,
            name: f.name,
            size: f.size,
            loaded: 0,
            status: 'queued',
        }))
        const mark = (id: number, patch: Partial<UploadEntry>) =>
            setUploads((list) => list.map((u) => (u.id === id ? {...u, ...patch} : u)))
        setUploads(entries)
        let uploaded = 0
        for (const [id, file] of files.entries()) {
            mark(id, {status: 'uploading'})
            const started = Date.now()
            const onProgress = (loaded: number) =>
                setUploads((list) =>
                    list.map((u) =>
                        u.id === id ? {...u, loaded: Math.max(u.loaded, Math.min(loaded, u.size))} : u,
                    ),
                )
            try {
                // Same contract as `uploadMedia` in api.ts, plus byte progress.
                await apiUpload<Media>('/media', file, {
                    expectedStatus: 201,
                    requiredPermission: 'media.create',
                    onProgress,
                })
                uploaded++
                // Keep the card visibly uploading for a moment; local uploads would otherwise finish instantly.
                const rest = uploadTiming.minMs - (Date.now() - started)
                if (rest > 0) await new Promise((r) => setTimeout(r, rest))
                mark(id, {status: 'done', loaded: file.size})
            } catch (error) {
                mark(id, {status: 'error', error})
            }
        }
        dataAtEnd.current = dataRef.current
        setUploading(false)
        // New uploads sort into page 1; jump there so the files are visible at once.
        if (uploaded > 0) {
            if (query.page !== 1) setQuery({...query, page: 1})
            else media.reload()
        }
    }
    function onPicked(e: ChangeEvent<HTMLInputElement>) {
        const files = Array.from(e.target.files ?? [])
        e.target.value = ''
        void upload(files)
    }
    /** Runs `fn` per selected file; failures stay selected and are counted, the rest still run. */
    async function batch(fn: (m: Media) => Promise<unknown>) {
        setResult(undefined)
        const byId = new Map((media.data?.items ?? []).map((m) => [m.id, m]))
        const failed: string[] = []
        let mutated = false
        for (const id of selected) {
            const m = byId.get(id)
            if (!m) continue
            try {
                await fn(m)
                mutated = true
            } catch {
                failed.push(id)
            }
        }
        setSelected(failed)
        if (mutated) media.reload()
        setResult(
            failed.length
                ? {tone: 'danger', text: t('batchFailed', {failed: failed.length, total: selected.length})}
                : {tone: 'success', text: t('batchDone', {count: selected.length})},
        )
    }
    function onKeyDown(e: KeyboardEvent) {
        const target = e.target as HTMLElement
        if (
            e.key === 'Escape' &&
            selected.length &&
            !target.closest('[role="dialog"],[role="menu"],[role="listbox"]')
        )
            setSelected([])
    }
    const folderOptions = (empty: string) => [
        {value: '', label: empty},
        ...(folders.data ?? []).map((f) => ({value: f.id, label: f.name})),
    ]
    const items = media.data && viewMedia(media.data.items, search, sort)
    const canMove = can('media.update') && can('media_folders.list')
    const openIndex = items ? items.findIndex((m) => m.id === openId) : -1
    const detail = openIndex >= 0 ? items?.[openIndex] : undefined
    const filtered = !!(query.kind || query.status || query.folder_id || search.trim())
    const clear = () => {
        setSearch('')
        setQuery({page: 1})
    }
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
                        {can('media.create') && (
                            <Button disabled={uploading} onClick={() => fileInput.current?.click()}>
                                <Upload aria-hidden className="h-3.5 w-3.5" />
                                {t('uploadButton')}
                            </Button>
                        )}
                    </div>
                }
            />
            <div onKeyDown={onKeyDown}>
                <p className="mb-4 text-sm text-muted-foreground">{t('description')}</p>
                {can('media.create') && (
                    <>
                        <input
                            ref={fileInput}
                            type="file"
                            multiple
                            tabIndex={-1}
                            aria-label={t('upload')}
                            className="sr-only"
                            disabled={uploading}
                            onChange={onPicked}
                        />
                        <UploadPanel
                            entries={uploads}
                            disabled={uploading}
                            onFiles={(files) => void upload(files)}
                            onPick={() => fileInput.current?.click()}
                        />
                    </>
                )}
                {can('media_folders.list') && (
                    <Folders
                        folders={folders}
                        canCreate={can('media_folders.create')}
                        canUpdate={can('media_folders.update')}
                        canDelete={can('media_folders.delete')}
                        selected={query.folder_id ?? ''}
                        onSelect={(folder_id) => setQuery({...query, folder_id, page: 1})}
                        onChange={folders.reload}
                        onDeleted={(id) =>
                            query.folder_id === id && setQuery({...query, folder_id: '', page: 1})
                        }
                    />
                )}
                <Card>
                    <MediaToolbar search={search} onSearch={setSearch} sort={sort} onSort={setSort}>
                        <ToggleGroup
                            size="sm"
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
                        <div className="w-40">
                            <Select
                                size="sm"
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
                        </div>
                        <div className="sm:ml-auto">
                            <ViewToggle value={view} onChange={setView} />
                        </div>
                    </MediaToolbar>
                    <ApiErrorAlert
                        error={media.error}
                        action={
                            <Button size="sm" variant="outline" onClick={media.reload}>
                                {tc('retry')}
                            </Button>
                        }
                    />
                    <ApiErrorAlert error={actionError} />
                    {result && (
                        <Alert tone={result.tone}>
                            <p role="status">{result.text}</p>
                        </Alert>
                    )}
                    {media.loading && !media.data && <MediaGridSkeleton view={view} />}
                    {items &&
                        (items.length === 0 && uploads.length === 0 ? (
                            <MediaEmpty filtered={filtered} message={t('empty')} onClear={clear} />
                        ) : (
                            <MediaList view={view}>
                                {uploads.map((u) => (
                                    <UploadCard
                                        key={`upload-${u.id}`}
                                        entry={u}
                                        onDismiss={() =>
                                            setUploads((list) => list.filter((x) => x.id !== u.id))
                                        }
                                    />
                                ))}
                                {items.map((m) => (
                                    <MediaItem
                                        key={m.id}
                                        media={m}
                                        view={view}
                                        checked={selected.includes(m.id)}
                                        anySelected={selected.length > 0}
                                        onSelect={(on) =>
                                            setSelected(
                                                on
                                                    ? [...selected, m.id]
                                                    : selected.filter((id) => id !== m.id),
                                            )
                                        }
                                        onOpen={() => setOpenId(m.id)}
                                        onFrameClick={() =>
                                            selected.length
                                                ? setSelected(
                                                      selected.includes(m.id)
                                                          ? selected.filter((id) => id !== m.id)
                                                          : [...selected, m.id],
                                                  )
                                                : setOpenId(m.id)
                                        }
                                    />
                                ))}
                            </MediaList>
                        ))}
                    <MediaSelectionBar
                        count={selected.length}
                        folderOptions={canMove ? folderOptions(t('noFolder')) : undefined}
                        canDownload={can('media.read')}
                        canDelete={can('media.delete')}
                        onMove={(folderId) => void batch((m) => moveMedia(m.id, folderId || null))}
                        onDownload={() => void batch(downloadMedia)}
                        onDelete={() => void batch((m) => deleteMedia(m.id))}
                        onClear={() => setSelected([])}
                    />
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
                {detail && items && (
                    <MediaDetail
                        media={detail}
                        position={
                            search.trim() || !media.data
                                ? {pos: openIndex + 1, total: items.length}
                                : {
                                      pos: (query.page - 1) * media.data.pagination.per_page + openIndex + 1,
                                      total: media.data.pagination.total,
                                  }
                        }
                        hasPrev={openIndex > 0}
                        hasNext={!!items && openIndex < items.length - 1}
                        onNavigate={(by) => setOpenId(items[openIndex + by]?.id)}
                        onClose={() => setOpenId(undefined)}
                        folderOptions={canMove ? folderOptions(t('noFolder')) : undefined}
                        act={act}
                        onDeleted={() => setOpenId((items[openIndex + 1] ?? items[openIndex - 1])?.id)}
                    />
                )}
            </div>
        </>
    )
}
