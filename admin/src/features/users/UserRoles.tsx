import {useCallback, useRef, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, CardHeader, Checkbox, Modal} from '@/components/ui'
import {useAuth} from '@/features/identity/useAuth'
import {usePermission} from '@/features/identity/PermissionGate'
import {getAssignments, getRoles, replaceRoles, type User, type Role} from './api'
import {useUserLoad} from './useUserLoad'
import {LoadState, UserError} from './shared'

export function UserRoles({user, self}: {user: User; self: boolean}) {
    const {t} = useTranslation('users')
    const can = usePermission()
    const auth = useAuth()
    const readable = can('users.roles.read')
    const picker = can('roles.read')
    const assignments = useUserLoad(
        useCallback((signal: AbortSignal) => getAssignments(user.id, signal), [user.id]),
        readable,
    )
    const catalog = useUserLoad(
        useCallback((signal: AbortSignal) => getRoles(signal), []),
        picker,
    )
    const [draft, setDraft] = useState<string[]>()
    const [saved, setSaved] = useState<{source: Role[] | undefined; data: Role[]}>()
    const [confirm, setConfirm] = useState(false)
    const [pending, setPending] = useState(false)
    const [error, setError] = useState<unknown>()
    const [success, setSuccess] = useState(false)
    const busy = useRef(false)
    const current = readable
        ? saved && saved.source === assignments.data
            ? saved.data
            : assignments.data
        : undefined
    const selected = readable ? (draft ?? current?.map((r) => r.id) ?? []) : []
    const editable =
        readable &&
        picker &&
        can('users.roles.manage') &&
        !self &&
        !user.management_protected &&
        !!current &&
        !!catalog.data
    async function save() {
        if (busy.current || !editable) return
        busy.current = true
        setPending(true)
        setError(undefined)
        setSuccess(false)
        try {
            const roles = await replaceRoles(user.id, selected)
            setSaved({source: assignments.data, data: roles})
            setDraft(undefined)
            setConfirm(false)
            setSuccess(true)
        } catch (failure) {
            setError(failure)
            setConfirm(false)
        } finally {
            busy.current = false
            setPending(false)
        }
    }
    if (!readable && !picker) return null
    return (
        <Card role="region" aria-label={t('roles')}>
            <CardHeader title={t('roles')} />
            <CardBody className="space-y-3">
                {readable && (
                    <LoadState
                        loading={assignments.loading}
                        error={assignments.error}
                        retry={assignments.reload}
                    />
                )}
                {readable && current && (
                    <p className="text-sm text-muted-foreground">
                        {t('assigned')}: {current.length ? current.map((r) => r.name).join(', ') : t('none')}
                    </p>
                )}
                {picker && (
                    <LoadState loading={catalog.loading} error={catalog.error} retry={catalog.reload} />
                )}
                {picker &&
                    catalog.data
                        ?.filter((r) => r.name.toLowerCase() !== 'developer')
                        .map((role) => (
                            <div key={role.id}>
                                <Checkbox
                                    label={role.name}
                                    checked={selected.includes(role.id)}
                                    disabled={
                                        !editable ||
                                        pending ||
                                        (role.name.toLowerCase() === 'admin' && !can('roles.manage'))
                                    }
                                    onChange={(e) => {
                                        setSuccess(false)
                                        setDraft(
                                            e.target.checked
                                                ? [...selected, role.id]
                                                : selected.filter((id) => id !== role.id),
                                        )
                                    }}
                                />
                            </div>
                        ))}
                {!editable && <p>{t('rolesReadonly')}</p>}
                <UserError error={error} />
                {success && <p role="status">{t('saved')}</p>}
                {editable && (
                    <div className="flex justify-end">
                        <Button
                            disabled={pending || !draft}
                            onClick={() => {
                                setSuccess(false)
                                setConfirm(true)
                            }}
                        >
                            {t('saveRoles')}
                        </Button>
                    </div>
                )}
            </CardBody>
            {editable && auth.permissionsVerified && !auth.transitioning && (
                <Modal
                    open={confirm}
                    title={t('confirmRoles')}
                    description={t('replaceWarning')}
                    onClose={() => {
                        if (!busy.current) setConfirm(false)
                    }}
                    footer={
                        <>
                            <Button variant="outline" disabled={pending} onClick={() => setConfirm(false)}>
                                {t('cancel')}
                            </Button>
                            <Button loading={pending} onClick={() => void save()}>
                                {t('confirm')}
                            </Button>
                        </>
                    }
                >
                    <p>
                        {selected
                            .map(
                                (id) =>
                                    current?.find((r) => r.id === id)?.name ??
                                    catalog.data?.find((r) => r.id === id)?.name ??
                                    id,
                            )
                            .join(', ')}
                    </p>
                </Modal>
            )}
        </Card>
    )
}
