import {defineConfig, devices} from '@playwright/test'

export default defineConfig({
    testDir: './tests',
    testIgnore: ['integration/**'],
    fullyParallel: false,
    workers: 1,
    retries: 0,
    forbidOnly: !!process.env.CI,
    timeout: 30_000,
    reporter: [['list'], ['html', {open: 'never'}]],
    use: {
        launchOptions: {executablePath: process.env.ADMIN_CHROMIUM_EXECUTABLE_PATH},
        baseURL: 'http://127.0.0.1:4173',
        serviceWorkers: 'block',
        locale: 'en-US',
        trace: 'retain-on-failure',
        screenshot: 'only-on-failure',
    },
    projects: [{name: 'chromium', use: {...devices['Desktop Chrome']}}],
    webServer: {
        command:
            'npm run dev -- --config vite.acceptance.config.ts --host 127.0.0.1 --port 4173 --strictPort',
        url: 'http://127.0.0.1:4173',
        reuseExistingServer: false,
        timeout: 30_000,
        env: {VITE_BASE: '/', VITE_GTM_ID: ''},
    },
})
