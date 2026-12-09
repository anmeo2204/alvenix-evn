import {useTranslation} from 'react-i18next'
import {Alert, Button} from '@/components/ui'
import {LoadingRows} from '@/components/ApiErrorAlert'
import {ApiError} from '@/lib/api'

const forbiddenHint =
    'Permission denied. Your draft is retained. Held, system and developer roles cannot have their permissions changed.'

export function RoleError({error, retry}: {error: unknown; retry?: () => void}) {
    const {t} = useTranslation('common')
    if (!error) return null
    const base =
        error instanceof ApiError && error.status === 409
            ? 'Conflict: the role is assigned or the name already exists.'
            : error instanceof Error
              ? error.message
              : t('requestFailed')
    return (
        <Alert
            tone="danger"
            action={
                retry && (
                    <Button size="sm" variant="outline" onClick={retry}>
                        {t('retry')}
                    </Button>
                )
            }
        >
            <p>{base}</p>
            {error instanceof ApiError && error.status === 403 && <p>{forbiddenHint}</p>}
            {error instanceof ApiError &&
                error.details?.map((d) => (
                    <p key={`${d.field}:${d.code}`}>
                        {d.field}: {d.code}
                    </p>
                ))}
        </Alert>
    )
}
export function LoadState({loading, error, reload}: {loading: boolean; error?: unknown; reload: () => void}) {
    const {t} = useTranslation('common')
    return (
        <>
            {loading && <LoadingRows label={`${t('loading')}…`} />}
            <RoleError error={error} retry={reload} />
        </>
    )
}
