import {render, screen, waitFor, within} from '@testing-library/react'
import {MemoryRouter} from 'react-router-dom'
import {afterEach, describe, expect, it, vi} from 'vitest'
import App from '@/App'
import {ToastProvider} from '@/components/ui'
import {MotionProvider} from '@/components/motion'
import {LayoutProvider} from '@/context/LayoutContext'
import {menu, type MenuItem} from '@/data/menu'
import {LoginRoute} from '@/features/identity/LoginRoute'
import type {Permission} from '@/features/identity/permissions'
import {filterMenu} from '@/features/identity/usePermissionMenu'
import {rolesMenuItems, rolesRoutes} from '@/features/roles/registration'
import {contentMenuItems, contentRoutes} from '@/features/content/registration'
import {calendarMenuItems, calendarRoutes} from '@/features/calendar/registration'
import {taxonomyMenuItems, taxonomyRoutes} from '@/features/taxonomy/registration'
import {mediaMenuItems, mediaRoutes} from '@/features/media/registration'
import {staffMenuItems, staffRoutes} from '@/features/staff/registration'
import {rosterMenuItems, rosterRoutes} from '@/features/roster/registration'
import {rosterreportMenuItems, rosterreportRoutes} from '@/features/rosterreport/registration'
import {appRoutes, authRoutes, routePresentation} from '@/routes'

function flatten(items: MenuItem[]): MenuItem[] {
    // Leaves only: group nodes (children, no route) are layout, not entries.
    return items.flatMap((item) => (item.children ? flatten(item.children) : [item]))
}
const scenarios: {name: string; authenticated: boolean; permissions: Permission[]}[] = [
    {name: 'guest', authenticated: false, permissions: []},
    {name: 'denied', authenticated: true, permissions: []},
    {name: 'manage alone', authenticated: true, permissions: ['roles.manage']},
    {name: 'read', authenticated: true, permissions: ['roles.read']},
]
const originalScrollIntoView = Object.getOwnPropertyDescriptor(Element.prototype, 'scrollIntoView')
afterEach(() => {
    if (originalScrollIntoView) {
        Object.defineProperty(Element.prototype, 'scrollIntoView', originalScrollIntoView)
    } else {
        Reflect.deleteProperty(Element.prototype, 'scrollIntoView')
    }
})

