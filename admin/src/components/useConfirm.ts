import {useState} from 'react'
import type {ConfirmRequest} from './ConfirmModal'

/** State helper: `ask({...})` opens the dialog; render `<ConfirmModal {...confirmProps} />`. */
export function useConfirm() {
    const [request, setRequest] = useState<ConfirmRequest | null>(null)
    return {ask: setRequest, confirmProps: {request, onClose: () => setRequest(null)}}
}
