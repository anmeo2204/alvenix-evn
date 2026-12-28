/**
 * Resolve a `public/` asset path against the app's base URL.
 *
 * Vite rewrites bundled asset imports for the configured `base`, but NOT runtime
 * string paths like an `<img>` src. Wrap those literals with `asset()` so they
 * resolve correctly when the app is served under a subpath (set `base` in
 * vite.config / the `VITE_BASE` env). At the default root base it is a no-op.
 *
 *   asset('/avatars/avatar-1.webp')
 *     base '/'       -> '/avatars/avatar-1.webp'
 *     base '/admin/' -> '/admin/avatars/avatar-1.webp'
 */
export const asset = (path: string) => import.meta.env.BASE_URL + path.replace(/^\/+/, '')
