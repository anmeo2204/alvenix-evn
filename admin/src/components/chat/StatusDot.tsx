import {cn} from '@/lib/cn'

/** Base presence values used by the shell profile/user card. */
export type ChatStatus = 'online' | 'away' | 'offline'

/** Presence values — chat statuses plus the profile-menu `busy` state. */
export type PresenceStatus = ChatStatus | 'busy'

/** Presence colours, shared by the chat rail, the widget and the profile menu. */
export const statusColor: Record<PresenceStatus, string> = {
    online: 'bg-success',
    away: 'bg-warning',
    busy: 'bg-danger',
    offline: 'bg-muted-foreground/40',
}

/** Absolutely-positioned presence dot. Caller positions it via `className`. */
export function StatusDot({status, className}: {status: PresenceStatus; className?: string}) {
    return (
        <span
            className={cn('absolute rounded-full ring-2 ring-surface', statusColor[status], className)}
            aria-hidden
        />
    )
}
