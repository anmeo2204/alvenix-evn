import {useCallback, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Badge, Button, Modal, Pagination} from '@/components/ui'
import {ApiErrorAlert} from '@/components/ApiErrorAlert'
import {useLoad} from '@/lib/useLoad'
import {MediaCard, MediaEmpty, MediaGridSkeleton, MediaList, MediaToolbar} from './MediaParts'
import {viewMedia} from './mediaView'
import {buildRefs, listMedia, type Media, type MediaRef} from './api'

export function MediaPicker({
    open,
    value,
    onClose,
    onSave,
}: {
    open: boolean
    value: MediaRef[]
    onClose: () => void
    onSave: (refs: MediaRef[]) => Promise<void>
}) {
    const {t} = useTranslation('media')
    const {t: tc} = useTranslation('common')
    const [search, setSearch] = useState('')
    const [featured, setFeatured] = useState(value.find((r) => r.role === 'featured')?.media_id)
    const [gallery, setGallery] = useState(() =>
        value
            .filter((r) => r.role === 'gallery')
            .sort((a, b) => a.position - b.position)
            .map((r) => r.media_id),
    )
    const rest = value.filter((r) => r.role === 'attachment')
    const [page, setPage] = useState(1)
    const [known, setKnown] = useState<Record<string, Media>>({})
    const load = useCallback(
        (signal: AbortSignal) =>
            listMedia({page, kind: 'image', status: 'ready'}, signal).then((result) => {
                setKnown((k) => ({...k, ...Object.fromEntries(result.items.map((m) => [m.id, m]))}))
                return result
            }),
        [page],
    )
    const {data, loading, error, reload} = useLoad(load, open)
    const items = data && viewMedia(data.items, search, 'newest')
    const [saving, setSaving] = useState(false)
    const [saveError, setSaveError] = useState<unknown>()

    const label = (id: string) => known[id]?.name ?? id
    const move = (index: number, by: -1 | 1) => {
        const next = [...gallery]
        ;[next[index], next[index + by]] = [next[index + by], next[index]]
        setGallery(next)
    }
    async function save() {
        setSaving(true)
        setSaveError(undefined)
        try {
            await onSave(buildRefs(featured, gallery, rest))
        } catch (e) {
            setSaveError(e)
        } finally {
            setSaving(false)
        }
    }
    return (
        <Modal
            open={open}
            size="xl"
            title={t('pickerTitle')}
            onClose={onClose}
            footer={
                <>
                    <Button onClick={onClose}>{t('cancel')}</Button>
                    <Button loading={saving} onClick={() => void save()}>
                        {t('savePicker')}
                    </Button>
                </>
            }
        >
            <div className="space-y-4">
                <section aria-label={t('selection')} className="space-y-2">
                    <p>
                        {t('featured')}: {featured ? label(featured) : t('none')}{' '}
                        {featured && (
                            <Button size="sm" variant="outline" onClick={() => setFeatured(undefined)}>
                                {t('removeFeatured')}
                            </Button>
                        )}
                    </p>
                    <p>{t('gallery')}:</p>
                    <ol className="space-y-1">
                        {gallery.map((id, index) => (
                            <li key={id} className="flex items-center gap-2">
                                <span>{label(id)}</span>
                                <Button
                                    size="sm"
                                    variant="outline"
                                    disabled={index === 0}
                                    onClick={() => move(index, -1)}
                                >
                                    {t('up')}
                                    <span className="sr-only"> {label(id)}</span>
                                </Button>
                                <Button
                                    size="sm"
                                    variant="outline"
                                    disabled={index === gallery.length - 1}
                                    onClick={() => move(index, 1)}
                                >
                                    {t('down')}
                                    <span className="sr-only"> {label(id)}</span>
                                </Button>
                                <Button
                                    size="sm"
                                    variant="outline"
                                    onClick={() => setGallery(gallery.filter((g) => g !== id))}
                                >
                                    {t('removeGallery')}
                                    <span className="sr-only"> {label(id)}</span>
                                </Button>
                            </li>
                        ))}
                    </ol>
                </section>
                <div className="rounded-xl border border-border">
                    <MediaToolbar search={search} onSearch={setSearch} />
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
                                message={t('empty')}
                                onClear={() => setSearch('')}
                            />
                        ) : (
                            <MediaList view="grid">
                                {items.map((m) => {
                                    const at = gallery.indexOf(m.id)
                                    return (
                                        <MediaCard
                                            key={m.id}
                                            media={m}
                                            selected={featured === m.id || at >= 0}
                                            badge={
                                                (featured === m.id || at >= 0) && (
                                                    <div className="mt-1 flex flex-wrap gap-1">
                                                        {featured === m.id && (
                                                            <Badge tone="primary">{t('featured')}</Badge>
                                                        )}
                                                        {at >= 0 && (
                                                            <Badge tone="info">
                                                                {t('inGallery', {n: at + 1})}
                                                            </Badge>
                                                        )}
                                                    </div>
                                                )
                                            }
                                            footer={
                                                <div className="flex flex-wrap gap-1">
                                                    <Button
                                                        size="sm"
                                                        variant="outline"
                                                        onClick={() => setFeatured(m.id)}
                                                    >
                                                        {t('setFeatured')}
                                                        <span className="sr-only"> {m.name}</span>
                                                    </Button>
                                                    <Button
                                                        size="sm"
                                                        variant="outline"
                                                        disabled={at >= 0}
                                                        onClick={() => setGallery([...gallery, m.id])}
                                                    >
                                                        {t('addGallery')}
                                                        <span className="sr-only"> {m.name}</span>
                                                    </Button>
                                                </div>
                                            }
                                        />
                                    )
                                })}
                            </MediaList>
                        ))}
                </div>
                {data && (
                    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-3">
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
                <ApiErrorAlert error={saveError} />
            </div>
        </Modal>
    )
}
