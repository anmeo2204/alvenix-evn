import {useEffect, useState} from 'react'
import {createRoot} from 'react-dom/client'
import {BrowserRouter, Link, Route, Routes} from 'react-router-dom'
import {Home} from 'lucide-react'
import {AuthProvider} from '@/features/identity/AuthProvider'
import {RequireAuth} from '@/features/identity/RequireAuth'
import {LoginRoute} from '@/features/identity/LoginRoute'
import {PermissionGate, RequirePermission} from '@/features/identity/PermissionGate'
import {useAuth} from '@/features/identity/useAuth'
import {filterMenu} from '@/features/identity/usePermissionMenu'
import {usePermission} from '@/features/identity/PermissionGate'
import {apiRequest, ApiError, classifyForbidden} from '@/lib/api'
import {LayoutProvider} from '@/context/LayoutContext'
import {appRoutes} from '@/routes'
import {menu} from '@/data/menu'
import '@/i18n'

function Categories() {
    const [result, setResult] = useState('Loading categories')
    const readable = usePermission()('categories.read')
    useEffect(() => {
        if (!readable) return
        let active = true
        const controller = new AbortController()
        apiRequest('/categories', {requiredPermission: 'categories.read', signal: controller.signal})
            .then(() => {
                if (active) setResult('Categories loaded')
            })
            .catch((error: unknown) => {
                if (active) setResult(error instanceof Error ? error.message : 'Request failed')
            })
        return () => {
            active = false
            controller.abort()
        }
    }, [readable])
    async function create() {
        try {
            await apiRequest('/categories', {
                method: 'POST',
                requiredPermission: 'categories.create',
                body: {name: 'Acceptance category', slug: 'acceptance-category'},
            })
            setResult('Category created')
        } catch (error) {
            setResult(
                error instanceof ApiError
                    ? `${classifyForbidden(error) ?? 'request'}: ${error.message}`
                    : 'Request failed',
            )
        }
    }
    return (
        <>
            <h1>Protected categories</h1>
            <p role="status">{result}</p>
            <PermissionGate requiredPermission="categories.create">
                <button onClick={() => void create()}>Create category</button>
            </PermissionGate>
        </>
    )
}
function Shell() {
    const auth = useAuth()
    const can = usePermission()
    const sections = filterMenu(
        [
            {
                key: 'root',
                heading: 'Tools',
                icon: Home,
                items: [
                    {
                        key: 'categories',
                        label: 'Categories menu',
                        to: '/__acceptance/categories',
                        requiredPermission: 'categories.read',
                    },
                ],
            },
        ],
        can,
    )
    return (
        <>
            <p>Identity: {auth.user?.email}</p>
            <Link to="/">Home</Link>
            {[
                ...filterMenu(menu, can).map((s) => ({...s, items: s.items.filter((i) => i.to !== '/')})),
                ...sections,
            ].flatMap((s) =>
                s.items.map((i) => (
                    <Link key={i.key} to={i.to!}>
                        {i.label}
                    </Link>
                )),
            )}
            <button disabled={auth.transitioning} onClick={() => void auth.refresh()}>
                Refresh permissions
            </button>
            <button disabled={auth.transitioning} onClick={() => void auth.logout().catch(() => {})}>
                Logout
            </button>
            <Routes>
                {appRoutes.map((route) => (
                    <Route
                        key={route.path}
                        path={route.path}
                        element={
                            <RequirePermission requiredPermission={route.requiredPermission}>
                                {route.element}
                            </RequirePermission>
                        }
                    />
                ))}
                <Route
                    path="/__acceptance/categories"
                    element={
                        <RequirePermission requiredPermission="categories.read">
                            <Categories />
                        </RequirePermission>
                    }
                />
                <Route path="*" element={<h1>Known identity Home</h1>} />
            </Routes>
        </>
    )
}
createRoot(document.getElementById('root')!).render(
    <BrowserRouter>
        <LayoutProvider>
            <AuthProvider>
                <Routes>
                    <Route path="/auth/login" element={<LoginRoute />} />
                    <Route element={<RequireAuth />}>
                        <Route path="*" element={<Shell />} />
                    </Route>
                </Routes>
            </AuthProvider>
        </LayoutProvider>
    </BrowserRouter>,
)
