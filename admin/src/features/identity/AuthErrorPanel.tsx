import {useTranslation} from 'react-i18next'
import {Alert, Button} from '@/components/ui'
import {useAuth} from './useAuth'

/** Shown when the session check fails on the network or with a 5xx; `retry` re-runs `/auth/me`. */
export function AuthErrorPanel() {
    const {t} = useTranslation('auth')
    const {retry} = useAuth()
    return (
        <div className="flex min-h-dvh items-center justify-center px-5">
            <Alert
                tone="danger"
                title={t('sessionErrorTitle')}
                className="w-full max-w-md"
                action={
                    <Button size="sm" variant="outline" onClick={retry}>
                        {t('retry')}
                    </Button>
                }
            >
                {t('sessionErrorBody')}
            </Alert>
        </div>
    )
}
