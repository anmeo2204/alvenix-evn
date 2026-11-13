import {useTranslation} from 'react-i18next'
import {Button, Modal} from '@/components/ui'

export interface ResetConfirmModalProps {
    open: boolean
    onClose: () => void
    onConfirm: () => void
}

/**
 * Confirmation dialog for "Reset to defaults" — the action now wipes all app-saved storage
 * (settings + Scrumboard/Calendar boards + favorites), so it warns before proceeding.
 * Shared by the Layout Customizer panel and the Layout Settings page.
 */
export function ResetConfirmModal({open, onClose, onConfirm}: ResetConfirmModalProps) {
    const {t} = useTranslation('common')
    return (
        <Modal
            open={open}
            onClose={onClose}
            title={t('resetConfirmTitle')}
            footer={
                <>
                    <Button variant="ghost" onClick={onClose} className="cursor-pointer">
                        {t('cancel')}
                    </Button>
                    <Button variant="danger" onClick={onConfirm} className="cursor-pointer">
                        {t('resetConfirmConfirm')}
                    </Button>
                </>
            }
        >
            <p className="text-sm text-muted-foreground">{t('resetConfirmDesc')}</p>
        </Modal>
    )
}
