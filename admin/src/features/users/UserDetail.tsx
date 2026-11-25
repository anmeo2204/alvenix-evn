import {useCallback, useRef, useState, type FormEvent} from 'react'
import {Link, useParams} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, Checkbox, Input, Modal} from '@/components/ui'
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
    return (
        <>
            <PageHeader title={t('detail')} />
            <Link to="/users">{t('title')}</Link>
            <LoadState loading={load.loading} error={load.error} retry={load.reload} />
            {load.data && <UserEditor key={id} initial={load.data} />}
        </>
    )
}
function UserEditor({initial}: {initial: User}) {
    const {t} = useTranslation('users')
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
    return (
        <Card>
            <CardBody className="space-y-5">
                <p>{user.email}</p>
                <p>{t(user.active ? 'active' : 'inactive')}</p>
                <p>
                    {t('created')}: {user.created_at}
                </p>
                <p>
                    {t('updated')}: {user.updated_at}
                </p>
                {(self || user.management_protected) && (
                    <p>{t(user.management_protected ? 'protected' : 'self')}</p>
                )}
                <form onSubmit={edit} className="space-y-3">
                    <label className="block">
                        {t('email')}
                        <Input
                            type="email"
                            required
                            value={email}
                            disabled={!credentials || pending}
                            onChange={(e) => {
                                setEmail(e.target.value)
                                setSuccess(false)
                            }}
                        />
                    </label>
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
                        <Button type="submit" disabled={pending || !Object.keys(body).length}>
                            {t('save')}
                        </Button>
                    )}
                </form>
                {credentials && (
                    <div className="space-y-3">
                        <label className="block">
                            {t('password')}
                            <Input
                                type="password"
                                autoComplete="new-password"
                                value={password}
                                disabled={pending}
                                onChange={(e) => {
                                    setPassword(e.target.value)
                                    setSuccess(false)
                                }}
                            />
                        </label>
                        <p>{t('passwordPolicy')}</p>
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
                )}
                {revocable && (
                    <Button
                        disabled={pending}
                        onClick={() => {
                            setSuccess(false)
                            setConfirm('revoke')
                        }}
                    >
                        {t('revoke')}
                    </Button>
                )}
                <UserError error={error} />
                {success && <p role="status">{t('saved')}</p>}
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
                                <Button disabled={pending} onClick={close}>
                                    {t('cancel')}
                                </Button>
                                <Button loading={pending} onClick={() => void mutate()}>
                                    {t('confirm')}
                                </Button>
                            </>
                        }
                    />
                )}
                <UserRoles key={user.id} user={user} self={self} />
            </CardBody>
        </Card>
    )
}
