import {useCallback, useRef, useState, type FormEvent} from 'react'
import {Button, Card, CardBody, Checkbox, Input, Modal} from '@/components/ui'
import {PageHeader} from '@/layout/PageHeader'
import {RequirePermission, usePermission} from '@/features/identity/PermissionGate'
import {useAuth} from '@/features/identity/useAuth'
import {getAssignments} from '@/features/users/api'
import {
    createRole,
    patchRole,
    deleteRole,
    replacePermissions,
    getRoles,
    getPermissions,
    protectedPermissions,
    readonlyRole,
    type Role,
    type CatalogPermission,
} from './api'
import {RoleError, LoadState} from './shared'
import {useRoleLoad, useOwned} from './useRoleLoad'

export function RolesPage() {
    return (
        <RequirePermission requiredPermission="roles.read">
            <Roles />
        </RequirePermission>
    )
}
function Roles() {
    const auth = useAuth()
    const can = usePermission()
    const load = useRoleLoad(getRoles, can('roles.read'), auth.permissions)
    const catalog = useRoleLoad(getPermissions, can('roles.read'), auth.permissions)
    const assignments = useRoleLoad(
        useCallback((signal: AbortSignal) => getAssignments(auth.user!.id, signal), [auth.user]),
        can('users.roles.read'),
    )
    const [creating, setCreating] = useState(false)
    return (
        <>
            <PageHeader title="Roles" />
            <LoadState {...load} />
            <LoadState {...catalog} />
            {can('users.roles.read') && <LoadState {...assignments} />}
            {can('roles.manage') && <Button onClick={() => setCreating(true)}>New role</Button>}
            {creating && (
                <RoleEditor
                    onCreated={() => {
                        setCreating(false)
                        load.reload()
                    }}
                    onDeleted={() => {}}
                    catalog={!catalog.loading && !catalog.error ? catalog.data : undefined}
                />
            )}
            {!load.loading && load.data?.length === 0 && <p>No roles.</p>}
            <div className="space-y-4">
                {load.data?.map((role) => (
                    <RoleEditor
                        key={role.id}
                        initial={role}
                        catalog={!catalog.loading && !catalog.error ? catalog.data : undefined}
                        held={can('users.roles.read') && assignments.data?.some((r) => r.id === role.id)}
                        onDeleted={load.reload}
                    />
                ))}
            </div>
        </>
    )
}
type Confirmation = {kind: 'permissions'; permissions: string[]} | {kind: 'delete'}
function RoleEditor({
    initial,
    catalog,
    held,
    onCreated,
    onDeleted,
}: {
    initial?: Role
    catalog?: CatalogPermission[]
    held?: boolean
    onCreated?: () => void
    onDeleted: () => void
}) {
    const auth = useAuth()
    const can = usePermission()
    const owned = useOwned()
    const currentAuth = useRef(auth)
    currentAuth.current = auth
    const [role, setRole] = useState(initial)
    const [source, setSource] = useState(initial)
    const [name, setName] = useState(initial?.name ?? '')
    const [description, setDescription] = useState(initial?.description ?? '')
    const [selection, setSelection] = useState(initial?.permissions ?? [])
    const [confirm, setConfirm] = useState<Confirmation>()
    const [pending, setPending] = useState(false)
    const busy = useRef(false)
    const [error, setError] = useState<unknown>()
    const [message, setMessage] = useState('')
    const allowed = can('roles.read') && can('roles.manage') && (!role || !readonlyRole(role))
    const [authority, setAuthority] = useState(auth.permissions)
    if (authority !== auth.permissions) {
        setAuthority(auth.permissions)
        setConfirm(undefined)
    }
    const [wasAllowed, setWasAllowed] = useState(allowed)
    if (wasAllowed !== allowed) {
        setWasAllowed(allowed)
        setConfirm(undefined)
    }
    // Preserve edited values across same-identity authority revalidation.
    if (source !== initial) {
        setSource(initial)
        setRole(initial)
        if (name === role?.name) setName(initial?.name ?? '')
        if (description === role?.description) setDescription(initial?.description ?? '')
        if (selection === role?.permissions) setSelection(initial?.permissions ?? [])
    }
    const permissionEditable = allowed && !held && !!catalog
    if (confirm?.kind === 'permissions' && !permissionEditable) setConfirm(undefined)
    const locked = !allowed || pending || !!confirm
    const body = {
        ...(name !== role?.name ? {name} : {}),
        ...(description !== role?.description ? {description} : {}),
    }
    async function run(action: 'save' | Confirmation) {
        if (
            busy.current ||
            !allowed ||
            (typeof action !== 'string' && action.kind === 'permissions' && !permissionEditable)
        )
            return
        if (action === 'save' && (!name.trim() || name.trim().toLowerCase() === 'developer')) {
            setError(new Error('Enter a role name other than developer.'))
            return
        }
        const permissionSnapshot = auth.permissions
        const ownsResult = () =>
            owned.current &&
            currentAuth.current.permissionsVerified &&
            !currentAuth.current.transitioning &&
            currentAuth.current.permissions === permissionSnapshot
        busy.current = true
        setPending(true)
        setError(undefined)
        setMessage('')
        try {
            if (action === 'save') {
                const updated = role
                    ? await patchRole(role.id, body)
                    : await createRole({name, ...(description ? {description} : {})})
                if (!ownsResult()) return
                setRole(updated)
                setName(updated.name)
                setDescription(updated.description)
                onCreated?.()
            } else if (action.kind === 'delete') {
                await deleteRole(role!.id)
                if (!ownsResult()) return
                onDeleted()
            } else {
                const updated = await replacePermissions(role!.id, action.permissions)
                if (!ownsResult()) {
                    // A same-identity write still needs fresh authority, but its stale UI result is fenced.
                    if (owned.current && currentAuth.current.user?.id === auth.user?.id)
                        await currentAuth.current.refresh()
                    return
                }
                setRole(updated)
                setSelection(updated.permissions)
                setConfirm(undefined)
                setMessage('Permissions saved. Verifying current authority…')
                await auth.refresh()
            }
            if (owned.current) {
                setMessage(
                    typeof action !== 'string' && action.kind === 'permissions'
                        ? 'Permissions saved. Current authority was rechecked; consult verification status before further changes.'
                        : 'Changes saved.',
                )
                setConfirm(undefined)
            }
        } catch (failure) {
            if (owned.current) {
                setError(failure)
                setConfirm(undefined)
            }
        } finally {
            if (owned.current) {
                busy.current = false
                setPending(false)
            }
        }
    }
    function submit(e: FormEvent) {
        e.preventDefault()
        void run('save')
    }
    const names = [
        ...new Set([...(catalog?.map((p) => p.name) ?? []), ...selection, ...(role?.permissions ?? [])]),
    ]
    return (
        <section aria-label={role?.name ?? 'New role'}>
            <Card>
                <CardBody className="space-y-3">
                    <h2>{role?.name ?? 'New role'}</h2>
                    {role && (
                        <>
                            <p>
                                {role.is_system ? 'System role' : 'Custom role'} · {role.id}
                            </p>
                            <p>
                                Created: {role.created_at} · Updated: {role.updated_at}
                            </p>
                        </>
                    )}
                    {role && readonlyRole(role) && <p>This role is read-only.</p>}
                    <form onSubmit={submit} className="space-y-3">
                        <label className="block">
                            Name
                            <Input
                                required
                                value={name}
                                disabled={locked}
                                onChange={(e) => setName(e.target.value)}
                            />
                        </label>
                        <label className="block">
                            Description
                            <Input
                                value={description}
                                disabled={locked}
                                onChange={(e) => setDescription(e.target.value)}
                            />
                        </label>
                        {allowed && (
                            <Button
                                type="submit"
                                disabled={pending || !!confirm || (role && !Object.keys(body).length)}
                            >
                                {' '}
                                {role ? 'Save role' : 'Create role'}
                            </Button>
                        )}
                    </form>
                    {role && (
                        <>
                            <h3>Permissions</h3>
                            {held && <p>You hold this role. Permission changes are unavailable.</p>}
                            {!can('users.roles.read') && allowed && (
                                <p>
                                    Held-role status is unknown. The server checks whether this change is
                                    allowed.
                                </p>
                            )}
                            {names.map((p) => (
                                <div key={p}>
                                    <Checkbox
                                        label={`${p}${!catalog?.some((c) => c.name === p) ? ' (absent from current catalog)' : ''}`}
                                        checked={selection.includes(p)}
                                        disabled={
                                            !permissionEditable ||
                                            pending ||
                                            !!confirm ||
                                            (protectedPermissions.includes(p) && !selection.includes(p))
                                        }
                                        onChange={(e) =>
                                            setSelection(
                                                e.target.checked
                                                    ? [...selection, p]
                                                    : selection.filter((v) => v !== p),
                                            )
                                        }
                                    />
                                </div>
                            ))}
                            {allowed && (
                                <>
                                    <Button
                                        disabled={!permissionEditable || pending || !!confirm}
                                        onClick={() =>
                                            setConfirm({kind: 'permissions', permissions: [...selection]})
                                        }
                                    >
                                        Save permissions
                                    </Button>
                                    <Button
                                        disabled={pending || !!confirm}
                                        onClick={() => setConfirm({kind: 'delete'})}
                                    >
                                        Delete role
                                    </Button>
                                </>
                            )}
                        </>
                    )}
                    <RoleError error={error} />
                    {message.startsWith('Permissions saved') && auth.error && (
                        <p role="alert">
                            Permissions saved. Authority refresh failed; retry permission verification. Do not
                            resubmit.
                        </p>
                    )}
                    {message && <p role="status">{message}</p>}
                    {allowed && auth.permissionsVerified && !auth.transitioning && (
                        <Modal
                            open={!!confirm}
                            title={confirm?.kind === 'delete' ? 'Delete role?' : 'Replace permissions?'}
                            onClose={() => {
                                if (!busy.current) setConfirm(undefined)
                            }}
                            footer={
                                <>
                                    <Button disabled={pending} onClick={() => setConfirm(undefined)}>
                                        Cancel
                                    </Button>
                                    <Button loading={pending} onClick={() => confirm && void run(confirm)}>
                                        Confirm
                                    </Button>
                                </>
                            }
                        >
                            {confirm?.kind === 'delete' ? (
                                <p>Delete {role?.name}? Assigned roles cannot be deleted.</p>
                            ) : (
                                confirm?.kind === 'permissions' && (
                                    <>
                                        <p>
                                            Full replacement:{' '}
                                            {confirm.permissions.join(', ') || '(empty set)'}
                                        </p>
                                        <p>
                                            Additions:{' '}
                                            {confirm.permissions
                                                .filter((p) => !role?.permissions.includes(p))
                                                .join(', ') || '(none)'}
                                        </p>
                                        <p>
                                            Removals:{' '}
                                            {role?.permissions
                                                .filter((p) => !confirm.permissions.includes(p))
                                                .join(', ') || '(none)'}
                                        </p>
                                    </>
                                )
                            )}
                        </Modal>
                    )}
                </CardBody>
            </Card>
        </section>
    )
}
