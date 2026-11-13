import {useRef, useState, type ReactNode} from 'react'
import {File as FileIcon, UploadCloud, X} from 'lucide-react'
import {cn} from '@/lib/cn'

export interface FileUploadProps {
    multiple?: boolean
    accept?: string
    disabled?: boolean
    invalid?: boolean
    /** Fired with the current file list whenever the selection changes. */
    onFiles?: (files: File[]) => void
    /** Controlled selection; omit to let the component track its own. */
    files?: File[]
    /** Primary call-to-action text (e.g. "Click to upload"). */
    browseLabel?: ReactNode
    /** Secondary line (e.g. "or drag and drop"). */
    dropLabel?: ReactNode
    /** Small helper under the CTA (e.g. accepted types / max size). */
    hint?: ReactNode
    /** Accessible label for the per-file remove button (defaults to the filename). */
    removeLabel?: string
    id?: string
    className?: string
}

function formatBytes(n: number) {
    if (n < 1024) return `${n} B`
    if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
    return `${(n / (1024 * 1024)).toFixed(1)} MB`
}

/**
 * Token-styled file upload: click-to-browse + drag-and-drop, with a selected-file list.
 * User-facing text comes from props so the component stays i18n-agnostic.
 */
export function FileUpload({
    multiple,
    accept,
    disabled,
    invalid,
    onFiles,
    files: controlled,
    browseLabel,
    dropLabel,
    hint,
    removeLabel,
    id,
    className,
}: FileUploadProps) {
    const inputRef = useRef<HTMLInputElement>(null)
    const [internal, setInternal] = useState<File[]>([])
    const [drag, setDrag] = useState(false)
    const files = controlled ?? internal

    const commit = (list: FileList | null) => {
        if (disabled) return
        const arr = Array.from(list ?? [])
        const next = multiple ? arr : arr.slice(0, 1)
        if (controlled === undefined) setInternal(next)
        onFiles?.(next)
    }

    const remove = (idx: number) => {
        const next = files.filter((_, i) => i !== idx)
        if (controlled === undefined) setInternal(next)
        onFiles?.(next)
    }

    const open = () => !disabled && inputRef.current?.click()

    return (
        <div className={className}>
            <div
                role="button"
                tabIndex={disabled ? -1 : 0}
                aria-disabled={disabled || undefined}
                onClick={open}
                onKeyDown={(e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                        e.preventDefault()
                        open()
                    }
                }}
                onDragOver={(e) => {
                    if (disabled) return
                    e.preventDefault()
                    setDrag(true)
                }}
                onDragLeave={() => setDrag(false)}
                onDrop={(e) => {
                    e.preventDefault()
                    setDrag(false)
                    commit(e.dataTransfer.files)
                }}
                className={cn(
                    'flex flex-col items-center justify-center gap-1 rounded-xl border-2 border-dashed px-6 py-8 text-center transition-colors',
                    disabled
                        ? 'cursor-not-allowed opacity-50'
                        : 'cursor-pointer hover:border-primary/50 hover:bg-surface-muted/50',
                    drag && !disabled && 'border-primary bg-primary/5',
                    invalid ? 'border-danger' : 'border-border',
                    'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background',
                )}
            >
                <span
                    className={cn(
                        'flex h-11 w-11 items-center justify-center rounded-full',
                        drag ? 'bg-primary/15 text-primary' : 'bg-surface-muted text-muted-foreground',
                    )}
                >
                    <UploadCloud className="h-5 w-5" />
                </span>
                {browseLabel && <p className="text-sm font-medium text-foreground">{browseLabel}</p>}
                {dropLabel && <p className="text-xs text-muted-foreground">{dropLabel}</p>}
                {hint && <p className="mt-1 text-xs text-muted-foreground">{hint}</p>}
                <input
                    ref={inputRef}
                    id={id}
                    type="file"
                    accept={accept}
                    multiple={multiple}
                    disabled={disabled}
                    className="sr-only"
                    onChange={(e) => commit(e.target.files)}
                />
            </div>

            {files.length > 0 && (
                <ul className="mt-3 space-y-2">
                    {files.map((f, i) => (
                        <li
                            key={`${f.name}-${i}`}
                            className="flex items-center gap-3 rounded-lg border border-border bg-surface px-3 py-2"
                        >
                            <FileIcon className="h-4 w-4 shrink-0 text-muted-foreground" />
                            <span className="min-w-0 flex-1 truncate text-sm text-foreground">{f.name}</span>
                            <span className="shrink-0 text-xs text-muted-foreground">
                                {formatBytes(f.size)}
                            </span>
                            <button
                                type="button"
                                onClick={() => remove(i)}
                                className="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-surface-muted hover:text-danger"
                                aria-label={removeLabel ?? f.name}
                            >
                                <X className="h-3.5 w-3.5" />
                            </button>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    )
}
