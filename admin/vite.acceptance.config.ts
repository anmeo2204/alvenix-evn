import {defineConfig} from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import {fileURLToPath} from 'node:url'

/** Test-only entry: the production build and route registry never import the harness. */
export default defineConfig({
    plugins: [
        react(),
        tailwindcss(),
        {
            name: 'acceptance-entry',
            configureServer(server) {
                server.middlewares.use((request, _response, next) => {
                    if (
                        request.url &&
                        !request.url.startsWith('/api/') &&
                        (process.env.ADMIN_REAL_INTEGRATION === '1' ||
                            request.url.startsWith('/__acceptance')) &&
                        !request.url.includes('.') &&
                        !request.url.startsWith('/@')
                    ) {
                        request.url = '/tests/harness/index.html'
                    }
                    next()
                })
            },
        },
    ],
    resolve: {alias: {'@': fileURLToPath(new URL('./src', import.meta.url))}},
    server: {
        proxy: {
            '/api': {target: process.env.API_PROXY_TARGET || 'http://127.0.0.1:8080', changeOrigin: false},
        },
    },
})
