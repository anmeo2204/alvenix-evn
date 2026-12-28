import {useEffect, useId, useState, type FormEvent} from 'react'
import {useNavigate, useParams} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, CardHeader, Field, Input} from '@/components/ui'
import {PageHeader} from '@/layout/PageHeader'
import {ApiErrorAlert, LoadingRows} from '@/components/ApiErrorAlert'
import {usePermission} from '@/features/identity/PermissionGate'
import {createEmployee, getEmployee, updateEmployee, type EmployeeInput} from './api'

const empty: EmployeeInput = {hr_code: '', full_name: '', short_name: ''}
export function StaffForm() {
    const {id} = useParams()
    const editing = Boolean(id)
    const {t} = useTranslation('staff')
    const can = usePermission()
    const navigate = useNavigate()
    const [form, setForm] = useState<EmployeeInput>(empty)
    const [error, setError] = useState<unknown>()
    const [loading, setLoading] = useState(editing)
    const ids = {hr_code: useId(), full_name: useId(), short_name: useId()}
    const [pending, setPending] = useState(false)
    const editable = editing ? can('staff.update') : can('staff.create')
    useEffect(() => {
        if (!id) return
        const controller = new AbortController()
        void getEmployee(id, controller.signal)
            .then((e) =>
                setForm({
                    hr_code: e.hr_code,
                    full_name: e.full_name,
                    short_name: e.short_name,
                }),
            )
            .catch((e: unknown) => {
                if (!controller.signal.aborted) setError(e)
            })
            .finally(() => {
                if (!controller.signal.aborted) setLoading(false)
            })
        return () => controller.abort()
    }, [id, t])
    async function submit(event: FormEvent) {
        event.preventDefault()
        if (pending || !(editing ? can('staff.update') : can('staff.create'))) return
        setPending(true)
        setError(undefined)
        try {
            if (id) await updateEmployee(id, form)
            else await createEmployee(form)
            navigate('/staff')
        } catch (e) {
            setError(e)
        } finally {
            setPending(false)
        }
    }
    return (
        <>
            <PageHeader
                title={editing ? t('edit') : t('new')}
                breadcrumbs={[{label: t('title'), to: '/staff'}, {label: editing ? t('edit') : t('new')}]}
            />
            <Card className="mx-auto max-w-2xl">
                <CardHeader title={editing ? t('edit') : t('new')} subtitle={t('formSubtitle')} />
                <CardBody>
                    {loading ? (
                        <LoadingRows label={t('loading')} />
                    ) : (
                        <form className="space-y-4" onSubmit={(e) => void submit(e)}>
                            {(['hr_code', 'full_name', 'short_name'] as const).map((key) => (
                                <Field key={key} label={t(key)} htmlFor={ids[key]} required>
                                    <Input
                                        disabled={!editable || pending}
                                        id={ids[key]}
                                        required
                                        value={form[key]}
                                        onChange={(e) => setForm({...form, [key]: e.target.value})}
                                    />
                                </Field>
                            ))}
                            <ApiErrorAlert error={error} />
                            <div className="flex justify-end gap-2">
                                <Button
                                    type="button"
                                    variant="outline"
                                    disabled={pending}
                                    onClick={() => navigate('/staff')}
                                >
                                    {t('cancel')}
                                </Button>
                                <Button type="submit" disabled={!editable} loading={pending}>
                                    {t('save')}
                                </Button>
                            </div>
                        </form>
                    )}
                </CardBody>
            </Card>
        </>
    )
}
