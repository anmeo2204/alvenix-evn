import {useEffect, useState, type ReactNode} from 'react'
import {useTranslation} from 'react-i18next'
import {ChevronLeft, ChevronRight, Download, File, FileText} from 'lucide-react'
import {Button, Modal, Select} from '@/components/ui'
import {usePermission} from '@/features/identity/PermissionGate'
import {deleteMedia, mediaFileUrl, moveMedia, setMediaVisibility, type Media} from './api'
import {MediaVariants} from './MediaVariants'
import {downloadMedia, formatSize, publicFileUrl} from './mediaView'

const icons = {pdf: FileText, document: File, image: File}

function Row({label, children}: {label: string; children: ReactNode}) {
    return (
        <div className="flex justify-between gap-3 text-sm">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="min-w-0 truncate text-right text-foreground">{children}</dd>
        </div>
    )
}

function LinkSection({media: m, act}: {media: Media; act: (a: () => Promise<unknown>) => Promise<boolean>}) {
    const {t} = useTranslation('media')
    const can = usePermission()
    const [copy, setCopy] = useState<'' | 'ok' | 'failed'>('')
    const url = publicFileUrl(m.id)
    async function copyLink() {
        try {
            await navigator.clipboard.writeText(url)
            setCopy('ok')
        } catch {
            setCopy('failed')
        }
    }
    return (
        <section aria-label={t('link')} className="space-y-2">
            <h3 className="text-sm font-semibold text-foreground">{t('link')}</h3>
            {m.visibility === 'public' ? (
                <div className="flex gap-2">
                    <input
                        readOnly
                        aria-label={t('linkLabel')}
                        value={url}
                        onFocus={(e) => e.currentTarget.select()}
                        className="h-8 min-w-0 flex-1 rounded-lg border border-border bg-surface-muted px-2 text-xs text-foreground"
                    />
                    <Button size="sm" variant="outline" onClick={() => void copyLink()}>
                        {t('copyLink')}
                    </Button>
                </div>
            ) : (
                <p className="text-sm text-muted-foreground">{t('linkPrivate')}</p>
            )}
            <p role="status" className="text-xs text-muted-foreground">
                {copy === 'ok' ? t('copied') : copy === 'failed' ? t('copyFailed') : ''}
            </p>
            {can('media.publish') && (
                <Button
                    size="sm"
                    variant="outline"
                    onClick={() => void act(() => setMediaVisibility(m.id, m.visibility !== 'public'))}
                >
                    {m.visibility === 'public' ? t('unpublish') : t('publish')}
                </Button>
            )}
        </section>
    )
}

