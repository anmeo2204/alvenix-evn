import {useCallback} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Skeleton} from '@/components/ui'
import {ApiErrorAlert} from '@/components/ApiErrorAlert'
import {useLoad} from '@/lib/useLoad'
import {listVariants, mediaVariantUrl, type Media} from './api'
import {formatSize} from './mediaView'

/** Variants of a ready image, loaded when mounted (inside the detail modal). */
export function MediaVariants({media: m}: {media: Media}) {
    const {t, i18n} = useTranslation('media')
    const {t: tc} = useTranslation('common')
    const fetchVariants = useCallback((signal: AbortSignal) => listVariants(m.id, signal), [m.id])
    const load = useLoad(fetchVariants)
    return (
        <section aria-label={t('variants')} className="space-y-2">
            <h3 className="text-sm font-semibold text-foreground">{t('variants')}</h3>
            {load.loading && (
                <div role="status" aria-busy="true" className="space-y-2">
                    <span className="sr-only">{tc('loading')}…</span>
                    {[0, 1].map((i) => (
                        <Skeleton key={i} className="h-12 w-full" />
                    ))}
                </div>
            )}
            <ApiErrorAlert
                error={load.error}
                action={
                    <Button size="sm" variant="outline" onClick={load.reload}>
                        {tc('retry')}
                    </Button>
                }
            />
            {load.data &&
                (load.data.length === 0 ? (
                    <p className="text-sm text-muted-foreground">{t('variantsEmpty')}</p>
                ) : (
                    <ul className="space-y-2">
                        {load.data.map((v) => (
                            <li key={v.variant} className="flex items-center gap-3 text-sm">
                                <img
                                    src={mediaVariantUrl(m.id, v.variant)}
                                    alt={v.variant}
                                    className="h-12 w-12 shrink-0 rounded-lg border border-border object-cover"
                                />
                                <span className="font-medium text-foreground">{v.variant}</span>
                                <span className="min-w-0 truncate text-muted-foreground">
                                    {v.mime} · {formatSize(v.bytes, i18n.language)}
                                </span>
                            </li>
                        ))}
                    </ul>
                ))}
        </section>
    )
}
