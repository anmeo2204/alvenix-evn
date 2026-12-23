import {useRef} from 'react'
import {Navigate, useLocation} from 'react-router-dom'
import {LoginView} from '@/components/auth/LoginView'
import {AuthLayout} from '@/components/auth/AuthLayout'
import {PageLoader} from '@/components/loading/PageLoader'
import {AuthErrorPanel} from './AuthErrorPanel'
import {safeRedirectPath} from './redirect'
import {useAuth} from './useAuth'

/** `/auth/login`: the form for guests, a redirect to the original page (or `/`) once signed in. */
export function LoginRoute() {
    const {status, transitioning} = useAuth()
    const location = useLocation()
    // Once the form is up, a re-check after a failed login must not swap it for the loader.
    const formShown = useRef(false)

    if ((status === 'loading' && !formShown.current) || (transitioning && status !== 'unauthenticated'))
        return <PageLoader />
    if (status === 'error') return <AuthErrorPanel />
    if (status === 'authenticated') {
        const from = (location.state as {from?: unknown} | null)?.from
        return <Navigate to={safeRedirectPath(from)} replace />
    }
    formShown.current = true
    return (
        <AuthLayout>
            <LoginView />
        </AuthLayout>
    )
}
