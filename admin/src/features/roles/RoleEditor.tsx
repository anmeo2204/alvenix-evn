import {useEffect, useId, useRef, useState, type FormEvent} from 'react'
import {useTranslation} from 'react-i18next'
import {
    Button,
    Card,
    CardBody,
    CardHeader,
    Alert,
    Badge,
    Field,
    Input,
    Modal,
    Tab,
    TabList,
    Tabs,
} from '@/components/ui'
import {usePermission} from '@/features/identity/PermissionGate'
import {useAuth} from '@/features/identity/useAuth'
import {
    createRole,
    patchRole,
    deleteRole,
    replacePermissions,
    protectedPermissions,
    readonlyRole,
    type Role,
    type CatalogPermission,
} from './api'
import {PermissionCards} from './PermissionCards'
import {usePermissionLabel} from './permissionLabel'
import {RoleError} from './shared'
import {useOwned} from './useRoleLoad'

type Confirmation = {kind: 'permissions'; permissions: string[]} | {kind: 'delete'}
export function RoleEditor({
    initial,
    catalog,
    held,
    onCreated,
    onDeleted,
}: {
    initial?: Role
    catalog?: CatalogPermission[]
    held?: boolean
    onCreated?: (role: Role) => void
    onDeleted: () => void
}) {
    const {t} = useTranslation('roles')
    const label = usePermissionLabel()
    // Both panels stay mounted (hidden) so drafts survive switching tabs.
    const [tab, setTab] = useState(initial ? 'permissions' : 'info')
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
    const [message, setMessage] = useState<'' | 'verifying' | 'permissionsRechecked' | 'saved'>('')
    const catalogNames = catalog?.map((c) => c.name)
    // Mirrors the server scope: developer grants anything; others only catalog permissions they hold, never protected ones.
    const inScope = (p: string) =>
        auth.isDeveloper ||
        (catalogNames !== undefined && !catalogNames.includes(p)) ||
        (auth.permissions.some((h) => h === p) && !protectedPermissions.includes(p))
    const roleInScope = !role || role.permissions.every(inScope)
    const allowed = can('roles.read') && can('roles.manage') && (!role || !readonlyRole(role)) && roleInScope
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
    const savedPermissions = role?.permissions ?? []
    const dirty =
        Object.keys(body).length > 0 ||
        selection.length !== savedPermissions.length ||
        selection.some((p) => !savedPermissions.includes(p))
    useEffect(() => {
        if (!dirty) return
        // shortcut: only reload/close is guarded; in-app links need a data router (useBlocker) to confirm.
        const warn = (e: BeforeUnloadEvent) => e.preventDefault()
        window.addEventListener('beforeunload', warn)
        return () => window.removeEventListener('beforeunload', warn)
    }, [dirty])
    async function run(action: 'save' | Confirmation) {
        if (
            busy.current ||
            !allowed ||
            (typeof action !== 'string' && action.kind === 'permissions' && !permissionEditable)
        )
            return
        if (action === 'save' && (!name.trim() || name.trim().toLowerCase() === 'developer')) {
            setError(new Error(t('developerName')))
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
                onCreated?.(updated)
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
                setMessage('verifying')
                await auth.refresh()
            }
            if (owned.current) {
                setMessage(
                    typeof action !== 'string' && action.kind === 'permissions'
                        ? 'permissionsRechecked'
                        : 'saved',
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
    const fieldId = useId()
    return (
        <section aria-label={role?.name ?? t('newRole')} className="space-y-6">
            {role && (
                <Tabs defaultValue="permissions" value={tab} onValueChange={setTab}>
                    <TabList>
                        <Tab value="info">{t('tabInfo')}</Tab>
                        <Tab value="permissions">
                            {t('tabPermissions')} <Badge tone="neutral">{selection.length}</Badge>
                        </Tab>
                    </TabList>
                </Tabs>
            )}
            <div hidden={tab !== 'info'}>
                <Card>
                    <CardHeader
                        title={<span className="text-base">{role?.name ?? t('newRole')}</span>}
                        subtitle={
                            role && (
                                <>
                                    {role.is_system ? t('systemRole') : t('customRole')} · {role.id}
                                </>
                            )
                        }
                        action={role?.is_system && <Badge tone="neutral">{t('system')}</Badge>}
                    />
                    <CardBody className="space-y-4">
                        {role && (
                            <p className="text-xs text-muted-foreground">
                                {t('created', {created: role.created_at, updated: role.updated_at})}
                            </p>
                        )}
                        {role && readonlyRole(role) && (
                            <p className="text-sm text-muted-foreground">{t('readOnlyRole')}</p>
                        )}
                        {role && !readonlyRole(role) && !roleInScope && (
                            <p className="text-sm text-muted-foreground">{t('outOfScopeRole')}</p>
                        )}
                        <form onSubmit={submit} className="space-y-4">
                            <Field label={t('name')} htmlFor={`${fieldId}-name`}>
                                <Input
                                    id={`${fieldId}-name`}
                                    required
                                    value={name}
                                    disabled={locked}
                                    onChange={(e) => setName(e.target.value)}
                                />
                            </Field>
                            <Field label={t('description')} htmlFor={`${fieldId}-description`}>
                                <Input
                                    id={`${fieldId}-description`}
                                    value={description}
                                    disabled={locked}
                                    onChange={(e) => setDescription(e.target.value)}
                                />
                            </Field>
                            {allowed && (
                                <div className="flex justify-end gap-2">
                                    {role && (
                                        <Button
                                            type="button"
                                            variant="danger"
                                            disabled={pending || !!confirm}
                                            onClick={() => setConfirm({kind: 'delete'})}
                                        >
                                            {t('deleteRole')}
                                        </Button>
                                    )}
                                    <Button
                                        type="submit"
                                        disabled={pending || !!confirm || (role && !Object.keys(body).length)}
                                    >
                                        {role ? t('saveRole') : t('createRole')}
                                    </Button>
                                </div>
                            )}
                        </form>
                    </CardBody>
                </Card>
            </div>
            {role && (
                <div hidden={tab !== 'permissions'} className="space-y-3">
                    {held && <p className="text-sm text-muted-foreground">{t('heldNotice')}</p>}
                    {!can('users.roles.read') && allowed && (
                        <p className="text-sm text-muted-foreground">{t('heldUnknown')}</p>
                    )}
                    {!readonlyRole(role) && !roleInScope && (
                        <p className="text-sm text-muted-foreground">{t('outOfScopeRole')}</p>
                    )}
                    <PermissionCards
                        names={names}
                        selected={selection}
                        original={role.permissions}
                        onChange={setSelection}
                        isProtected={(p) => protectedPermissions.includes(p)}
                        labelFor={(p) => `${p}${!catalog?.some((c) => c.name === p) ? t('absent') : ''}`}
                        disabledReason={(p) =>
                            !permissionEditable || pending || confirm
                                ? 'locked'
                                : inScope(p)
                                  ? ''
                                  : protectedPermissions.includes(p)
                                    ? t('protectedHint')
                                    : t('notHeldHint')
                        }
                        toolbar={
                            allowed && (
                                <Button
                                    size="sm"
                                    disabled={!permissionEditable || pending || !!confirm}
                                    onClick={() =>
                                        setConfirm({kind: 'permissions', permissions: [...selection]})
                                    }
                                >
                                    {t('savePermissions')}
                                </Button>
                            )
                        }
                    />
                </div>
            )}
            <RoleError error={error} />
            {(message === 'verifying' || message === 'permissionsRechecked') && auth.error && (
                <Alert tone="danger">{t('authorityFailed')}</Alert>
            )}
            {message && (
                <p role="status" className="text-sm text-muted-foreground">
                    {t(message)}
                </p>
            )}
            {allowed && auth.permissionsVerified && !auth.transitioning && (
                <Modal
                    open={!!confirm}
                    title={confirm?.kind === 'delete' ? t('deleteTitle') : t('replaceTitle')}
                    onClose={() => {
                        if (!busy.current) setConfirm(undefined)
                    }}
                    footer={
                        <>
                            <Button disabled={pending} onClick={() => setConfirm(undefined)}>
                                {t('cancel')}
                            </Button>
                            <Button
                                variant={confirm?.kind === 'delete' ? 'danger' : 'primary'}
                                loading={pending}
                                onClick={() => confirm && void run(confirm)}
                            >
                                {t('confirm')}
                            </Button>
                        </>
                    }
                >
                    {confirm?.kind === 'delete' ? (
                        <p>{t('deleteConfirm', {name: role?.name})}</p>
                    ) : (
                        confirm?.kind === 'permissions' && (
                            <>
                                <p>
                                    {t('fullReplacement', {
                                        list: confirm.permissions.map(label).join(', ') || t('emptySet'),
                                    })}
                                </p>
                                <p>
                                    {t('additions', {
                                        list:
                                            confirm.permissions
                                                .filter((p) => !role?.permissions.includes(p))
                                                .map(label)
                                                .join(', ') || t('none'),
                                    })}
                                </p>
                                <p>
                                    {t('removals', {
                                        list:
                                            role?.permissions
                                                .filter((p) => !confirm.permissions.includes(p))
                                                .map(label)
                                                .join(', ') || t('none'),
                                    })}
                                </p>
                            </>
                        )
                    )}
                </Modal>
            )}
        </section>
    )
}
