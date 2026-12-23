import {useEffect, useRef, useState, type DragEvent, type KeyboardEvent} from 'react'
import {useTranslation} from 'react-i18next'
import {Loader2, UploadCloud} from 'lucide-react'
import {Progress, Skeleton} from '@/components/ui'
import {Button} from '@/components/ui'
import {cn} from '@/lib/cn'
import {uploadTiming} from './mediaView'

/** Eases the shown percent toward `target` at 100% per `uploadTiming.minMs`, so quick uploads still visibly fill the bar. */
function useEasedPercent(target: number) {
    const [shown, setShown] = useState(0)
    const current = useRef(0)
    useEffect(() => {
        if (uploadTiming.minMs <= 0) {
            current.current = target
            setShown(target)
            return
        }
        let raf = 0
        let last = performance.now()
        const tick = (now: number) => {
            const next = Math.min(target, current.current + ((now - last) * 100) / uploadTiming.minMs)
            last = now
            current.current = next
            setShown(next)
            if (next < target) raf = requestAnimationFrame(tick)
        }
        raf = requestAnimationFrame(tick)
        return () => cancelAnimationFrame(raf)
    }, [target])
    return Math.round(shown)
}

export interface UploadEntry {
    id: number
    name: string
    /** Bytes of the file and bytes sent so far (never decreases). */
    size: number
    loaded: number
    status: 'queued' | 'uploading' | 'done' | 'error'
    error?: unknown
}

const pct = (loaded: number, size: number) =>
    size > 0 ? Math.min(100, Math.round((loaded / size) * 100)) : 100

/** Drag-and-drop zone plus a per-file status list. Click, Enter and Space open the file picker. */
export function UploadPanel({
    entries,
    disabled,
    onFiles,
    onPick,
}: {
    entries: UploadEntry[]
    disabled: boolean
    onFiles: (files: File[]) => void
    onPick: () => void
}) {
    const {t} = useTranslation('media')
    const [over, setOver] = useState(false)
    const finished = entries.filter((e) => e.status === 'done' || e.status === 'error').length
    function drop(e: DragEvent) {
        e.preventDefault()
        setOver(false)
        if (!disabled) onFiles(Array.from(e.dataTransfer.files))
    }
    function key(e: KeyboardEvent) {
        if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault()
            if (!disabled) onPick()
        }
    }
    return (
        <div className="mb-4 space-y-2">
            <div
                role="button"
                tabIndex={0}
                aria-disabled={disabled}
                aria-label={t('dropzone')}
                onClick={() => !disabled && onPick()}
                onKeyDown={key}
                onDragOver={(e) => {
                    e.preventDefault()
                    setOver(true)
                }}
                onDragLeave={() => setOver(false)}
                onDrop={drop}
                className={cn(
                    'flex cursor-pointer flex-col items-center gap-1 rounded-xl border-2 border-dashed px-4 py-6 text-center transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
                    over ? 'border-primary bg-primary/10' : 'border-border bg-surface hover:bg-surface-muted',
                    disabled && 'cursor-not-allowed opacity-60',
                )}
            >
                <UploadCloud aria-hidden className="h-6 w-6 text-muted-foreground" />
                <p className="text-sm font-medium text-foreground">
                    {over ? t('dropzoneActive') : t('dropzone')}
                </p>
            </div>
            {/* The visible progress lives on the placeholder cards in the grid; this is the screen-reader summary. */}
            <p role="status" className="sr-only">
                {entries.length > 0 && t('uploadFiles', {done: finished, total: entries.length})}
            </p>
        </div>
    )
}

/** Grid placeholder for a file being uploaded: loading thumbnail with its progress bar right below. */
export function UploadCard({entry: e, onDismiss}: {entry: UploadEntry; onDismiss: () => void}) {
    const {t} = useTranslation('media')
    const percent = useEasedPercent(e.status === 'done' ? 100 : pct(e.loaded, e.size))
    const status =
        e.status === 'queued'
            ? t('uploadQueued')
            : e.status === 'done'
              ? t('uploadDone')
              : e.status === 'error'
                ? e.error instanceof Error
                    ? e.error.message
                    : t('uploadFailed')
                : percent >= 100
                  ? t('uploadProcessing')
                  : `${percent}%`
    return (
        <li className="min-w-0 space-y-1.5 text-sm" data-upload={e.status}>
            <div className="relative aspect-[4/3] overflow-hidden rounded-lg border border-border bg-surface-muted">
                {e.status !== 'error' && <Skeleton className="absolute inset-0 rounded-none" />}
                <div className="absolute inset-0 flex items-center justify-center text-muted-foreground">
                    {e.status === 'error' ? (
                        <UploadCloud aria-hidden className="h-8 w-8" />
                    ) : (
                        <Loader2 aria-hidden className="h-8 w-8 animate-spin motion-reduce:animate-none" />
                    )}
                </div>
            </div>
            <Progress
                size="sm"
                animateOnView={false}
                tone={e.status === 'error' ? 'danger' : e.status === 'done' ? 'success' : 'primary'}
                label={t('uploadFileProgress', {name: e.name})}
                value={percent}
            />
            <p className="truncate text-xs font-medium text-foreground" title={e.name}>
                {e.name}
            </p>
            <div className="flex items-center justify-between gap-2">
                <p
                    className={cn(
                        'min-w-0 truncate text-xs',
                        e.status === 'error' ? 'text-danger' : 'text-muted-foreground',
                    )}
                    title={status}
                >
                    {status}
                </p>
                {e.status === 'error' && (
                    <Button size="sm" variant="ghost" onClick={onDismiss}>
                        {t('close')}
                        <span className="sr-only"> {e.name}</span>
                    </Button>
                )}
            </div>
        </li>
    )
}
