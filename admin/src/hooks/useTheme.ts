import {useSyncExternalStore} from 'react'

export type ThemeMode = 'light' | 'dark' | 'system'
type Theme = 'light' | 'dark'

const KEY = 'theme'

function systemPrefersDark(): boolean {
    return typeof window !== 'undefined' && window.matchMedia('(prefers-color-scheme: dark)').matches
}

function loadMode(): ThemeMode {
    try {
        const m = localStorage.getItem(KEY)
        if (m === 'light' || m === 'dark' || m === 'system') return m
    } catch {
        /* ignore */
    }
    return 'light'
}

function resolve(mode: ThemeMode): Theme {
    return mode === 'system' ? (systemPrefersDark() ? 'dark' : 'light') : mode
}

// Module-level store so every consumer (header toggle, customizer, layout-settings)
// shares ONE value and updates live together. Supports a 'system' mode that follows
// the OS preference and reacts to OS changes.
let currentMode: ThemeMode = loadMode()
let currentTheme: Theme = resolve(currentMode)
const listeners = new Set<() => void>()

function emit() {
    listeners.forEach((l) => l())
}

function applyClass() {
    document.documentElement.classList.toggle('dark', currentTheme === 'dark')
}

// Re-resolve when the OS theme changes (only matters while in 'system' mode).
if (typeof window !== 'undefined') {
    window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
        if (currentMode !== 'system') return
        currentTheme = resolve(currentMode)
        applyClass()
        emit()
    })
    applyClass() // sync with the pre-paint class
}

function setMode(next: ThemeMode) {
    currentMode = next
    currentTheme = resolve(next)
    try {
        localStorage.setItem(KEY, next)
    } catch {
        /* ignore */
    }
    applyClass()
    emit()
}

function subscribe(listener: () => void) {
    listeners.add(listener)
    return () => listeners.delete(listener)
}

/**
 * Reads/writes the `.dark` class on <html> and persists the choice (shared store).
 * `theme` is the resolved light/dark; `mode` is the user's choice (light/dark/system).
 */
export function useTheme() {
    const theme = useSyncExternalStore(
        subscribe,
        () => currentTheme,
        () => currentTheme,
    )
    const mode = useSyncExternalStore(
        subscribe,
        () => currentMode,
        () => currentMode,
    )

    return {
        theme,
        mode,
        setMode,
        // Back-compat helpers used across the app.
        setTheme: (next: Theme) => setMode(next),
        toggleTheme: () => setMode(theme === 'dark' ? 'light' : 'dark'),
    }
}
