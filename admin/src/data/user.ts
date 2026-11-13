import type {PresenceStatus} from '@/components/chat/StatusDot'
import {asset} from '@/lib/asset'

/**
 * Display-only shell identity for ProfileMenu / SidebarUserCard when those
 * features are enabled. Not a session, token, or auth source — wire a real
 * user context before turning `features.header.profile` / `sidebar.userCard` on.
 */
export interface CurrentUser {
    name: string
    email: string
    /** i18n key for the role label, e.g. `header:roleAdmin`. */
    roleKey: string
    avatar: string
    /** Default presence; the dropdown persists overrides to localStorage. */
    status: PresenceStatus
}

export const currentUser: CurrentUser = {
    name: 'User',
    email: '',
    roleKey: 'header:roleAdmin',
    avatar: asset('/avatars/avatar-default.webp'),
    status: 'online',
}
