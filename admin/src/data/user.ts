import type {PresenceStatus} from '@/components/chat/StatusDot'
import {asset} from '@/lib/asset'

/**
 * Display-only shell defaults for ProfileMenu / SidebarUserCard: the avatar image and the default
 * presence. The signed-in user's identity (email) comes from `useAuth()`, never from here.
 */
export interface CurrentUser {
    avatar: string
    /** Default presence; the dropdown persists overrides to localStorage. */
    status: PresenceStatus
}

export const currentUser: CurrentUser = {
    avatar: asset('/avatars/avatar-default.webp'),
    status: 'online',
}
