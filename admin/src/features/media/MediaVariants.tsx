import {useCallback, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Modal} from '@/components/ui'
import {EmptyState} from '@/components/DataTable'
import {LoadState} from '@/components/ApiErrorAlert'
import {useLoad} from '@/lib/useLoad'
import {listVariants, mediaVariantUrl, type Media} from './api'

/** Button plus Modal listing the published variants of a ready image. */
export function MediaVariants({media: m}: {media: Media}) {
    const {t, i18n} = useTranslation('media')
    const [open, setOpen] = useState(false)
    const fetchVariants = useCallback((signal: AbortSignal) => listVariants(m.id, signal), [m.id])
    const load = useLoad(fetchVariants, open)
    return (
        <>
            <Button
                size="sm"
                variant="outline"
                aria-label={t('variantsLabel', {name: m.name})}
                onClick={() => setOpen(true)}
            >
                {t('variants')}
            </Button>
            <Modal
                open={open}
                size="lg"
                title={t('variantsTitle', {name: m.name})}
                onClose={() => setOpen(false)}
                footer={
                    <Button variant="outline" onClick={() => setOpen(false)}>
                        {t('close')}
                    </Button>
                }
            >
                <LoadState loading={load.loading} error={load.error} reload={load.reload} />
                {load.data &&
                    (load.data.length === 0 ? (
                        <EmptyState message={t('variantsEmpty')} />
                    ) : (
                        <ul className="space-y-3">
                            {load.data.map((v) => (
                                <li key={v.variant} className="flex items-center gap-3 text-sm">
                                    <img
                                        src={mediaVariantUrl(m.id, v.variant)}
                                        alt={v.variant}
                                        className="h-16 w-16 rounded-lg border border-border object-cover"
                                    />
                                    <span className="font-medium text-foreground">{v.variant}</span>
                                    <span className="text-muted-foreground">
                                        {v.mime} ·{' '}
                                        {(v.bytes / 1024).toLocaleString(i18n.language, {
                                            maximumFractionDigits: 1,
                                        })}{' '}
                                        KB
                                    </span>
                                </li>
                            ))}
                        </ul>
                    ))}
            </Modal>
        </>
    )
}
