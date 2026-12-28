import {useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Download, FolderInput, Trash2, X} from 'lucide-react'
import {Button, DropdownItem, Modal} from '@/components/ui'
import {MediaMenu} from './MediaParts'

/** Readable controls on the primary-colored bar; hover tint comes from the foreground token. */
const onPrimary = 'bg-primary-foreground/15 text-primary-foreground hover:bg-primary-foreground/25'

/** Selection bar inside the list card; it sticks to the bottom of the screen until its own spot scrolls into view.  each action runs per file in the parent. */
export function MediaSelectionBar({
    count,
    folderOptions,
    canDownload,
    canDelete,
    onMove,
    onDownload,
    onDelete,
    onClear,
}: {
    count: number
    /** Present only when the user may move files (media.update + media_folders.read). */
    folderOptions?: {value: string; label: string}[]
    canDownload: boolean
    canDelete: boolean
    onMove: (folderId: string) => void
    onDownload: () => void
    onDelete: () => void
    onClear: () => void
}) {
    const {t} = useTranslation('media')
    const [confirm, setConfirm] = useState(false)
    if (count === 0) return null
    return (
        <>
            <div
                role="region"
                aria-label={t('selectionBar')}
                className="sticky bottom-4 z-30 mx-auto my-3 flex w-fit max-w-[calc(100%-1rem)] flex-wrap items-center justify-center gap-2 rounded-xl border border-primary bg-primary px-3 py-2 text-primary-foreground shadow-lg shadow-primary/40"
            >
                <p role="status" className="px-1 text-sm font-medium">
                    {t('selectedCount', {count})}
                </p>
                {folderOptions && (
                    <MediaMenu
                        label={t('moveSelected')}
                        side="top"
                        trigger={
                            <Button size="sm" variant="ghost" className={onPrimary}>
                                <FolderInput aria-hidden className="h-3.5 w-3.5" />
                                {t('moveSelected')}
                            </Button>
                        }
                    >
                        {folderOptions.map((o) => (
                            <DropdownItem key={o.value} onSelect={() => onMove(o.value)}>
                                {o.label}
                            </DropdownItem>
                        ))}
                    </MediaMenu>
                )}
                {canDownload && (
                    <Button size="sm" variant="ghost" className={onPrimary} onClick={onDownload}>
                        <Download aria-hidden className="h-3.5 w-3.5" />
                        {t('download')}
                    </Button>
                )}
                {canDelete && (
                    <Button size="sm" variant="ghost" className={onPrimary} onClick={() => setConfirm(true)}>
                        <Trash2 aria-hidden className="h-3.5 w-3.5" />
                        {t('delete')}
                    </Button>
                )}
                <Button size="sm" variant="ghost" className={onPrimary} onClick={onClear}>
                    <X aria-hidden className="h-3.5 w-3.5" />
                    {t('clearSelection')}
                </Button>
            </div>
            <Modal
                open={confirm}
                title={t('deleteSelectedTitle', {count})}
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
                                onDelete()
                            }}
                        >
                            {t('confirm')}
                        </Button>
                    </>
                }
            >
                <p>{t('deleteSelectedConfirm')}</p>
            </Modal>
        </>
    )
}
