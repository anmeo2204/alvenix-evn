import {Suspense} from 'react'
import {Route, Routes} from 'react-router-dom'
import {ErrorBoundary} from '@/components/ErrorBoundary'
import {AppLayout} from '@/layout/AppLayout'
import {Error404Page} from '@/pages/errors/Error404Page'
import {PageLoader} from '@/components/loading/PageLoader'
import {appRoutes} from '@/routes'
import {HomeRoute} from '@/pages/HomeRoute'

const lazyEl = (el: React.ReactNode) => <Suspense fallback={<PageLoader />}>{el}</Suspense>

export default function App() {
    return (
        <ErrorBoundary>
            <Routes>
                <Route element={<AppLayout />}>
                    <Route index element={<HomeRoute />} />

                    {appRoutes.map((r) => (
                        <Route key={r.path} path={r.path.slice(1)} element={lazyEl(r.element)} />
                    ))}

                    <Route path="*" element={<Error404Page />} />
                </Route>
            </Routes>
        </ErrorBoundary>
    )
}
