import {useCallback, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, CardHeader} from '@/components/ui'
import {LoadState} from '@/components/ApiErrorAlert'
import {usePermission} from '@/features/identity/PermissionGate'
import {mediaFileUrl, type MediaRef} from '@/features/media/api'
import {MediaPicker} from '@/features/media/MediaPicker'
import {useLoad} from '@/lib/useLoad'
import {getContentMedia, putContentMedia} from './api'

export function ContentMedia({contentId}: {contentId: string}) {
    const {t} = useTranslation('content')
    const can = usePermission()
    const load = useCallback((signal: AbortSignal) => getContentMedia(contentId, signal), [contentId])
    const {data, loading, error, reload} = useLoad(load)
    const [picking, setPicking] = useState(false)
    // Picking needs media.list for the library; without it only the current ids are shown.
    const canPick = can('content.update') && can('media.list')

    async function save(refs: MediaRef[]) {
        await putContentMedia(contentId, refs)
        setPicking(false)
        reload()
    }
    return (
        <Card role="region" aria-label={t('media')}>
            <CardHeader title={t('media')} />
            <CardBody className="space-y-3">
                <LoadState loading={loading} error={error} reload={reload} />
                {data && data.media.length === 0 && (
                    <p className="text-sm text-muted-foreground">{t('none')}</p>
                )}
                <ul className="space-y-1">
                    {data?.media.map((ref) => (
                        <li key={`${ref.role}:${ref.media_id}`} className="flex items-center gap-3">
                            {can('media.read') && (
                                <img
                                    src={mediaFileUrl(ref.media_id)}
                                    alt=""
                                    className="h-12 w-12 rounded-md object-cover"
                                />
                            )}
                            <span className="text-sm text-muted-foreground">
                                {ref.role} #{ref.position} · {ref.media_id}
                            </span>
                        </li>
                    ))}
                </ul>
                {canPick && data && (
                    <Button variant="outline" size="sm" onClick={() => setPicking(true)}>
                        {t('chooseMedia')}
                    </Button>
                )}
                {picking && data && (
                    <MediaPicker open value={data.media} onClose={() => setPicking(false)} onSave={save} />
                )}
            </CardBody>
        </Card>
    )
}
