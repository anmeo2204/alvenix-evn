import {Navigate, Outlet, useLocation} from 'react-router-dom'
import {PageLoader} from '@/components/loading/PageLoader'
import {AuthErrorPanel} from './AuthErrorPanel'
import {useAuth} from './useAuth'

/** Layout route: renders nested routes only for an authenticated session. */
export function RequireAuth() {
    const {status, transitioning} = useAuth()
    const location = useLocation()

    if (status === 'loading' || transitioning) return <PageLoader />
    if (status === 'error') return <AuthErrorPanel />
    if (status === 'unauthenticated') {
        const from = `${location.pathname}${location.search}${location.hash}`
        return <Navigate to="/auth/login" replace state={{from}} />
    }
    return <Outlet />
}
