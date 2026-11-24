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

    if (status === 'loading' || (transitioning && status !== 'unauthenticated')) return <PageLoader />
    if (status === 'error') return <AuthErrorPanel />
    if (status === 'authenticated') {
        const from = (location.state as {from?: unknown} | null)?.from
        return <Navigate to={safeRedirectPath(from)} replace />
    }
    return (
        <AuthLayout>
            <LoginView />
        </AuthLayout>
    )
}
