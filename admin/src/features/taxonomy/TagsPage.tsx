import {useCallback, useState, type FormEvent} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, Input, Modal} from '@/components/ui'
import {ApiErrorAlert, LoadState} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {useLoad} from '@/lib/useLoad'
import {createTag, deleteTag, listTags, patchTag, type Tag} from './api'

type Editing = {tag?: Tag} | null

export function TagsPage() {
    const {t} = useTranslation('taxonomy')
    const can = usePermission()
    const [page, setPage] = useState(1)
    const load = useCallback((signal: AbortSignal) => listTags(page, signal), [page])
    const {data, loading, error, reload} = useLoad(load, can('tags.read'))
    const [editing, setEditing] = useState<Editing>(null)
    const [removing, setRemoving] = useState<Tag | null>(null)
    const [actionError, setActionError] = useState<unknown>()
    const manage = can('tags.manage')

    async function confirmDelete() {
        if (!removing) return
        setActionError(undefined)
        try {
            await deleteTag(removing.id)
            reload()
        } catch (e) {
            setActionError(e)
        }
        setRemoving(null)
    }
    return (
        <>
            <PageHeader title={t('tags')} />
            <Card>
                <CardBody className="space-y-4">
                    {manage && <Button onClick={() => setEditing({})}>{t('newTag')}</Button>}
                    <LoadState loading={loading} error={error} reload={reload} />
                    <ApiErrorAlert error={actionError} />
                    {data && data.items.length === 0 && <p>{t('noTags')}</p>}
                    <ul className="space-y-1">
                        {data?.items.map((tag) => (
                            <li key={tag.id} className="flex items-center gap-3">
                                <span>{tag.name}</span>
                                <code className="text-xs text-muted-foreground">{tag.slug}</code>
                                {manage && (
                                    <>
                                        <Button size="sm" variant="outline" onClick={() => setEditing({tag})}>
                                            {t('edit')}
                                            <span className="sr-only"> {tag.name}</span>
                                        </Button>
                                        <Button size="sm" variant="danger" onClick={() => setRemoving(tag)}>
                                            {t('delete')}
                                            <span className="sr-only"> {tag.name}</span>
                                        </Button>
                                    </>
                                )}
                            </li>
                        ))}
                    </ul>
                    {data && (
                        <nav aria-label={t('pagination')} className="flex items-center gap-3">
                            <Button disabled={page <= 1 || loading} onClick={() => setPage(page - 1)}>
                                {t('previous')}
                            </Button>
                            <span>{t('page', {page, pages: data.pagination.total_pages})}</span>
                            <Button
                                disabled={page >= data.pagination.total_pages || loading}
                                onClick={() => setPage(page + 1)}
                            >
                                {t('next')}
                            </Button>
                        </nav>
                    )}
                    {editing && manage && (
                        <TagForm
                            key={editing.tag?.id ?? 'new'}
                            tag={editing.tag}
                            onDone={() => {
                                setEditing(null)
                                reload()
                            }}
                            onCancel={() => setEditing(null)}
                        />
                    )}
                </CardBody>
            </Card>
            <Modal
                open={!!removing}
                title={t('deleteTag')}
                onClose={() => setRemoving(null)}
                footer={
                    <>
                        <Button onClick={() => setRemoving(null)}>{t('cancel')}</Button>
                        <Button variant="danger" onClick={() => void confirmDelete()}>
                            {t('confirm')}
                        </Button>
                    </>
                }
            >
                <p>{t('deleteConfirm', {name: removing?.name})}</p>
            </Modal>
        </>
    )
}

function TagForm({tag, onDone, onCancel}: {tag?: Tag; onDone: () => void; onCancel: () => void}) {
    const {t} = useTranslation('taxonomy')
    const [name, setName] = useState(tag?.name ?? '')
    const [slug, setSlug] = useState(tag?.slug ?? '')
    const [error, setError] = useState<unknown>()
    const [pending, setPending] = useState(false)
    async function submit(e: FormEvent) {
        e.preventDefault()
        setPending(true)
        setError(undefined)
        try {
            await (tag ? patchTag(tag.id, {name, slug}) : createTag({name, slug}))
            onDone()
        } catch (failure) {
            setError(failure)
            setPending(false)
        }
    }
    return (
        <form onSubmit={submit} className="space-y-3" aria-label={tag ? t('editTag') : t('newTag')}>
            <label className="block">
                {t('name')}
                <Input required value={name} onChange={(e) => setName(e.target.value)} />
            </label>
            <label className="block">
                {t('slug')}
                <Input required value={slug} onChange={(e) => setSlug(e.target.value)} />
            </label>
            <ApiErrorAlert error={error} />
            <Button type="submit" loading={pending}>
                {t('save')}
            </Button>
            <Button type="button" onClick={onCancel}>
                {t('cancel')}
            </Button>
        </form>
    )
}
