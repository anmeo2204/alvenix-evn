import type {ReactNode} from 'react'
import {PageLoader} from '@/components/loading/PageLoader'
import {useAuth} from './useAuth'
import {hasPermission, type Permission} from './permissions'

export function usePermission() {
    const {permissionsVerified, permissions, transitioning} = useAuth()
    return (required: Permission) =>
        hasPermission(permissionsVerified && !transitioning, permissions, required)
}

/** Use directly for actions; no required permission preserves the existing surface. */
export function PermissionGate({
    requiredPermission,
    children,
}: {
    requiredPermission?: Permission
    children: ReactNode
}) {
    const can = usePermission()
    return !requiredPermission || can(requiredPermission) ? children : null
}

/** The child element is never mounted while permission authority is unavailable. */
export function RequirePermission({
    requiredPermission,
    children,
}: {
    requiredPermission?: Permission
    children: ReactNode
}) {
    const {permissionsVerified, transitioning, error, retry} = useAuth()
    const can = usePermission()
    if (!requiredPermission) return children
    if (transitioning) return <PageLoader />
    if (!permissionsVerified)
        return (
            <div role="status">
                <p>{error ? 'Unable to verify permissions' : 'Verifying permissions'}</p>
                {error && <button onClick={retry}>Retry permissions</button>}
            </div>
        )
    if (!can(requiredPermission)) return <p role="alert">You do not have permission to view this page.</p>
    return children
}
