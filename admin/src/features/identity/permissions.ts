/** Mirrors the backend catalog; roles never imply UI grants. Regenerate with `go run ./cmd/permission-sync -ts ../admin/src/features/identity/permissions.ts` (from backend/). */
// <generated:permissions>
export const permissionCatalog = [
    'content.list',
    'content.read',
    'content.create',
    'content.update',
    'content.delete',
    'content.restore',
    'content.purge',
    'content.publish',
    'roles.read',
    'roles.manage',
    'users.roles.read',
    'users.roles.manage',
    'users.read',
    'users.manage',
    'users.credentials.manage',
    'categories.list',
    'categories.read',
    'categories.create',
    'categories.update',
    'categories.delete',
    'categories.reorder',
    'tags.list',
    'tags.read',
    'tags.create',
    'tags.update',
    'tags.delete',
    'media.list',
    'media.read',
    'media.create',
    'media.update',
    'media.delete',
    'media.restore',
    'media.purge',
    'media.publish',
    'media_folders.list',
    'media_folders.create',
    'media_folders.update',
    'media_folders.delete',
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
