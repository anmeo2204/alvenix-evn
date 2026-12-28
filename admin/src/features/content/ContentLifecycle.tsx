import {useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, CardHeader, Field, Input} from '@/components/ui'
import {ApiError} from '@/lib/api'
import {ApiErrorAlert} from '@/components/ApiErrorAlert'
import {usePermission} from '@/features/identity/PermissionGate'
import {transitionContent, type Content, type Transition} from './api'

const actions: Record<Content['status'], Transition[]> = {
    draft: ['publish', 'schedule', 'archive'],
    scheduled: ['publish', 'schedule', 'cancel-schedule', 'archive'],
    published: ['unpublish', 'archive'],
    archived: ['restore'],
}

export function ContentLifecycle({
    content,
    onUpdated,
    onStale,
}: {
    content: Content
    onUpdated: (content: Content) => void
    /** The record changed or vanished (409/404): reload it. */
    onStale: () => void
}) {
    const {t} = useTranslation('content')
    const can = usePermission()
    const [at, setAt] = useState('')
    const [error, setError] = useState<unknown>()
    const [pending, setPending] = useState(false)
    if (!can('content.publish')) return null

    async function run(action: Transition) {
        setPending(true)
        setError(undefined)
        try {
            // datetime-local has no zone; the API needs RFC 3339 with one.
            onUpdated(
                await transitionContent(
                    content.id,
                    action,
                    action === 'schedule' ? new Date(at).toISOString() : undefined,
                ),
            )
        } catch (e) {
            setError(e)
            if (e instanceof ApiError && (e.status === 409 || e.status === 404)) onStale()
        } finally {
            setPending(false)
        }
    }
    return (
        <Card role="region" aria-label={t('lifecycle')}>
            <CardHeader title={t('lifecycle')} />
            <CardBody className="space-y-3">
                {actions[content.status].includes('schedule') && (
                    <Field label={t('scheduledAt')} htmlFor="content-schedule-at">
                        <Input
                            id="content-schedule-at"
                            type="datetime-local"
                            value={at}
                            onChange={(e) => setAt(e.target.value)}
                        />
                    </Field>
                )}
                <div className="flex flex-wrap gap-2">
                    {actions[content.status].map((action) => (
                        <Button
                            key={action}
                            disabled={pending || (action === 'schedule' && !at)}
                            onClick={() => void run(action)}
                        >
                            {t(
                                action === 'schedule' && content.status === 'scheduled'
                                    ? 'action_reschedule'
                                    : `action_${action}`,
                            )}
                        </Button>
                    ))}
                </div>
                <ApiErrorAlert error={error} />
            </CardBody>
        </Card>
    )
}
