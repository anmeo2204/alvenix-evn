import {RequirePermission} from '@/features/identity/PermissionGate'
import {Suspense} from 'react'
import {Route, Routes} from 'react-router-dom'
import {ErrorBoundary} from '@/components/ErrorBoundary'
import {AppLayout} from '@/layout/AppLayout'
import {Error404Page} from '@/pages/errors/Error404Page'
import {PageLoader} from '@/components/loading/PageLoader'
import {appRoutes, authRoutes} from '@/routes'
import {AuthProvider} from '@/features/identity/AuthProvider'
import {RequireAuth} from '@/features/identity/RequireAuth'
import {HomeRoute} from '@/pages/HomeRoute'

const lazyEl = (el: React.ReactNode) => <Suspense fallback={<PageLoader />}>{el}</Suspense>

export default function App() {
    return (
        <ErrorBoundary>
            <AuthProvider>
                <Routes>
                    {Object.entries(authRoutes).map(([path, el]) => (
                        <Route key={path} path={path} element={el} />
                    ))}

                    <Route element={<RequireAuth />}>
                        <Route element={<AppLayout />}>
                            <Route index element={<HomeRoute />} />

                            {appRoutes.map((r) => (
                                <Route
                                    key={r.path}
                                    path={r.path.slice(1)}
                                    element={
                                        <RequirePermission requiredPermission={r.requiredPermission}>
                                            {lazyEl(r.element)}
                                        </RequirePermission>
                                    }
                                />
                            ))}

                            <Route path="*" element={<Error404Page />} />
                        </Route>
                    </Route>
                </Routes>
            </AuthProvider>
        </ErrorBoundary>
    )
}
