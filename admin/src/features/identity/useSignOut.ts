import {useCallback, useRef} from 'react'
import {useNavigate} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {useToast} from '@/components/ui'
import {useAuth} from './useAuth'

/**
 * Sign-out for the header menu and the sidebar card: logs out on the server, then goes to the
 * login page. On failure the session is kept and a toast offers a retry.
 */
export function useSignOut() {
    const {t} = useTranslation('header')
    const {toast} = useToast()
    const navigate = useNavigate()
    const {logout} = useAuth()
    const pending = useRef(false)

    const signOut = useCallback(async () => {
        if (pending.current) return
        pending.current = true
        try {
            await logout()
        } catch {
            toast({
                title: t('header:signOutFailed'),
                description: t('header:signOutFailedDesc'),
                tone: 'danger',
                action: {label: t('header:signOutRetry'), onClick: () => void signOut()},
            })
            return
        } finally {
            pending.current = false
        }
        toast({title: t('header:signedOut'), tone: 'neutral'})
        navigate('/auth/login', {replace: true})
    }, [logout, navigate, toast, t])

    return signOut
}
