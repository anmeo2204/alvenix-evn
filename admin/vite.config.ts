import {defineConfig, loadEnv} from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import path from 'node:path'

// https://vite.dev/config/
export default defineConfig(({mode}) => {
    // Merge .env files with the shell environment (shell wins) so VITE_* flags work both
    // inline (`VITE_ENABLE_BUILDER=true npm run dev`) and via a local `.env`/`.env.local`.
    const env = {...loadEnv(mode, process.cwd(), ''), ...process.env}

    return {
        // Served at the site root by default. Set VITE_BASE (e.g. /admin/) to serve the
        // app under a subpath; asset() + the router basename follow it automatically.
        base: env.VITE_BASE || '/',
        plugins: [react(), tailwindcss()],
        server: {
            // The browser only talks to this origin; /api/* is forwarded to the Go API with the
            // path unchanged. changeOrigin stays false so the Origin header reaches the API
            // untouched (it must equal APP_ORIGIN for login and CSRF checks).
            proxy: {
                '/api': {
                    target: env.API_PROXY_TARGET || 'http://127.0.0.1:8080',
                    changeOrigin: false,
                },
            },
        },
        resolve: {
            alias: {
                '@': path.resolve(__dirname, './src'),
            },
        },
        build: {
            // Heavy pages are route-split (React.lazy), so a few chunks (echarts/ag-grid/exceljs) are
            // legitimately large; raise the warning bar past them rather than silence per-page splitting.
            chunkSizeWarningLimit: 1200,
            rollupOptions: {
                output: {
                    // Split only the STABLE framework core into a long-cache vendor chunk (it changes far
                    // less often than app code). Deliberately narrow — the big feature libs
                    // (charts/ag-grid/tiptap/emoji-mart/exceljs) stay in their own route chunks so they
                    // keep loading on demand; pulling them here would defeat the route-level splitting.
                    manualChunks(id) {
                        if (!id.includes('node_modules')) return
                        if (
                            /[\\/]node_modules[\\/](react|react-dom|react-router|react-router-dom|scheduler)[\\/]/.test(
                                id,
                            )
                        )
                            return 'vendor-react'
                        if (/[\\/]node_modules[\\/](motion|framer-motion)[\\/]/.test(id))
                            return 'vendor-motion'
                        if (/[\\/]node_modules[\\/](i18next|react-i18next)[\\/]/.test(id))
                            return 'vendor-i18n'
                    },
                },
            },
        },
    }
})