describe('combined production registration', () => {
    it('keeps Users followed by the original Roles route objects exactly once', () => {
        expect(appRoutes.map(({path, requiredPermission}) => [path, requiredPermission])).toEqual([
            ['/users', 'users.read'],
            ['/users/new', 'users.manage'],
            ['/users/:id', 'users.read'],
            ['/roles', 'roles.read'],
            ['/roles/new', 'roles.manage'],
            ['/roles/:id', 'roles.read'],
            ['/permissions', 'roles.read'],
            ['/contents', 'content.list'],
            ['/contents/new', 'content.create'],
            ['/contents/trash', 'content.restore'],
            ['/contents/:id', 'content.read'],
            ['/categories', 'categories.list'],
            ['/tags', 'tags.list'],
            ['/media', 'media.list'],
            ['/media/trash', 'media.restore'],
            ['/staff', 'staff.list'],
            ['/staff/new', 'staff.create'],
            ['/staff/:id', 'staff.read'],
            ['/calendar/holidays', 'calendar.list'],
            ['/roster', 'roster.read'],
            ['/rosterreport', 'rosterreport.read'],
            ['/profile', undefined],
        ])
        for (const route of [
            ...rolesRoutes,
            ...contentRoutes,
            ...taxonomyRoutes,
            ...mediaRoutes,
            ...staffRoutes,
            ...calendarRoutes,
            ...rosterRoutes,
            ...rosterreportRoutes,
        ]) {
            expect(appRoutes.filter((entry) => entry === route)).toHaveLength(1)
        }
        expect(Object.keys(authRoutes)).toEqual(['/auth/login'])
        expect(authRoutes['/auth/login']).toEqual(<LoginRoute />)
        expect([...routePresentation]).toEqual(
            appRoutes
                .filter((r) => r.headerOnly || r.fixedFooter || r.hideWidgets || r.fullBleed)
                .map((r) => [
                    r.path,
                    {
                        headerOnly: r.headerOnly,
                        fixedFooter: r.fixedFooter,
                        hideWidgets: r.hideWidgets,
                        fullBleed: r.fullBleed,
                    },
                ]),
        )
        expect(routePresentation.size).toBe(0)
    })

    it('keeps Home/Users and each original Roles menu item once with its explicit gate', () => {
        const items = flatten(menu.flatMap((section) => section.items))
        expect(items.map(({key, to, requiredPermission}) => [key, to, requiredPermission])).toEqual([
            ['home', '/', undefined],
            ['users', '/users', 'users.read'],
            ['roles', '/roles', 'roles.read'],
            ['permissions', '/permissions', 'roles.read'],
            ['contents', '/contents', 'content.list'],
            ['categories', '/categories', 'categories.list'],
            ['tags', '/tags', 'tags.list'],
            ['media', '/media', 'media.list'],
            ['roster', '/roster', 'roster.list'],
            ['staff', '/staff', 'staff.list'],
            ['calendar-holidays', '/calendar/holidays', 'calendar.list'],
            ['rosterreport', '/rosterreport', 'rosterreport.read'],
        ])
        for (const item of [
            ...rolesMenuItems,
            ...contentMenuItems,
            ...taxonomyMenuItems,
            ...mediaMenuItems,
            ...staffMenuItems,
            ...calendarMenuItems,
            ...rosterMenuItems,
            ...rosterreportMenuItems,
        ]) {
            expect(items.filter((entry) => entry === item)).toHaveLength(1)
        }
    })

    it('shows each new menu entry only with its own read permission', () => {
        const to = (permissions: Permission[]) =>
            flatten(filterMenu(menu, (p) => permissions.includes(p)).flatMap((section) => section.items)).map(
                (item) => item.to,
            )
        expect(to([])).toEqual(['/'])
        expect(to(['content.create'])).toEqual(['/'])
        expect(to(['content.list'])).toEqual(['/', '/contents'])
        expect(
            to([
                'categories.list',
                'tags.list',
                'media.list',
                'calendar.list',
                'calendar.read',
                'roster.list',
            ]),
        ).toEqual(['/', '/categories', '/tags', '/media', '/roster', '/calendar/holidays'])
    })

    it('puts the roster items at the top level, not in a group or in Content', () => {
        const items = menu[0].items
        const group = (key: string) => items.find((i) => i.key === key)?.children?.map((c) => c.key)
        expect(group('groupContent')).toEqual(['contents', 'categories', 'tags', 'media'])
        expect(items.map((i) => i.key)).toEqual([
            'home',
            'groupAccess',
            'groupContent',
            'roster',
            'staff',
            'calendar-holidays',
            'rosterreport',
        ])
    })

    for (const path of ['/roles', '/permissions']) {
        it.each(scenarios)(
            `${path}: $name uses production guards, menu and transport`,
            async ({authenticated, permissions}) => {
                vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
                Object.defineProperty(Element.prototype, 'scrollIntoView', {
                    configurable: true,
                    value: vi.fn(),
                })
                // jsdom has no viewport observer; route/permission behavior remains real.
                vi.stubGlobal(
                    'IntersectionObserver',
                    class {
                        observe() {}
                        unobserve() {}
                        disconnect() {}
                    },
                )
                const fetch = vi.fn(async (url: string) => {
                    if (url === '/api/v1/auth/me') {
                        return authenticated
                            ? new Response(
                                  JSON.stringify({
                                      data: {
                                          user: {id: 'fixture-user', email: 'person@example.test'},
                                          csrf_token: 'fixture-csrf',
                                          permissions,
                                      },
                                  }),
                              )
                            : new Response(
                                  JSON.stringify({
                                      error: {code: 'UNAUTHENTICATED', message: 'Sign in required'},
                                  }),
                                  {status: 401},
                              )
                    }
                    if (url === '/api/v1/roles' || url === '/api/v1/permissions') {
                        return new Response(JSON.stringify({data: []}))
                    }
                    throw new Error(`Unexpected request: ${url}`)
                })
                vi.stubGlobal('fetch', fetch)
                render(
                    <MemoryRouter initialEntries={[path]}>
                        <LayoutProvider>
                            <MotionProvider>
                                <ToastProvider>
                                    <App />
                                </ToastProvider>
                            </MotionProvider>
                        </LayoutProvider>
                    </MemoryRouter>,
                )
                const allowed = permissions.includes('roles.read')
                if (!authenticated) {
                    expect(await screen.findByLabelText('Email address')).toBeTruthy()
                } else if (!allowed) {
                    const alert = await screen.findByRole('alert')
                    expect(alert.textContent).toContain('do not have permission')
                } else {
                    expect(
                        await screen.findByText(path === '/roles' ? 'No roles.' : 'No permissions.'),
                    ).toBeTruthy()
                    const navigation = within(screen.getByRole('navigation', {name: 'Main'}))
                    expect(navigation.getAllByRole('link', {name: 'Home'}).length).toBeGreaterThan(0)
                    for (const name of ['Roles', 'Permissions']) {
                        expect(navigation.getAllByRole('link', {name})).toHaveLength(1)
                    }
                }
                const sections = filterMenu(
                    menu,
                    (permission) => authenticated && permissions.includes(permission),
                )
                const visible = flatten(sections.flatMap((section) => section.items))
                for (const to of ['/roles', '/permissions']) {
                    expect(visible.filter((item) => item.to === to)).toHaveLength(allowed ? 1 : 0)
                }
                if (!allowed) {
                    expect(screen.queryByText('No roles.')).toBeNull()
                    expect(screen.queryByText('Read-only permission catalog')).toBeNull()
                    expect(screen.queryByRole('link', {name: 'Roles'})).toBeNull()
                    expect(screen.queryByRole('link', {name: 'Permissions'})).toBeNull()
                }
                await waitFor(() => {
                    const paths = fetch.mock.calls.map(([url]) => url)
                    expect(paths.filter((url) => url === '/api/v1/roles')).toHaveLength(
                        allowed && path === '/roles' ? 1 : 0,
                    )
                    // The role list no longer loads the catalog; only the catalog page does.
                    expect(paths.filter((url) => url === '/api/v1/permissions')).toHaveLength(
                        allowed && path === '/permissions' ? 1 : 0,
                    )
                })
            },
        )
    }
})
