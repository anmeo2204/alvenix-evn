import type {ReactNode} from 'react'
import {useTranslation} from 'react-i18next'
import {ApiError, errorText} from '@/lib/api'
import {Alert, Button, Skeleton} from '@/components/ui'

/** Shows the API message (409 messages are fixed server strings) and per-field `details`. */
export function ApiErrorAlert({
    error,
    message,
    action,
}: {
    error: unknown
    message?: string
    action?: ReactNode
}) {
    const {t} = useTranslation('common')
    if (!error) return null
    return (
        <Alert tone="danger" action={action}>
            <p>{message ?? errorText(error, t)}</p>
            {error instanceof ApiError &&
                error.details?.map((d) => (
                    <p key={`${d.field}:${d.code}`}>
                        {d.field}: {t(`api_field_${d.code}`, {defaultValue: d.code})}
                    </p>
                ))}
        </Alert>
    )
}

/** Loading skeleton with an accessible status label. */
export function LoadingRows({label, rows = 3}: {label: string; rows?: number}) {
    return (
        <div role="status" aria-busy="true" className="space-y-3 p-4">
            <span className="sr-only">{label}</span>
            {Array.from({length: rows}, (_, i) => (
                <Skeleton key={i} className="h-9 w-full" />
            ))}
        </div>
    )
}

export function LoadState({loading, error, reload}: {loading: boolean; error?: unknown; reload: () => void}) {
    const {t} = useTranslation('common')
    return (
        <>
            {loading && <LoadingRows label={`${t('loading')}…`} />}
            <ApiErrorAlert
                error={error}
                action={
                    <Button size="sm" variant="outline" onClick={reload}>
                        {t('retry')}
                    </Button>
                }
            />
        </>
    )
}
