import {useId, useState, type FormEvent} from 'react'
import {useTranslation} from 'react-i18next'
import {Folder as FolderIcon, FolderPlus} from 'lucide-react'
import {Button, DropdownItem, Field, Input, Modal, Skeleton} from '@/components/ui'
import {ApiErrorAlert} from '@/components/ApiErrorAlert'
import {cn} from '@/lib/cn'
import {createFolder, deleteFolder, renameFolder, type Folder} from './api'
import {MediaMenu} from './MediaParts'

const card =
    'flex h-12 min-w-40 items-center gap-2 rounded-xl border px-3 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring'

/** Horizontal row of folder cards: "All files" first, then folders, then "New folder". */
export function Folders({
    folders,
    selected,
    onSelect,
    onChange,
    onDeleted,
    canCreate = true,
    canUpdate = true,
    canDelete = true,
}: {
    canCreate?: boolean
    canUpdate?: boolean
    canDelete?: boolean
    folders: {data?: Folder[]; loading: boolean; error?: unknown; reload: () => void}
    selected: string
    onSelect: (id: string) => void
    onChange: () => void
    onDeleted: (id: string) => void
}) {
    const {t} = useTranslation('media')
    const {t: tc} = useTranslation('common')
    const fieldId = useId()
    const [name, setName] = useState('')
    // `null` = creating, a Folder = renaming, undefined = closed.
    const [editing, setEditing] = useState<Folder | null>()
    const [error, setError] = useState<unknown>()
    async function run(action: () => Promise<unknown>, after?: () => void) {
        setError(undefined)
        try {
            await action()
            setEditing(undefined)
            after?.()
            onChange()
        } catch (e) {
            setError(e)
        }
    }
    function submit(e: FormEvent) {
        e.preventDefault()
        void run(() => (editing ? renameFolder(editing.id, name) : createFolder({name})))
    }
    const open = (f: Folder | null) => {
        setError(undefined)
        setName(f?.name ?? '')
        setEditing(f)
    }
    return (
        <section aria-label={t('folders')} className="mb-4 space-y-2">
            {folders.error ? (
                <ApiErrorAlert
                    error={folders.error}
                    action={
                        <Button size="sm" variant="outline" onClick={folders.reload}>
                            {tc('retry')}
                        </Button>
                    }
                />
            ) : null}
            {/* Scrolls inside itself so a long row never widens the page. */}
            <div className="flex gap-3 overflow-x-auto pb-1">
                <button
                    type="button"
                    aria-pressed={selected === ''}
                    onClick={() => onSelect('')}
                    className={cn(
                        card,
                        selected === ''
                            ? 'border-primary bg-primary/10 text-primary'
                            : 'border-border bg-surface text-foreground hover:bg-surface-muted',
                    )}
                >
                    <FolderIcon aria-hidden className="h-4 w-4 shrink-0" />
                    {t('allFiles')}
                </button>
                {folders.loading && !folders.data && (
                    <div role="status" aria-busy="true" className="flex gap-3">
                        <span className="sr-only">{tc('loading')}…</span>
                        <Skeleton className="h-12 w-40" />
                        <Skeleton className="h-12 w-40" />
                    </div>
                )}
                {folders.data?.map((f) => (
                    <div
                        key={f.id}
                        className={cn(
                            card,
                            'justify-between gap-1 pr-1',
                            selected === f.id
                                ? 'border-primary bg-primary/10 text-primary'
                                : 'border-border bg-surface text-foreground',
                        )}
                    >
                        <button
                            type="button"
                            aria-pressed={selected === f.id}
                            onClick={() => onSelect(f.id)}
                            className="flex min-w-0 flex-1 items-center gap-2 rounded-md text-left focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        >
                            <FolderIcon aria-hidden className="h-4 w-4 shrink-0" />
                            <span className="truncate">{f.name}</span>
                        </button>
                        {(canUpdate || canDelete) && (
                            <MediaMenu label={t('folderActions', {name: f.name})}>
                                {canUpdate && (
                                    <DropdownItem onSelect={() => open(f)}>
                                        {t('rename')}
                                        <span className="sr-only"> {f.name}</span>
                                    </DropdownItem>
                                )}
                                {canDelete && (
                                    <DropdownItem
                                        tone="danger"
                                        onSelect={() =>
                                            void run(
                                                () => deleteFolder(f.id),
                                                () => onDeleted(f.id),
                                            )
                                        }
                                    >
                                        {t('delete')}
                                        <span className="sr-only"> {f.name}</span>
                                    </DropdownItem>
                                )}
                            </MediaMenu>
                        )}
                    </div>
                ))}
                {canCreate && (
                    <button
                        type="button"
                        onClick={() => open(null)}
                        className={cn(
                            card,
                            'border-dashed border-border text-muted-foreground hover:bg-surface-muted',
                        )}
                    >
                        <FolderPlus aria-hidden className="h-4 w-4 shrink-0" />
                        {t('newFolder')}
                    </button>
                )}
            </div>
            {/* Delete errors surface here too, while the modal is closed. */}
            {editing === undefined && <ApiErrorAlert error={error} />}
            <Modal
                open={editing !== undefined}
                title={editing ? t('renameFolder') : t('newFolder')}
                onClose={() => setEditing(undefined)}
                footer={
                    <>
                        <Button type="button" variant="outline" onClick={() => setEditing(undefined)}>
                            {t('cancel')}
                        </Button>
                        <Button type="submit" form="media-folder-form">
                            {editing ? t('saveFolder') : t('createFolder')}
                        </Button>
                    </>
                }
            >
                <form id="media-folder-form" onSubmit={submit} className="space-y-3">
                    <Field label={t('folderName')} htmlFor={fieldId}>
                        <Input id={fieldId} required value={name} onChange={(e) => setName(e.target.value)} />
                    </Field>
                    <ApiErrorAlert error={editing !== undefined ? error : undefined} />
                </form>
            </Modal>
        </section>
    )
}
