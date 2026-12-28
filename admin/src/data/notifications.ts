export type NotificationType = 'order' | 'mention' | 'message' | 'request' | 'system' | 'alert'

/** Resolution state for actionable (request) notifications. */
export type NotificationStatus = 'approved' | 'rejected'

export interface AppNotification {
    id: string
    type: NotificationType
    /** i18n key (in `notifications`) for the title. */
    titleKey: string
    /** i18n key (in `notifications`) for the body line. */
    bodyKey: string
    /** Relative time label shown in the row, e.g. "2m". */
    time: string
    read: boolean
    /** Avatar for person-driven notifications (mention/message/request); else a type icon is shown. */
    avatar?: string
    /** Once a `request` is acted on, its decision — switches the row to a resolved state. */
    status?: NotificationStatus
}

/** Header bell feed — empty until a real notifications source is wired. */
export const notifications: AppNotification[] = []
