import {ApiError, classifyForbidden, isAbortError} from '@/lib/api'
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
    const {t} = useTranslation(['header', 'auth'])
    const {toast} = useToast()
    const navigate = useNavigate()
    const {logout, transitioning} = useAuth()
    const pending = useRef(false)

    const signOut = useCallback(async () => {
        if (pending.current) return
        if (transitioning) return
        pending.current = true
        try {
            await logout()
        } catch (error) {
            if (isAbortError(error)) return
            const kind = error instanceof ApiError ? classifyForbidden(error) : null
            toast({
                title: t('header:signOutFailed'),
                description:
                    kind === 'csrf'
                        ? t('auth:csrfRejected')
                        : kind === 'origin'
                          ? t('auth:originRejected')
                          : t('header:signOutFailedDesc'),
                tone: 'danger',
                action: {label: t('header:signOutRetry'), onClick: () => void signOut()},
            })
            return
        } finally {
            pending.current = false
        }
        toast({title: t('header:signedOut'), tone: 'neutral'})
        navigate('/auth/login', {replace: true})
    }, [logout, transitioning, navigate, toast, t])

    return signOut
}
