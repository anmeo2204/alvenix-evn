import {useCallback, useRef, useState, type FormEvent} from 'react'
import {useParams} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {
    Alert,
    Badge,
    Button,
    Card,
    CardBody,
    CardHeader,
    Checkbox,
    Field,
    Input,
    Modal,
} from '@/components/ui'
import {PageHeader} from '@/layout/PageHeader'
import {useAuth} from '@/features/identity/useAuth'
import {usePermission} from '@/features/identity/PermissionGate'
import {getUser, patchUser, resetPassword, revokeSessions, validPassword, type User} from './api'
import {useUserLoad} from './useUserLoad'
import {LoadState, UserError} from './shared'
import {UserRoles} from './UserRoles'

export function UserDetail() {
    const {id = ''} = useParams()
    const can = usePermission()
    const load = useUserLoad(
        useCallback((signal: AbortSignal) => getUser(id, signal), [id]),
        can('users.read'),
    )
    const {t} = useTranslation('users')
    // Keyed to the load result: any newer load (revalidate or another user) supersedes the saved email.
    const [saved, setSaved] = useState<{base: User; email: string}>()
    const email = saved && saved.base === load.data ? saved.email : load.data?.email
    return (
        <>
            <PageHeader
                title={email ?? t('detail')}
                breadcrumbs={[{label: t('title'), to: '/users'}, {label: t('detail')}]}
            />
            <LoadState loading={load.loading} error={load.error} retry={load.reload} />
            {load.data && (
                <UserEditor
                    key={id}
                    initial={load.data}
                    onSaved={(updated) => setSaved({base: load.data!, email: updated.email})}
                />
            )}
        </>
    )
}
function UserEditor({initial, onSaved}: {initial: User; onSaved: (user: User) => void}) {
    const {t, i18n} = useTranslation('users')
    const auth = useAuth()
    const can = usePermission()
    const [snapshot, setSnapshot] = useState(initial)
    const [user, setUser] = useState(initial)
    const [email, setEmail] = useState(user.email)
    const [active, setActive] = useState(user.active)
    const [password, setPassword] = useState('')
    const [confirm, setConfirm] = useState<'patch' | 'password' | 'revoke'>()
    const [pending, setPending] = useState(false)
    const busy = useRef(false)
    const [error, setError] = useState<unknown>()
    const [success, setSuccess] = useState(false)
    // Revalidation may change protection/status; preserve only fields the administrator edited.
    if (snapshot !== initial) {
        setSnapshot(initial)
        setUser(initial)
        if (email === user.email) setEmail(initial.email)
        if (active === user.active) setActive(initial.active)
    }
    const self = auth.user?.id === user.id
    const writable = !user.management_protected && !self
    const credentials = writable && can('users.credentials.manage')
    const status = writable && can('users.manage')
    const revocable = !user.management_protected && can('users.credentials.manage')
    const body = {...(email !== user.email ? {email} : {}), ...(active !== user.active ? {active} : {})}
    function edit(event: FormEvent) {
        event.preventDefault()
        setSuccess(false)
        if (!Object.keys(body).length || busy.current) return
        setConfirm('patch')
    }
    function close() {
        if (!busy.current) {
            setConfirm(undefined)
            setPassword('')
        }
    }
    async function mutate() {
        if (busy.current || !confirm) return
        const action = confirm
        if (
            (action === 'patch' &&
                (!writable ||
                    (body.email !== undefined && !credentials) ||
                    (body.active !== undefined && !status))) ||
            (action === 'password' && !credentials) ||
            (action === 'revoke' && !revocable)
        )
            return
        if (action === 'password' && !validPassword(password)) {
            setError(new Error(t('passwordPolicy')))
            return
        }
        busy.current = true
        setPending(true)
        setError(undefined)
        setSuccess(false)
        const invalidate = auth.captureSelfRevocation(user.id)
        try {
            if (action === 'patch') {
                const updated = await patchUser(user.id, body, can)
                setUser(updated)
                onSaved(updated)
                setEmail(updated.email)
                setActive(updated.active)
            } else if (action === 'password') await resetPassword(user.id, password)
            else {
                await revokeSessions(user.id)
                if (self) {
                    invalidate()
                    return
                }
            }
            setPassword('')
            setConfirm(undefined)
            setSuccess(true)
        } catch (failure) {
            setError(failure)
            setConfirm(undefined)
        } finally {
            busy.current = false
            setPending(false)
        }
    }
    const notice = (self || user.management_protected) && (
        <Alert tone={user.management_protected ? 'warning' : 'info'} className="mb-5">
            {t(user.management_protected ? 'protected' : 'self')}
        </Alert>
    )
    return (
        <>
            <UserError error={error} />
            {success && (
                <Alert tone="success" className="mb-6">
                    <p role="status">{t('saved')}</p>
                </Alert>
            )}
            <div className="grid gap-6 lg:grid-cols-3">
                <div className="space-y-6 lg:col-span-2">
                    <Card>
                        <CardHeader title={t('account')} />
                        <CardBody>
                            {notice}
                            <form onSubmit={edit} className="space-y-4">
                                <Field label={t('email')} htmlFor="user-email">
                                    <Input
                                        id="user-email"
                                        type="email"
                                        required
                                        value={email}
                                        disabled={!credentials || pending}
                                        onChange={(e) => {
                                            setEmail(e.target.value)
                                            setSuccess(false)
                                        }}
                                    />
                                </Field>
                                <Checkbox
                                    label={t('active')}
                                    checked={active}
                                    disabled={!status || pending}
                                    onChange={(e) => {
                                        setActive(e.target.checked)
                                        setSuccess(false)
                                    }}
                                />
                                {(credentials || status) && (
                                    <div className="flex justify-end">
                                        <Button type="submit" disabled={pending || !Object.keys(body).length}>
                                            {t('save')}
                                        </Button>
                                    </div>
                                )}
                            </form>
                        </CardBody>
                    </Card>
                    {credentials && (
                        <Card>
                            <CardHeader title={t('password')} />
                            <CardBody className="space-y-4">
                                <Field
                                    label={t('password')}
                                    htmlFor="user-password"
                                    hint={t('passwordPolicy')}
                                >
                                    <Input
                                        id="user-password"
                                        type="password"
                                        autoComplete="new-password"
                                        value={password}
                                        disabled={pending}
                                        onChange={(e) => {
                                            setPassword(e.target.value)
                                            setSuccess(false)
                                        }}
                                    />
                                </Field>
                                <div className="flex justify-end">
                                    <Button
                                        disabled={pending || !password}
                                        onClick={() => {
                                            setSuccess(false)
                                            setConfirm('password')
                                        }}
                                    >
                                        {t('resetPassword')}
                                    </Button>
                                </div>
                            </CardBody>
                        </Card>
                    )}
                </div>
                <div className="space-y-6">
                    <Card>
                        <CardHeader title={t('details')} />
                        <CardBody>
                            <dl className="space-y-3 text-sm">
                                <div className="flex items-center justify-between gap-3">
                                    <dt className="text-muted-foreground">{t('status')}</dt>
                                    <dd>
                                        <Badge tone={user.active ? 'success' : 'neutral'} variant="dot">
                                            {t(user.active ? 'active' : 'inactive')}
                                        </Badge>
                                    </dd>
                                </div>
                                <div className="flex items-center justify-between gap-3">
                                    <dt className="text-muted-foreground">{t('created')}</dt>
                                    <dd>{new Date(user.created_at).toLocaleString(i18n.language)}</dd>
                                </div>
                                <div className="flex items-center justify-between gap-3">
                                    <dt className="text-muted-foreground">{t('updated')}</dt>
                                    <dd>{new Date(user.updated_at).toLocaleString(i18n.language)}</dd>
                                </div>
                            </dl>
                        </CardBody>
                    </Card>
                    {revocable && (
                        <Card>
                            <CardHeader title={t('sessions')} subtitle={t('sessionWarning')} />
                            <CardBody className="flex justify-end">
                                <Button
                                    variant="soft"
                                    tone="danger"
                                    disabled={pending}
                                    onClick={() => {
                                        setSuccess(false)
                                        setConfirm('revoke')
                                    }}
                                >
                                    {t('revoke')}
                                </Button>
                            </CardBody>
                        </Card>
                    )}
                    <UserRoles key={user.id} user={user} self={self} />
                </div>
            </div>
            {auth.permissionsVerified && !auth.transitioning && (
                <Modal
                    open={!!confirm}
                    title={t(
                        confirm === 'revoke'
                            ? 'confirmRevoke'
                            : confirm === 'password'
                              ? 'confirmPassword'
                              : 'confirmChange',
                    )}
                    description={t('sessionWarning')}
                    onClose={close}
                    footer={
                        <>
                            <Button variant="outline" disabled={pending} onClick={close}>
                                {t('cancel')}
                            </Button>
                            <Button loading={pending} onClick={() => void mutate()}>
                                {t('confirm')}
                            </Button>
                        </>
                    }
                />
            )}
        </>
    )
}
