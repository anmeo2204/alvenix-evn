import {useRef, useState, type FormEvent} from 'react'
import {useNavigate} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, CardHeader, Field, Input} from '@/components/ui'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {createUser, validPassword} from './api'
import {UserError} from './shared'

export function UserNew() {
    const {t} = useTranslation('users')
    const can = usePermission()
    const navigate = useNavigate()
    const [email, setEmail] = useState('')
    const [password, setPassword] = useState('')
    const [error, setError] = useState<unknown>()
    const [pending, setPending] = useState(false)
    const busy = useRef(false)
    async function submit(event: FormEvent) {
        event.preventDefault()
        if (busy.current || !can('users.manage')) return
        if (!validPassword(password)) {
            setError(new Error(t('passwordPolicy')))
            return
        }
        busy.current = true
        setPending(true)
        setError(undefined)
        try {
            const user = await createUser(email, password)
            setPassword('')
            navigate(`/users/${user.id}`)
        } catch (failure) {
            setError(failure)
        } finally {
            busy.current = false
            setPending(false)
        }
    }
    return (
        <>
            <PageHeader
                title={t('new')}
                breadcrumbs={[{label: t('title'), to: '/users'}, {label: t('new')}]}
            />
            <Card className="mx-auto max-w-2xl">
                <CardHeader title={t('new')} subtitle={t('initial')} />
                <CardBody>
                    <form className="space-y-4" onSubmit={(e) => void submit(e)}>
                        <Field label={t('email')} htmlFor="user-email">
                            <Input
                                id="user-email"
                                type="email"
                                required
                                value={email}
                                disabled={pending}
                                onChange={(e) => setEmail(e.target.value)}
                            />
                        </Field>
                        <Field label={t('password')} htmlFor="user-password" hint={t('passwordPolicy')}>
                            <Input
                                id="user-password"
                                type="password"
                                autoComplete="new-password"
                                required
                                value={password}
                                disabled={pending}
                                onChange={(e) => setPassword(e.target.value)}
                            />
                        </Field>
                        <UserError error={error} />
                        <div className="flex justify-end gap-2">
                            <Button
                                type="button"
                                variant="outline"
                                disabled={pending}
                                onClick={() => {
                                    setPassword('')
                                    navigate('/users')
                                }}
                            >
                                {t('cancel')}
                            </Button>
                            <Button type="submit" loading={pending}>
                                {t('create')}
                            </Button>
                        </div>
                    </form>
                </CardBody>
            </Card>
        </>
    )
}
