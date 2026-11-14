/**
 * Presentational feature flags for shell chrome — which header items, header mega
 * menus, and sidebar extras render/mount.
 *
 * Demo-only surfaces (apps launcher, mega menus, mock notifications, sidebar user card)
 * stay off until wired to real product data. The header profile menu is wired to the session.
 */
export interface Features {
    /** Header right-cluster items (each gated where it renders in Header.tsx; the
     *  coupled overlays in AppLayout mount only when their trigger flag is on). */
    header: {
        search: boolean
        designSystem: boolean
        apps: boolean
        language: boolean
        fullscreen: boolean
        customizer: boolean
        themeToggle: boolean
        notifications: boolean
        profile: boolean
    }
    /** Header mega-nav menus (filtered in HeaderMegaNav.tsx). */
    megaMenus: {
        quick: boolean
        resources: boolean
        mega: boolean
        multilevel: boolean
    }
    /** Sidebar extras (gated in Sidebar.tsx). */
    sidebar: {
        search: boolean
        favorites: boolean
        userCard: boolean
    }
}

export const features: Features = {
    header: {
        search: true,
        designSystem: true,
        apps: false,
        language: true,
        fullscreen: true,
        customizer: true,
        themeToggle: true,
        notifications: false,
        profile: true,
    },
    megaMenus: {quick: false, resources: false, mega: false, multilevel: false},
    sidebar: {search: true, favorites: true, userCard: false},
}
