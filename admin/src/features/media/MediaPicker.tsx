import {useCallback, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Modal} from '@/components/ui'
import {ApiErrorAlert, LoadState} from '@/components/ApiErrorAlert'
import {useLoad} from '@/lib/useLoad'
import {buildRefs, listMedia, mediaFileUrl, type Media, type MediaRef} from './api'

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
                <LoadState loading={loading} error={error} reload={reload} />
                {data && data.items.length === 0 && <p>{t('empty')}</p>}
                <ul className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                    {data?.items.map((m) => (
                        <li key={m.id} className="space-y-1 text-sm">
                            <img src={mediaFileUrl(m.id)} alt={m.name} className="h-24 w-full object-cover" />
                            <p className="truncate">{m.name}</p>
                            <Button size="sm" variant="outline" onClick={() => setFeatured(m.id)}>
                                {t('setFeatured')}
                                <span className="sr-only"> {m.name}</span>
                            </Button>
                            <Button
                                size="sm"
                                variant="outline"
                                disabled={gallery.includes(m.id)}
                                onClick={() => setGallery([...gallery, m.id])}
                            >
                                {t('addGallery')}
                                <span className="sr-only"> {m.name}</span>
                            </Button>
                        </li>
                    ))}
                </ul>
                {data && (
                    <nav aria-label={t('pickerPagination')} className="flex items-center gap-3">
                        <Button disabled={page <= 1 || loading} onClick={() => setPage(page - 1)}>
                            {t('previous')}
                        </Button>
                        <span>{t('page', {page, pages: data.pagination.total_pages})}</span>
                        <Button
                            disabled={page >= data.pagination.total_pages || loading}
                            onClick={() => setPage(page + 1)}
                        >
                            {t('next')}
                        </Button>
                    </nav>
                )}
                <ApiErrorAlert error={saveError} />
            </div>
        </Modal>
    )
}
