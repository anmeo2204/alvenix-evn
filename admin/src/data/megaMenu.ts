import type {LucideIcon} from 'lucide-react'

export type Accent = 'primary' | 'success' | 'warning' | 'danger' | 'info'

export interface MegaLink {
    key: string
    labelKey: string
    to: string
    icon?: LucideIcon
    descKey?: string
    badgeKey?: string
    /** Card accent (Quick Access + mega tab cards). */
    accent?: Accent
}

export interface MegaCategory {
    key: string
    labelKey: string
    icon: LucideIcon
    items: MegaLink[]
}

export interface MegaTab {
    key: string
    labelKey: string
    descKey: string
    icon: LucideIcon
    accent: Accent
    /** Right-pane heading + blurb. */
    headingKey: string
    headingDescKey: string
    items: MegaLink[]
}

/** Header mega-menu data — empty in the base app (mega menus disabled via features). */
export const quickAccess: MegaLink[] = []

export const quickAccessFooter = {
    titleKey: 'mmQaFooterTitle',
    descKey: 'mmQaFooterDesc',
    ctaKey: 'mmQaFooterCta',
    to: '/',
}

export const resourcesMenu: MegaCategory[] = []

export const megaTabs: MegaTab[] = []

export const megaFooterLinks: {key: string; labelKey: string; to: string}[] = []
