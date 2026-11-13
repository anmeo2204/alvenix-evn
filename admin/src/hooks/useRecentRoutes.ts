import {useSyncExternalStore} from 'react'

/**
 * Recently-visited route paths (most-recent first, de-duplicated, capped). A
 * module-level store so the ⌘K palette's "Recent" group reflects navigation
 * live and persists across reloads.
 */
const KEY = 'recent-routes'
const MAX = 6
let recents: string[] = load()
const listeners = new Set<() => void>()

function load(): string[] {
    try {
        const raw = localStorage.getItem(KEY)
        if (raw) return JSON.parse(raw) as string[]
    } catch {
        /* ignore */
    }
    return []
}

function persist() {
    try {
        localStorage.setItem(KEY, JSON.stringify(recents))
    } catch {
        /* ignore */
    }
}

function emit() {
    listeners.forEach((l) => l())
}

function subscribe(cb: () => void) {
    listeners.add(cb)
    return () => {
        listeners.delete(cb)
    }
}

/** Record a visited path (moves it to the front; trims to MAX). */
export function pushRoute(path: string) {
    const next = [path, ...recents.filter((p) => p !== path)].slice(0, MAX)
    // Skip a no-op update so we don't notify subscribers needlessly.
    if (next.length === recents.length && next.every((p, i) => p === recents[i])) return
    recents = next
    persist()
    emit()
}

export function useRecentRoutes() {
    const list = useSyncExternalStore(
        subscribe,
        () => recents,
        () => recents,
    )
    return {recents: list, pushRoute}
}
