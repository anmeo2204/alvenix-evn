import {useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Modal} from '@/components/ui'

export interface ConfirmRequest {
    title: string
    description?: string
    confirmLabel?: string
    /** Destructive or irreversible actions get a danger button. */
    danger?: boolean
    run: () => Promise<unknown> | void
}

/** Confirm dialog in place of window.confirm, following the app's confirm Modal (UserDetail). */
export function ConfirmModal({request, onClose}: {request: ConfirmRequest | null; onClose: () => void}) {
    const {t} = useTranslation('common')
    const [pending, setPending] = useState(false)
    async function confirm() {
        if (!request) return
        setPending(true)
        try {
            await request.run()
        } finally {
            setPending(false)
            onClose()
        }
    }
    return (
        <Modal
            open={request !== null}
            size="sm"
            title={request?.title}
            description={request?.description}
            onClose={onClose}
            footer={
                <>
                    <Button variant="outline" disabled={pending} onClick={onClose}>
                        {t('cancel')}
                    </Button>
                    <Button
                        variant={request?.danger ? 'danger' : 'primary'}
                        loading={pending}
                        onClick={() => void confirm()}
                    >
                        {request?.confirmLabel ?? t('confirm')}
                    </Button>
                </>
            }
        />
    )
}
