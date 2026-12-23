import {lazy, Suspense, useCallback, useState, type FormEvent} from 'react'
import {useSlug} from '@/lib/slug'
import {useNavigate, useParams} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {Badge, Button, Card, CardBody, CardHeader, Field, Input, Modal, Skeleton} from '@/components/ui'
import {ApiError} from '@/lib/api'
import {ApiErrorAlert, LoadState} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {useLoad} from '@/lib/useLoad'
import {statusTone, createContent, deleteContent, getContent, patchContent, type Content} from './api'
import {ContentLifecycle} from './ContentLifecycle'
import {ContentMedia} from './ContentMedia'
import {ContentTaxonomy} from './ContentTaxonomy'

// Lazy so Tiptap/ProseMirror stay out of the main bundle.
const RichTextEditor = lazy(() =>
    import('@/components/ui/RichTextEditor').then((m) => ({default: m.RichTextEditor})),
)

// Tiptap reports an empty document as <p></p>; the API contract for empty is ''.
const emptyDoc = /^(<p><\/p>)?$/

export function ContentNew() {
    const {t} = useTranslation('content')
    return (
        <>
            <PageHeader title={t('new')} />
            <Card>
                <CardHeader title={t('form')} />
                <CardBody>
                    <ContentForm />
                </CardBody>
            </Card>
        </>
    )
}

export function ContentEdit() {
    const {t, i18n} = useTranslation('content')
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
            <LoadState loading={loading} error={error} reload={reload} />
            {current && (
                <div className="grid gap-6 lg:grid-cols-3">
                    <Card className="lg:col-span-2">
                        <CardHeader
                            title={t('form')}
                            action={
                                <p className="flex items-center gap-2 text-xs text-muted-foreground">
                                    <Badge tone={statusTone[current.status]} variant="dot">
                                        {t(`status_${current.status}`)}
                                    </Badge>
                                    {current.scheduled_at &&
                                        `${t('scheduledAt')}: ${new Date(current.scheduled_at).toLocaleString(i18n.language)}`}
                                </p>
                            }
                        />
                        <CardBody className="space-y-6">
                            <ContentForm
                                key={`${current.id}:${current.updated_at}`}
                                content={current}
                                onSaved={(value) => setContent({source: data, value})}
                            />
                            {can('content.delete') && (
                                <div className="border-t border-border pt-4">
                                    <Button tone="danger" variant="solid" onClick={() => setConfirming(true)}>
                                        {t('delete')}
                                    </Button>
                                </div>
                            )}
                            <ApiErrorAlert error={deleteError} />
                        </CardBody>
                    </Card>
                    <div className="space-y-6">
                        <ContentLifecycle
                            content={current}
                            onUpdated={(value) => setContent({source: data, value})}
                            onStale={reload}
                        />
                        <ContentTaxonomy contentId={current.id} />
                        <ContentMedia contentId={current.id} />
                    </div>
                </div>
            )}
            <Modal
                open={confirming}
                title={t('deleteTitle')}
                onClose={() => setConfirming(false)}
                footer={
                    <>
                        <Button onClick={() => setConfirming(false)}>{t('cancel')}</Button>
                        <Button tone="danger" variant="solid" onClick={() => void remove()}>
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
    const {t} = useTranslation(['content', 'forms'])
    const can = usePermission()
    const navigate = useNavigate()
    const [title, setTitle] = useState(content?.title ?? '')
    const {slug, onName, onSlug} = useSlug(content?.slug)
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
        <form onSubmit={submit} className="space-y-4" aria-label={t('form')}>
            <Field label={t('titleField')} htmlFor="content-title">
                <Input
                    id="content-title"
                    required
                    disabled={!editable}
                    value={title}
                    onChange={(e) => {
                        setTitle(e.target.value)
                        onName(e.target.value)
                    }}
                />
            </Field>
            <Field label={t('slug')} htmlFor="content-slug">
                <Input
                    id="content-slug"
                    required
                    disabled={!editable}
                    value={slug}
                    onChange={(e) => onSlug(e.target.value)}
                />
            </Field>
            <Field label={t('body')}>
                <Suspense fallback={<Skeleton className="h-48 w-full" />}>
                    <RichTextEditor
                        aria-label={t('body')}
                        disabled={!editable}
                        value={body}
                        onChange={(html) => setBody(emptyDoc.test(html) ? '' : html)}
                        linkLabels={{
                            add: t('forms:editorsLinkAdd'),
                            remove: t('forms:editorsLinkRemove'),
                            url: t('forms:editorsLinkUrl'),
                            apply: t('forms:editorsLinkApply'),
                        }}
                    />
                </Suspense>
            </Field>
            <ApiErrorAlert error={error} />
            {editable && (
                <div className="flex justify-end gap-2">
                    <Button type="submit" loading={pending}>
                        {content ? t('save') : t('create')}
                    </Button>
                </div>
            )}
        </form>
    )
}
