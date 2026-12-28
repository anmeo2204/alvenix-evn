import {useState, type FormEvent} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Field, Panel, PasswordInput, useToast} from '@/components/ui'
import {ApiErrorAlert} from '@/components/ApiErrorAlert'
import {changePassword} from '@/features/identity/api'
import {validPassword} from '@/features/users/api'

const empty = {current: '', next: '', confirm: ''}

/** Self-service password change; other sessions of the user end server-side. */
export function PasswordPanel() {
    const {t} = useTranslation('settings')
    const {toast} = useToast()
    const [form, setForm] = useState(empty)
    const [pending, setPending] = useState(false)
    const [error, setError] = useState<unknown>(null)
    const set = (key: keyof typeof empty) => (value: string) => setForm((f) => ({...f, [key]: value}))
    const mismatch = form.confirm !== '' && form.confirm !== form.next
    const ready = form.current !== '' && validPassword(form.next) && form.next === form.confirm

    async function submit(e: FormEvent) {
        e.preventDefault()
        if (!ready || pending) return
        setPending(true)
        setError(null)
        try {
            await changePassword(form.current, form.next)
            setForm(empty)
            toast({title: t('passwordUpdatedToast'), tone: 'success'})
        } catch (err) {
            setError(err)
        } finally {
            setPending(false)
        }
    }

    return (
        <Panel title={t('passwordTitle')} subtitle={t('passwordHint')}>
            <form onSubmit={submit}>
                <ApiErrorAlert error={error} />
                <div className="grid gap-4 sm:grid-cols-2">
                    <Field label={t('currentPassword')} htmlFor="pf-cur" className="sm:col-span-2">
                        <PasswordInput
                            id="pf-cur"
                            autoComplete="current-password"
                            value={form.current}
                            onChange={set('current')}
                        />
                    </Field>
                    <Field label={t('newPassword')} htmlFor="pf-new" hint={t('users:passwordPolicy')}>
                        <PasswordInput
                            id="pf-new"
                            autoComplete="new-password"
                            value={form.next}
                            onChange={set('next')}
                        />
                    </Field>
                    <Field
                        label={t('confirmPassword')}
                        htmlFor="pf-cnf"
                        error={mismatch ? t('passwordMismatch') : undefined}
                    >
                        <PasswordInput
                            id="pf-cnf"
                            autoComplete="new-password"
                            value={form.confirm}
                            onChange={set('confirm')}
                        />
                    </Field>
                </div>
                <div className="mt-4">
                    <Button type="submit" variant="soft" disabled={!ready || pending}>
                        {t('updatePassword')}
                    </Button>
                </div>
            </form>
        </Panel>
    )
}
