import {useTranslation} from 'react-i18next'
import {ApiError} from '@/lib/api'
import {Button} from '@/components/ui'

/** Shows the API message (409 messages are fixed server strings) and per-field `details`. */
export function ApiErrorAlert({error}: {error: unknown}) {
    const {t} = useTranslation('common')
    if (!error) return null
    return (
        <div role="alert" className="text-sm text-danger">
            <p>{error instanceof Error ? error.message : t('requestFailed')}</p>
            {error instanceof ApiError &&
                error.details?.map((d) => (
                    <p key={`${d.field}:${d.code}`}>
                        {d.field}: {d.code}
                    </p>
                ))}
        </div>
    )
}

export function LoadState({loading, error, reload}: {loading: boolean; error?: unknown; reload: () => void}) {
    const {t} = useTranslation('common')
    return (
        <>
            {loading && <p role="status">{t('loading')}…</p>}
            <ApiErrorAlert error={error} />
            {!!error && <Button onClick={reload}>{t('retry')}</Button>}
        </>
    )
}
