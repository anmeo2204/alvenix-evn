import {useSyncExternalStore} from 'react'
import {currentUser} from '@/data/user'
import type {PresenceStatus} from '@/components/chat/StatusDot'

/**
 * Current user's presence, as a shared module store (like `useTheme`) so the
 * header profile menu and the sidebar user-card stay in sync live and persist
 * to localStorage('user-status').
 */
const KEY = 'user-status'
const VALID: PresenceStatus[] = ['online', 'away', 'busy', 'offline']
let status: PresenceStatus = load()
const listeners = new Set<() => void>()

function load(): PresenceStatus {
    try {
        const saved = localStorage.getItem(KEY) as PresenceStatus | null
        if (saved && VALID.includes(saved)) return saved
    } catch {
        /* ignore */
    }
    return currentUser.status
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

export function setPresence(next: PresenceStatus) {
    status = next
    try {
        localStorage.setItem(KEY, next)
    } catch {
        /* ignore */
    }
    emit()
}

export function usePresence() {
    const value = useSyncExternalStore(
        subscribe,
        () => status,
        () => status,
    )
    return {status: value, setPresence}
}
