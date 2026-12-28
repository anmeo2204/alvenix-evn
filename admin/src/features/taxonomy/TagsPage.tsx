import {useCallback, useId, useState, type FormEvent} from 'react'
import {useSlug} from '@/lib/slug'
import {useTranslation} from 'react-i18next'
import {Pencil, Plus, Trash2} from 'lucide-react'
import {Button, Card, Field, Input, Modal, Pagination} from '@/components/ui'
import {ActionsTh, EmptyState, Table, Td, Th, THead, Tr} from '@/components/DataTable'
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
    const {data, loading, error, reload} = useLoad(load, can('tags.list'))
    const [editing, setEditing] = useState<Editing>(null)
    const [removing, setRemoving] = useState<Tag | null>(null)
    const [actionError, setActionError] = useState<unknown>()
    const canCreate = can('tags.create')
    const canUpdate = can('tags.update')
    const canDelete = can('tags.delete')
    const rowActions = canUpdate || canDelete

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
    const editAllowed = editing ? (editing.tag ? canUpdate : canCreate) : false
    return (
        <>
            <PageHeader
                title={t('tags')}
                action={
                    canCreate && (
                        <Button onClick={() => setEditing({})}>
                            <Plus aria-hidden className="h-3.5 w-3.5" />
                            {t('newTag')}
                        </Button>
                    )
                }
            />
            <ApiErrorAlert error={actionError} />
            <Card>
                <LoadState loading={loading} error={error} reload={reload} />
                {data &&
                    (data.items.length === 0 ? (
                        <EmptyState message={t('noTags')} />
                    ) : (
                        <Table>
                            <THead>
                                <Th>{t('name')}</Th>
                                <Th>{t('slug')}</Th>
                                {rowActions && <ActionsTh />}
                            </THead>
                            <tbody>
                                {data.items.map((tag) => (
                                    <Tr key={tag.id}>
                                        <Td className="font-medium">{tag.name}</Td>
                                        <Td>
                                            <code className="text-xs text-muted-foreground">{tag.slug}</code>
                                        </Td>
                                        {rowActions && (
                                            <Td className="text-right">
                                                <div className="flex justify-end gap-1">
                                                    {canUpdate && (
                                                        <Button
                                                            size="sm"
                                                            variant="ghost"
                                                            onClick={() => setEditing({tag})}
                                                        >
                                                            <Pencil aria-hidden className="h-3.5 w-3.5" />
                                                            {t('edit')}
                                                            <span className="sr-only"> {tag.name}</span>
                                                        </Button>
                                                    )}
                                                    {canDelete && (
                                                        <Button
                                                            size="sm"
                                                            variant="ghost"
                                                            tone="danger"
                                                            className="text-danger"
                                                            onClick={() => setRemoving(tag)}
                                                        >
                                                            <Trash2 aria-hidden className="h-3.5 w-3.5" />
                                                            {t('delete')}
                                                            <span className="sr-only"> {tag.name}</span>
                                                        </Button>
                                                    )}
                                                </div>
                                            </Td>
                                        )}
                                    </Tr>
                                ))}
                            </tbody>
                        </Table>
                    ))}
                {data && (
                    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border px-4 py-3">
                        <p role="status" className="text-sm text-muted-foreground">
                            {t('totalTags', {count: data.pagination.total})}
                        </p>
                        <Pagination
                            page={page}
                            pageCount={data.pagination.total_pages}
                            onPageChange={(p) => !loading && setPage(p)}
                        />
                    </div>
                )}
            </Card>
            <Modal
                open={!!editing && editAllowed}
                title={editing?.tag ? t('editTag') : t('newTag')}
                onClose={() => setEditing(null)}
            >
                {editing && editAllowed && (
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
            </Modal>
            <Modal
                open={!!removing}
                title={t('deleteTag')}
                onClose={() => setRemoving(null)}
                footer={
                    <>
                        <Button variant="outline" onClick={() => setRemoving(null)}>
                            {t('cancel')}
                        </Button>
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
    const fieldId = useId()
    const [name, setName] = useState(tag?.name ?? '')
    const {slug, onName, onSlug} = useSlug(tag?.slug)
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
            <Field label={t('name')} htmlFor={`${fieldId}-name`}>
                <Input
                    id={`${fieldId}-name`}
                    required
                    value={name}
                    onChange={(e) => {
                        setName(e.target.value)
                        onName(e.target.value)
                    }}
                />
            </Field>
            <Field label={t('slug')} htmlFor={`${fieldId}-slug`}>
                <Input
                    id={`${fieldId}-slug`}
                    required
                    value={slug}
                    onChange={(e) => onSlug(e.target.value)}
                />
            </Field>
            <ApiErrorAlert error={error} />
            <div className="flex justify-end gap-2">
                <Button type="button" variant="outline" onClick={onCancel}>
                    {t('cancel')}
                </Button>
                <Button type="submit" loading={pending}>
                    {t('save')}
                </Button>
            </div>
        </form>
    )
}
