/**
 * Post-login target taken from router state. Accepts only a same-app path: one leading `/`
 * (not `//` or `/\`), no backslash or control characters, and not an auth page (it would loop).
 */
export function safeRedirectPath(from: unknown): string {
    if (typeof from !== 'string') return '/'
    if (!from.startsWith('/') || from.startsWith('//') || from.startsWith('/\\')) return '/'
    for (const char of from) {
        const code = char.charCodeAt(0)
        if (char === '\\' || code <= 0x1f || code === 0x7f) return '/'
    }
    if (from === '/auth' || from.startsWith('/auth/')) return '/'
    return from
}
