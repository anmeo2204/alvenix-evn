import {defineConfig, devices} from '@playwright/test'

/** Servers/schema are owned by scripts/integration.py, never reused from a developer stack. */
export default defineConfig({
    testDir: './tests/integration',
    fullyParallel: false,
    workers: 1,
    retries: 0,
    forbidOnly: true,
    timeout: 60_000,
    reporter: [['list']],
    use: {
        launchOptions: {executablePath: process.env.ADMIN_CHROMIUM_EXECUTABLE_PATH},
        baseURL: `http://127.0.0.1:${process.env.ADMIN_INTEGRATION_WEB_PORT}`,
        serviceWorkers: 'block',
        trace: 'off',
        screenshot: 'off',
        video: 'off',
    },
    projects: [{name: 'real-chromium', use: {...devices['Desktop Chrome']}}],
})
