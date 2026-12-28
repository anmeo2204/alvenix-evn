import {useState, type FormEvent} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Field, Input, Panel, useToast} from '@/components/ui'
import {ApiErrorAlert} from '@/components/ApiErrorAlert'
import {updateProfile} from '@/features/identity/api'
import {useAuth} from '@/features/identity/useAuth'

/** Email (read-only) and the display name the user may edit. */
export function PersonalPanel() {
    const {t} = useTranslation('settings')
    const {toast} = useToast()
    const {user, refresh} = useAuth()
    const saved = user?.display_name ?? ''
    const [name, setName] = useState(saved)
    const [pending, setPending] = useState(false)
    const [error, setError] = useState<unknown>(null)
    const dirty = name.trim() !== saved

    async function submit(e: FormEvent) {
        e.preventDefault()
        if (!dirty || pending) return
        setPending(true)
        setError(null)
        try {
            await updateProfile(name)
            await refresh()
            toast({title: t('savedToast'), tone: 'success'})
        } catch (err) {
            setError(err)
        } finally {
            setPending(false)
        }
    }

    return (
        <Panel title={t('personalTitle')} subtitle={t('personalHint')}>
            <form onSubmit={submit}>
                <ApiErrorAlert error={error} />
                <div className="grid gap-4 sm:grid-cols-2">
                    <Field label={t('fullName')} htmlFor="pf-name">
                        <Input
                            id="pf-name"
                            value={name}
                            maxLength={100}
                            onChange={(e) => setName(e.target.value)}
                        />
                    </Field>
                    <Field label={t('email')} htmlFor="pf-email">
                        <Input id="pf-email" type="email" value={user?.email ?? ''} readOnly />
                    </Field>
                </div>
                <div className="mt-4">
                    <Button type="submit" disabled={!dirty || pending}>
                        {t('save')}
                    </Button>
                </div>
            </form>
        </Panel>
    )
}
