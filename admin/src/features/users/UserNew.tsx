import {useRef, useState, type FormEvent} from 'react'
import {Link, useNavigate} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, Input} from '@/components/ui'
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
            <PageHeader title={t('new')} />
            <Card>
                <CardBody>
                    <form className="space-y-4" onSubmit={(e) => void submit(e)}>
                        <p>{t('initial')}</p>
                        <label className="block">
                            {t('email')}
                            <Input
                                type="email"
                                required
                                value={email}
                                disabled={pending}
                                onChange={(e) => setEmail(e.target.value)}
                            />
                        </label>
                        <label className="block">
                            {t('password')}
                            <Input
                                type="password"
                                autoComplete="new-password"
                                required
                                value={password}
                                disabled={pending}
                                onChange={(e) => setPassword(e.target.value)}
                            />
                        </label>
                        <p>{t('passwordPolicy')}</p>
                        <UserError error={error} />
                        <Button type="submit" loading={pending}>
                            {t('create')}
                        </Button>{' '}
                        <Link to="/users" onClick={() => setPassword('')}>
                            {t('cancel')}
                        </Link>
                    </form>
                </CardBody>
            </Card>
        </>
    )
}
