import type {LucideIcon} from 'lucide-react'

export type Accent = 'primary' | 'success' | 'warning' | 'info' | 'danger'

export interface QuickCreateItem {
    /** i18n key in the `header` namespace. */
    key: string
    /** Optional route to navigate to; items without one are stubbed (toast). */
    to?: string
    icon: LucideIcon
    accent: Accent
}

/** Quick-create shortcuts — empty in the base app. */
export const quickCreate: QuickCreateItem[] = []