/** Detail modal: preview with prev/next on the left, link, details and variants on the right. */
export function MediaDetail({
    media: m,
    position,
    hasPrev,
    hasNext,
    onNavigate,
    onClose,
    folderOptions,
    act,
    onDeleted,
}: {
    media: Media
    /** "pos / total" shown under the preview. */
    position: {pos: number; total: number}
    hasPrev: boolean
    hasNext: boolean
    onNavigate: (by: -1 | 1) => void
    onClose: () => void
    folderOptions?: {value: string; label: string}[]
    act: (a: () => Promise<unknown>) => Promise<boolean>
    onDeleted: () => void
}) {
    const {t, i18n} = useTranslation('media')
    const can = usePermission()
    const [confirm, setConfirm] = useState(false)
    const [downloadError, setDownloadError] = useState(false)
    const Icon = icons[m.kind]
    useEffect(() => {
        if (confirm) return
        const onKey = (e: KeyboardEvent) => {
            const el = e.target as HTMLElement
            if (el.closest('input,textarea,[role="listbox"],[role="combobox"]')) return
            if (e.key === 'ArrowLeft' && hasPrev) onNavigate(-1)
            if (e.key === 'ArrowRight' && hasNext) onNavigate(1)
        }
        document.addEventListener('keydown', onKey)
        return () => document.removeEventListener('keydown', onKey)
    }, [confirm, hasPrev, hasNext, onNavigate])
    const ext = m.kind === 'pdf' ? '' : ` (${m.verified_mime.split('/')[1]?.toUpperCase() ?? ''})`
    const canMove = can('media.update') && !!folderOptions
    return (
        <Modal
            open
            size="xl"
            className="h-[94vh] max-h-[94vh] sm:max-w-[min(96vw,96rem)]"
            title={m.name}
            description={`${t(m.kind)} · ${formatSize(m.bytes, i18n.language)}`}
            onClose={onClose}
            footer={
                <>
                    {can('media.delete') && (
                        <Button tone="danger" variant="outline" onClick={() => setConfirm(true)}>
                            {t('delete')}
                        </Button>
                    )}
                    <Button
                        variant="outline"
                        onClick={() => {
                            setDownloadError(false)
                            downloadMedia(m).catch(() => setDownloadError(true))
                        }}
                    >
                        <Download aria-hidden className="h-4 w-4" />
                        {t('download')}
                    </Button>
                </>
            }
        >
            <div className="grid gap-4 md:h-full md:grid-cols-[minmax(0,1fr)_22rem]">
                <div className="flex min-h-0 flex-col gap-2">
                    <div className="flex min-h-0 flex-1 items-center gap-2">
                        <Button
                            size="icon-sm"
                            variant="outline"
                            aria-label={t('previous')}
                            disabled={!hasPrev}
                            onClick={() => onNavigate(-1)}
                        >
                            <ChevronLeft aria-hidden className="h-4 w-4" />
                        </Button>
                        <div className="flex h-full min-h-48 min-w-0 flex-1 items-center justify-center overflow-hidden rounded-lg bg-surface-muted p-2">
                            {m.kind === 'image' && m.status === 'ready' ? (
                                <img
                                    src={mediaFileUrl(m.id)}
                                    alt={m.name}
                                    className="max-h-[60vh] max-w-full object-contain md:max-h-full"
                                />
                            ) : (
                                <div className="flex flex-col items-center gap-2 text-muted-foreground">
                                    <Icon aria-hidden className="h-12 w-12" />
                                    <span className="break-all text-center text-sm">{m.name}</span>
                                </div>
                            )}
                        </div>
                        <Button
                            size="icon-sm"
                            variant="outline"
                            aria-label={t('next')}
                            disabled={!hasNext}
                            onClick={() => onNavigate(1)}
                        >
                            <ChevronRight aria-hidden className="h-4 w-4" />
                        </Button>
                    </div>
                    <p className="text-center text-xs text-muted-foreground">
                        {t('position', {pos: position.pos, total: position.total})}
                    </p>
                </div>
                <div className="min-w-0 space-y-5 md:overflow-y-auto md:pr-1">
                    <LinkSection key={m.id + m.visibility} media={m} act={act} />
                    <section aria-label={t('details')} className="space-y-2">
                        <h3 className="text-sm font-semibold text-foreground">{t('details')}</h3>
                        <dl className="space-y-1.5">
                            {canMove && (
                                <div className="space-y-1">
                                    <dt className="text-sm text-muted-foreground">{t('folder')}</dt>
                                    <dd>
                                        <Select
                                            size="sm"
                                            aria-label={`${t('moveTo')} ${m.name}`}
                                            value={m.folder_id ?? ''}
                                            options={folderOptions}
                                            onChange={(id) => void act(() => moveMedia(m.id, id || null))}
                                        />
                                    </dd>
                                </div>
                            )}
                            <Row label={t('fileType')}>
                                {t(m.kind)}
                                {ext}
                            </Row>
                            <Row label={t('sizeLabel')}>{formatSize(m.bytes, i18n.language)}</Row>
                            <Row label={t('status')}>{t(m.status)}</Row>
                            <Row label={t('visibility')}>{t(m.visibility)}</Row>
                            {m.created_at && (
                                <Row label={t('uploadedAt')}>
                                    {new Date(m.created_at).toLocaleString(i18n.language)}
                                </Row>
                            )}
                        </dl>
                    </section>
                    {can('media.read') && m.kind === 'image' && m.status === 'ready' && (
                        <MediaVariants key={m.id} media={m} />
                    )}
                    {downloadError && <p className="text-sm text-danger">{t('downloadFailed')}</p>}
                </div>
            </div>
            <Modal
                open={confirm}
                title={t('deleteConfirmTitle', {name: m.name})}
                onClose={() => setConfirm(false)}
                footer={
                    <>
                        <Button variant="outline" onClick={() => setConfirm(false)}>
                            {t('cancel')}
                        </Button>
                        <Button
                            tone="danger"
                            variant="solid"
                            onClick={() => {
                                setConfirm(false)
                                void act(() => deleteMedia(m.id)).then((ok) => ok && onDeleted())
                            }}
                        >
                            {t('confirm')}
                        </Button>
                    </>
                }
            >
                <p>{t('deleteConfirm')}</p>
            </Modal>
        </Modal>
    )
}
