import {useState, type ReactNode} from 'react'
import {useLocation} from 'react-router-dom'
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

/** Retain only the same previously authorized route while its authority is revalidated. */
export function RequirePermission({
    requiredPermission,
    children,
}: {
    requiredPermission?: Permission
    children: ReactNode
}) {
    const {user, status, permissionsVerified, transitioning, error, retry} = useAuth()
    const location = useLocation()
    const can = usePermission()
    const owner = `${user?.id ?? ''}:${location.key}:${location.pathname}:${location.search}:${location.hash}:${requiredPermission ?? ''}`
    const allowed =
        status === 'authenticated' &&
        !transitioning &&
        !!user &&
        permissionsVerified &&
        (!requiredPermission || can(requiredPermission))
    const [authorizedOwner, setAuthorizedOwner] = useState<string | null>(null)
    const retained =
        authorizedOwner === owner &&
        !!user &&
        status === 'authenticated' &&
        !transitioning &&
        !permissionsVerified
    const nextOwner = allowed || retained ? owner : null
    if (authorizedOwner !== nextOwner) setAuthorizedOwner(nextOwner)
    if (!requiredPermission) return children
    return (
        <>
            {transitioning ? (
                <PageLoader />
            ) : !permissionsVerified ? (
                <div role="status">
                    <p>{error ? 'Unable to verify permissions' : 'Verifying permissions'}</p>
                    {error && <button onClick={retry}>Retry permissions</button>}
                </div>
            ) : !allowed ? (
                <p role="alert">You do not have permission to view this page.</p>
            ) : null}
            {(allowed || retained) && (
                <div key={owner} hidden={!allowed} inert={!allowed}>
                    {children}
                </div>
            )}
        </>
    )
}
