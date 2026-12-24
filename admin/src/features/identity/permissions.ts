/** Mirrors the backend catalog; roles never imply UI grants. Regenerate with `go run ./cmd/permission-sync -ts ../admin/src/features/identity/permissions.ts` (from backend/). */
// <generated:permissions>
export const permissionCatalog = [
    'content.read',
    'content.create',
    'content.update',
    'content.delete',
    'content.publish',
    'roles.read',
    'roles.manage',
    'users.roles.read',
    'users.roles.manage',
    'users.read',
    'users.manage',
    'users.credentials.manage',
    'categories.read',
    'categories.manage',
    'tags.read',
    'tags.manage',
    'media.read',
    'media.upload',
    'media.update',
    'media.delete',
    'media.restore',
    'media.publish',
    'media.manage',
] as const
// </generated:permissions>
export type Permission = (typeof permissionCatalog)[number]
export function isPermission(value: unknown): value is Permission {
    return typeof value === 'string' && permissionCatalog.some((p) => p === value)
}
export function hasPermission(
    verified: boolean,
    permissions: readonly Permission[],
    required: Permission,
): boolean {
    return verified && permissions.includes(required)
}
