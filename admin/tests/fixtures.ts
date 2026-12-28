import {test as base, expect} from '@playwright/test'

const email = 'person@example.com'
const password = 'fixture-password'
const csrf = 'fixture-csrf'
const session = {data: {user: {id: 'fixture-user', email}, permissions: [], csrf_token: csrf}}

type AuthFixture = {
    permissions: string[]
    authenticated: boolean
    calls: {me: number; login: number; logout: number}
}

export const test = base.extend<{auth: AuthFixture}>({
    auth: [
        async ({context}, provide) => {
            const state: AuthFixture = {
                permissions: [],
                authenticated: false,
                calls: {me: 0, login: 0, logout: 0},
            }
            const errors: string[] = []
            const isApiUrl = (url: URL) => url.pathname.startsWith('/api/')
            await context.route(isApiUrl, async (route) => {
                const request = route.request()
                const path = new URL(request.url()).pathname
                try {
                    expect(request.headers().accept).toBe('application/json')
                    if (path === '/api/v1/auth/me') {
                        expect(request.method()).toBe('GET')
                        expect(request.postData()).toBeNull()
                        state.calls.me++
                        await route.fulfill(
                            state.authenticated
                                ? {
                                      status: 200,
                                      json: {
                                          ...session,
                                          data: {...session.data, permissions: state.permissions},
                                      },
                                  }
                                : {
                                      status: 401,
                                      json: {error: {code: 'UNAUTHENTICATED', message: 'Sign in required'}},
                                  },
                        )
                    } else if (path === '/api/v1/auth/login') {
                        expect(request.method()).toBe('POST')
                        expect(request.headers()['content-type']).toBe('application/json')
                        expect(request.postDataJSON()).toEqual({email, password})
                        state.calls.login++
                        state.authenticated = true
                        await route.fulfill({
                            status: 200,
                            json: {...session, data: {...session.data, permissions: state.permissions}},
                        })
                    } else if (path === '/api/v1/auth/logout') {
                        expect(request.method()).toBe('POST')
                        expect(request.postData()).toBeNull()
                        expect(request.headers()['x-csrf-token']).toBe(csrf)
                        expect(state.authenticated).toBe(true)
                        state.calls.logout++
                        state.authenticated = false
                        await route.fulfill({status: 204})
                    } else if (path === '/api/v1/categories') {
                        expect(request.method()).toBe('GET')
                        expect(state.permissions).toContain('categories.read')
                        await route.fulfill({status: 200, json: {data: []}})
                    } else {
                        throw new Error(`Unhandled API request: ${request.method()} ${path}`)
                    }
                } catch (error) {
                    errors.push(String(error))
                    await route.abort('failed')
                }
            })
            try {
                await provide(state)
            } finally {
                // Keep interception active until pages close: teardown must never expose the proxy.
                await Promise.all(context.pages().map((page) => page.close()))
                await context.unrouteAll({behavior: 'wait'})
                expect(errors, 'API fixture errors (requests never reach Backend)').toEqual([])
            }
        },
        {auto: true},
    ],
})

export {expect, email, password}
