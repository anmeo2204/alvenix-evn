import {useTranslation} from 'react-i18next'
import {ApiError} from '@/lib/api'
import {Button} from '@/components/ui'
import {ApiErrorAlert, LoadingRows} from '@/components/ApiErrorAlert'

export function UserError({error, retry}: {error: unknown; retry?: () => void}) {
    const {t} = useTranslation('users')
    const message =
        error instanceof ApiError
            ? error.status === 409
                ? t('conflict')
                : error.message
            : error instanceof Error
              ? error.message
              : t('failed')
    return (
        <ApiErrorAlert
            error={error}
            message={message}
            action={
                retry && (
                    <Button size="sm" variant="outline" onClick={retry}>
                        {t('retry')}
                    </Button>
                )
            }
        />
    )
}
export function LoadState({loading, error, retry}: {loading: boolean; error: unknown; retry: () => void}) {
    const {t} = useTranslation('users')
    return (
        <>
            {loading && <LoadingRows label={t('loading')} />}
            <UserError error={error} retry={retry} />
        </>
    )
}
