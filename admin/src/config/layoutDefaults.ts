import type {LayoutConfig, Skin} from '@/context/LayoutContext'

/**
 * Default layout config, presets, default skin, and the seeded favorites — the app's baseline shell
 * configuration. Edit these to change the defaults new visitors get on first load.
 */
export const defaultLayout: LayoutConfig = {
    showPrimaryNav: false,
    fixedNav: true,
    autoHideNav: false,
    stickyPageHeader: true,
    fixedFooter: false,
    minSidebar: false,
    dualSidebar: false,
    headerOnly: false,
    darkSidebar: true,
    oledSidebar: false,
    // Chat bubble and rail stay off until a chat feature is added.
    chatBubble: false,
    chatRail: false,
    cursorGlow: false,
    accordionMenu: true,
    toastPosition: 'top-center',
    pageTransition: 'none',
    pageLoader: 'branded',
    routeLoader: true,
    splashFrequency: 'once',
    panelHeaderVariant: 'default',
    panelEqualHeight: false,
}

export const layoutPresets: Record<string, LayoutConfig> = {
    default: defaultLayout,
    minimal: {
        showPrimaryNav: false,
        fixedNav: false,
        autoHideNav: false,
        stickyPageHeader: false,
        fixedFooter: false,
        minSidebar: false,
        dualSidebar: false,
        headerOnly: false,
        darkSidebar: false,
        oledSidebar: false,
        chatBubble: false,
        chatRail: false,
        cursorGlow: false,
        accordionMenu: true,
        toastPosition: 'top-center',
        pageTransition: 'none',
        pageLoader: 'minimal',
        routeLoader: true,
        splashFrequency: 'once',
        panelHeaderVariant: 'default',
        panelEqualHeight: false,
    },
    contentFocus: {
        showPrimaryNav: false,
        fixedNav: true,
        autoHideNav: false,
        stickyPageHeader: true,
        fixedFooter: false,
        minSidebar: true,
        dualSidebar: false,
        headerOnly: false,
        darkSidebar: false,
        oledSidebar: false,
        chatBubble: false,
        chatRail: false,
        cursorGlow: false,
        accordionMenu: true,
        toastPosition: 'top-center',
        pageTransition: 'slide',
        pageLoader: 'branded',
        routeLoader: true,
        splashFrequency: 'always',
        panelHeaderVariant: 'default',
        panelEqualHeight: false,
    },
}

/** Initial skin when the user hasn't chosen one yet. */
export const DEFAULT_SKIN: Skin = 'default'

/** Seeded favorites for first-time users so the sidebar Favorites section isn't empty.
 *  Users with a saved list (even empty) keep their own selection. */
export const DEFAULT_FAVORITES: string[] = ['/']
