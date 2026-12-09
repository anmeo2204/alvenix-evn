import {useCallback, useState, type FormEvent} from 'react'
import {useNavigate, useParams} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, Input, Modal, Textarea} from '@/components/ui'
import {ApiError} from '@/lib/api'
import {ApiErrorAlert, LoadState} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {useLoad} from '@/lib/useLoad'
import {createContent, deleteContent, getContent, patchContent, type Content} from './api'
import {ContentLifecycle} from './ContentLifecycle'
import {ContentMedia} from './ContentMedia'
import {ContentTaxonomy} from './ContentTaxonomy'

export function ContentNew() {
    const {t} = useTranslation('content')
    return (
        <>
            <PageHeader title={t('new')} />
            <Card>
                <CardBody>
                    <ContentForm />
                </CardBody>
            </Card>
        </>
    )
}

export function ContentEdit() {
    const {t} = useTranslation('content')
    const {id = ''} = useParams()
    const navigate = useNavigate()
    const can = usePermission()
    const load = useCallback((signal: AbortSignal) => getContent(id, signal), [id])
    const {data, loading, error, reload} = useLoad(load)
    const [content, setContent] = useState<{source?: Content; value?: Content}>({})
    const [confirming, setConfirming] = useState(false)
    const [deleteError, setDeleteError] = useState<unknown>()
    // A transition result replaces the loaded record; a reload (new `data`) wins again.
    const current = content.source === data ? (content.value ?? data) : data

    async function remove() {
        setDeleteError(undefined)
        try {
            await deleteContent(id)
            navigate('/contents')
        } catch (e) {
            setDeleteError(e)
            setConfirming(false)
            if (e instanceof ApiError && (e.status === 409 || e.status === 404)) reload()
        }
    }
    return (
        <>
            <PageHeader title={current?.title ?? t('detail')} />
            <Card>
                <CardBody className="space-y-6">
                    <LoadState loading={loading} error={error} reload={reload} />
                    {current && (
                        <>
                            <p>
                                {t('status')}: {t(`status_${current.status}`)}
                                {current.scheduled_at && ` · ${t('scheduledAt')}: ${current.scheduled_at}`}
                            </p>
                            <ContentForm
                                key={`${current.id}:${current.updated_at}`}
                                content={current}
                                onSaved={(value) => setContent({source: data, value})}
                            />
                            <ContentLifecycle
                                content={current}
                                onUpdated={(value) => setContent({source: data, value})}
                                onStale={reload}
                            />
                            <ContentTaxonomy contentId={current.id} />
                            <ContentMedia contentId={current.id} />
                            {can('content.delete') && (
                                <Button variant="danger" onClick={() => setConfirming(true)}>
                                    {t('delete')}
                                </Button>
                            )}
                            <ApiErrorAlert error={deleteError} />
                        </>
                    )}
                </CardBody>
            </Card>
            <Modal
                open={confirming}
                title={t('deleteTitle')}
                onClose={() => setConfirming(false)}
                footer={
                    <>
                        <Button onClick={() => setConfirming(false)}>{t('cancel')}</Button>
                        <Button variant="danger" onClick={() => void remove()}>
                            {t('confirm')}
                        </Button>
                    </>
                }
            >
                <p>{t('deleteConfirm', {title: current?.title})}</p>
            </Modal>
        </>
    )
}

/** Create when `content` is absent, otherwise edit (fields lock without `content.update`). */
function ContentForm({content, onSaved}: {content?: Content; onSaved?: (content: Content) => void}) {
    const {t} = useTranslation('content')
    const can = usePermission()
    const navigate = useNavigate()
    const [title, setTitle] = useState(content?.title ?? '')
    const [slug, setSlug] = useState(content?.slug ?? '')
    const [body, setBody] = useState(content?.body ?? '')
    const [error, setError] = useState<unknown>()
    const [pending, setPending] = useState(false)
    const editable = content ? can('content.update') : can('content.create')

    async function submit(e: FormEvent) {
        e.preventDefault()
        setPending(true)
        setError(undefined)
        try {
            const input = {title, slug, body}
            if (content) onSaved?.(await patchContent(content.id, input))
            else navigate(`/contents/${(await createContent(input)).id}`)
        } catch (failure) {
            setError(failure)
        } finally {
            setPending(false)
        }
    }
    return (
        <form onSubmit={submit} className="space-y-3" aria-label={t('form')}>
            <label className="block">
                {t('titleField')}
                <Input
                    required
                    disabled={!editable}
                    value={title}
                    onChange={(e) => setTitle(e.target.value)}
                />
            </label>
            <label className="block">
                {t('slug')}
                <Input required disabled={!editable} value={slug} onChange={(e) => setSlug(e.target.value)} />
            </label>
            <label className="block">
                {t('body')}
                <Textarea disabled={!editable} value={body} onChange={(e) => setBody(e.target.value)} />
            </label>
            <ApiErrorAlert error={error} />
            {editable && (
                <Button type="submit" loading={pending}>
                    {content ? t('save') : t('create')}
                </Button>
            )}
        </form>
    )
}
