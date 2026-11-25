import {useTranslation} from 'react-i18next'
import {ApiError} from '@/lib/api'
import {Button} from '@/components/ui'

export function UserError({error}: {error: unknown}) {
    const {t} = useTranslation('users')
    if (!error) return null
    return (
        <div role="alert">
            <p>
                {error instanceof ApiError
                    ? error.status === 409
                        ? t('conflict')
                        : error.message
                    : error instanceof Error
                      ? error.message
                      : t('failed')}
            </p>
            {error instanceof ApiError &&
                error.details?.map((d) => (
                    <p key={`${d.field}:${d.code}`}>
                        {d.field}: {d.code}
                    </p>
                ))}
        </div>
    )
}
export function LoadState({loading, error, retry}: {loading: boolean; error: unknown; retry: () => void}) {
    const {t} = useTranslation('users')
    return (
        <>
            {loading && <p role="status">{t('loading')}</p>}
            <UserError error={error} />
            {error != null && <Button onClick={retry}>{t('retry')}</Button>}
        </>
    )
}
