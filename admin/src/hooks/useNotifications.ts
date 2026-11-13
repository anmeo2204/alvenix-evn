import {useCallback, useMemo, useState} from 'react'
import {notifications as seed, type AppNotification, type NotificationStatus} from '@/data/notifications'

/** Owns the notification feed + read state for the header bell and panel. */
export function useNotifications() {
    const [items, setItems] = useState<AppNotification[]>(seed)

    const unreadCount = useMemo(() => items.filter((n) => !n.read).length, [items])

    const markRead = useCallback((id: string) => {
        setItems((prev) => prev.map((n) => (n.id === id ? {...n, read: true} : n)))
    }, [])

    const markAllRead = useCallback(() => {
        setItems((prev) => prev.map((n) => (n.read ? n : {...n, read: true})))
    }, [])

    /** Act on a `request` notification — records the decision and marks it read. */
    const resolve = useCallback((id: string, status: NotificationStatus) => {
        setItems((prev) => prev.map((n) => (n.id === id ? {...n, read: true, status} : n)))
    }, [])

    return {notifications: items, unreadCount, markRead, markAllRead, resolve}
}
