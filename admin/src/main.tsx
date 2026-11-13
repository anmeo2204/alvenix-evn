import {StrictMode} from 'react'
import {createRoot} from 'react-dom/client'
import {BrowserRouter} from 'react-router-dom'
import App from './App.tsx'
import {MotionProvider} from '@/components/motion'
import {AppSplash} from '@/components/loading/AppSplash'
import {ToastProvider, Toaster} from '@/components/ui'
import {LayoutProvider} from '@/context/LayoutContext'
import {brand} from '@/config/brand'
import {initAnalytics} from '@/lib/analytics'
import '@/i18n'
import './styles/index.css'
// react-datepicker base styles — imported before main.scss so `_datepicker.scss` token overrides win.
import 'react-datepicker/dist/react-datepicker.css'
import './styles/main.scss'

// Brand is the single source of truth for the product name; the index.html
// <title> is only a pre-paint fallback.
document.title = `${brand.name} — ${brand.tagline}`

// Inject GTM + wire scroll/outbound listeners — no-op unless VITE_GTM_ID is set
// (analytics stays off by default; local + default builds send nothing).
initAnalytics()

createRoot(document.getElementById('root')!).render(
    <StrictMode>
        {/* basename auto-follows Vite `base`: '/' by default, or a subpath when VITE_BASE is set. */}
        <BrowserRouter basename={import.meta.env.BASE_URL.replace(/\/+$/, '') || '/'}>
            <LayoutProvider>
                <MotionProvider>
                    <ToastProvider>
                        <App />
                        {/* Branded initial-load splash (style + frequency from layout settings). */}
                        <AppSplash />
                        {/* Mounted at the root (not in AppLayout) so toasts survive route
                    changes — e.g. the sign-out toast as it navigates to /auth/login.
                    Position comes from layout settings (config.toastPosition). */}
                        <Toaster />
                    </ToastProvider>
                </MotionProvider>
            </LayoutProvider>
        </BrowserRouter>
    </StrictMode>,
)
