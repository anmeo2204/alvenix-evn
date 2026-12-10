import {useTranslation} from 'react-i18next'
import {Badge, Button, Select} from '@/components/ui'
import {usePermission} from '@/features/identity/PermissionGate'
import {deleteMedia, moveMedia, setMediaVisibility, type Media} from './api'
import {MediaThumb} from './MediaThumb'
import {MediaVariants} from './MediaVariants'

const statusTone = {ready: 'success', processing: 'warning', failed: 'danger', uploading: 'neutral'} as const

export function MediaItem({
    media: m,
    folderOptions,
    act,
}: {
    media: Media
    folderOptions?: {value: string; label: string}[]
    act: (action: () => Promise<unknown>) => Promise<boolean>
}) {
    const {t, i18n} = useTranslation('media')
    const can = usePermission()
    const size = `${(m.bytes / 1024).toLocaleString(i18n.language, {maximumFractionDigits: 1})} KB`
    return (
        <li className="space-y-2 text-sm">
            <MediaThumb media={m} />
            <p className="truncate font-medium text-foreground">{m.name}</p>
            <p className="text-xs text-muted-foreground">
                {t(m.kind)} · {size} · {t(m.visibility)}
                {m.created_at && ` · ${new Date(m.created_at).toLocaleString(i18n.language)}`}
            </p>
            <Badge tone={statusTone[m.status]} variant="dot">
                {t(m.status)}
            </Badge>
            {can('media.update') && folderOptions && (
                <Select
                    aria-label={`${t('moveTo')} ${m.name}`}
                    value={m.folder_id ?? ''}
                    options={folderOptions}
                    onChange={(id) => void act(() => moveMedia(m.id, id || null))}
                />
            )}
            <div className="flex flex-wrap gap-2">
                {can('media.read') && m.kind === 'image' && m.status === 'ready' && (
                    <MediaVariants media={m} />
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
            </div>
        </li>
    )
}
