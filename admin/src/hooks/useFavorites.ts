import {useCallback, useSyncExternalStore} from 'react'
import {DEFAULT_FAVORITES} from '@/config/layoutDefaults'

/**
 * Pinned navigation items, keyed by route path. A tiny module-level store
 * (`useSyncExternalStore`) so every star button + the synthesized Favorites
 * section stay in sync live, and survive reloads via localStorage.
 *
 * `DEFAULT_FAVORITES` (seeded so the section isn't empty for first-time users) lives in
 * @/config/layoutDefaults.
 */
const KEY = 'nav-favorites'
let favorites: string[] = load()
const listeners = new Set<() => void>()

function load(): string[] {
    try {
        const raw = localStorage.getItem(KEY)
        if (raw) return JSON.parse(raw) as string[]
    } catch {
        /* ignore */
    }
    return [...DEFAULT_FAVORITES]
}

function persist() {
    try {
        localStorage.setItem(KEY, JSON.stringify(favorites))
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

/** Star/un-star a route path. */
export function toggleFavorite(path: string) {
    favorites = favorites.includes(path) ? favorites.filter((p) => p !== path) : [...favorites, path]
    persist()
    emit()
}

export function useFavorites() {
    const favs = useSyncExternalStore(
        subscribe,
        () => favorites,
        () => favorites,
    )
    const isFavorite = useCallback((p: string) => favs.includes(p), [favs])
    return {favorites: favs, isFavorite, toggleFavorite}
}
