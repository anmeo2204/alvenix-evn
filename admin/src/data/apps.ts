import type {LucideIcon} from 'lucide-react'
import type {Accent} from './quickCreate'

export interface AppLink {
    /** i18n key in the `header` namespace. */
    key: string
    to?: string
    icon: LucideIcon
    accent: Accent
}

/** App/product shortcuts in the header launcher — empty in the base app. */
export const apps: AppLink[] = []
