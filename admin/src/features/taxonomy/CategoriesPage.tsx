import {useEffect, useId, useRef, useState, type FormEvent} from 'react'
import {useSlug} from '@/lib/slug'
import {useTranslation} from 'react-i18next'
import {ArrowDown, ArrowUp, CornerDownRight, Pencil, Plus, Trash2} from 'lucide-react'
import {Button, Card, Field, Input, Modal, Select} from '@/components/ui'
import {ActionsTh, EmptyState, Table, Td, Th, THead, Tr} from '@/components/DataTable'
import {ApiErrorAlert, LoadState} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {useLoad} from '@/lib/useLoad'
import {
    createCategory,
    deleteCategory,
    flattenTree,
    getCategoryTree,
    moveCategory,
    patchCategory,
    type Category,
} from './api'

type Editing = {category?: Category} | null

export function CategoriesPage() {
    const {t} = useTranslation('taxonomy')
    const can = usePermission()
    const {data, loading, error, reload} = useLoad(getCategoryTree, can('categories.list'))
    const [editing, setEditing] = useState<Editing>(null)
    const [removing, setRemoving] = useState<Category | null>(null)
    const [actionError, setActionError] = useState<unknown>()
    const canCreate = can('categories.create')
    const canUpdate = can('categories.update')
    const canDelete = can('categories.delete')
    const canReorder = can('categories.reorder')
    const rowActions = canUpdate || canDelete || canReorder
    const flat = flattenTree(data ?? [])
    const moving = useRef(false)
    const [notice, setNotice] = useState('')
    const focusAfter = useRef<{id: string; dir: 'up' | 'down'} | null>(null)

    // After a move the pressed button may become disabled; keep focus on a usable one.
    useEffect(() => {
        const target = focusAfter.current
        if (!target || loading) return
        focusAfter.current = null
        const pick = (dir: string) =>
            document.querySelector<HTMLButtonElement>(`[data-move="${target.id}:${dir}"]:not(:disabled)`)
        ;(pick(target.dir) ?? pick(target.dir === 'up' ? 'down' : 'up'))?.focus()
    }, [data, loading])

    async function move(category: Category, dir: 'up' | 'down') {
        if (moving.current) return // one move at a time: the list is renumbered on the server
        moving.current = true
        setActionError(undefined)
        setNotice('')
        try {
            await moveCategory(category.id, dir)
            focusAfter.current = {id: category.id, dir}
            setNotice(t('orderUpdated'))
            reload()
        } catch (e) {
            setActionError(e)
            setNotice(t('orderFailed'))
        }
        moving.current = false
    }

    async function confirmDelete() {
        if (!removing) return
        setActionError(undefined)
        try {
            await deleteCategory(removing.id)
            reload()
        } catch (e) {
            setActionError(e)
        }
        setRemoving(null)
    }
    // The form creates or edits; each needs its own permission.
    const editAllowed = editing ? (editing.category ? canUpdate : canCreate) : false
    return (
        <>
            <PageHeader
                title={t('categories')}
                action={
                    canCreate && (
                        <Button onClick={() => setEditing({})}>
                            <Plus aria-hidden className="h-3.5 w-3.5" />
                            {t('newCategory')}
                        </Button>
                    )
                }
            />
            <ApiErrorAlert error={actionError} />
            <p role="status" className="sr-only">
                {notice}
            </p>
            <Card>
                <LoadState loading={loading} error={error} reload={reload} />
                {data &&
                    (flat.length === 0 ? (
                        <EmptyState message={t('noCategories')} />
                    ) : (
                        <Table>
                            <THead>
                                <Th>{t('name')}</Th>
                                <Th>{t('slug')}</Th>
                                {rowActions && <ActionsTh />}
                            </THead>
                            <tbody>
                                {flat.map(({category, depth, first, last}) => (
                                    <Tr key={category.id}>
                                        <Td>
                                            <span
                                                className="flex items-center gap-1.5 font-medium"
                                                style={{paddingLeft: `${depth * 1.5}rem`}}
                                            >
                                                {depth > 0 && (
                                                    <CornerDownRight
                                                        aria-hidden
                                                        className="h-3.5 w-3.5 shrink-0 text-muted-foreground"
                                                    />
                                                )}
                                                {category.name}
                                            </span>
                                        </Td>
                                        <Td>
                                            <code className="text-xs text-muted-foreground">
                                                {category.slug}
                                            </code>
                                        </Td>
                                        {rowActions && (
                                            <Td className="text-right">
                                                <div className="flex justify-end gap-1">
                                                    {canReorder && (
                                                        <>
                                                            <Button
                                                                size="sm"
                                                                variant="ghost"
                                                                data-move={`${category.id}:up`}
                                                                disabled={first}
                                                                aria-label={t('moveUpNamed', {
                                                                    name: category.name,
                                                                })}
                                                                onClick={() => void move(category, 'up')}
                                                            >
                                                                <ArrowUp
                                                                    aria-hidden
                                                                    className="h-3.5 w-3.5"
                                                                />
                                                                {t('moveUp')}
                                                            </Button>
                                                            <Button
                                                                size="sm"
                                                                variant="ghost"
                                                                data-move={`${category.id}:down`}
                                                                disabled={last}
                                                                aria-label={t('moveDownNamed', {
                                                                    name: category.name,
                                                                })}
                                                                onClick={() => void move(category, 'down')}
                                                            >
                                                                <ArrowDown
                                                                    aria-hidden
                                                                    className="h-3.5 w-3.5"
                                                                />
                                                                {t('moveDown')}
                                                            </Button>
                                                        </>
                                                    )}
                                                    {canUpdate && (
                                                        <Button
                                                            size="sm"
                                                            variant="ghost"
                                                            onClick={() => setEditing({category})}
                                                        >
                                                            <Pencil aria-hidden className="h-3.5 w-3.5" />
                                                            {t('edit')}
                                                            <span className="sr-only"> {category.name}</span>
                                                        </Button>
                                                    )}
                                                    {canDelete && (
                                                        <Button
                                                            size="sm"
                                                            variant="ghost"
                                                            tone="danger"
                                                            className="text-danger"
                                                            onClick={() => setRemoving(category)}
                                                        >
                                                            <Trash2 aria-hidden className="h-3.5 w-3.5" />
                                                            {t('delete')}
                                                            <span className="sr-only"> {category.name}</span>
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
            </Card>
            <Modal
                open={!!editing && editAllowed}
                title={editing?.category ? t('editCategory') : t('newCategory')}
                onClose={() => setEditing(null)}
            >
                {editing && editAllowed && (
                    <CategoryForm
                        key={editing.category?.id ?? 'new'}
                        category={editing.category}
                        tree={data ?? []}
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
                title={t('deleteCategory')}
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

function CategoryForm({
    category,
    tree,
    onDone,
    onCancel,
}: {
    category?: Category
    tree: Parameters<typeof flattenTree>[0]
    onDone: () => void
    onCancel: () => void
}) {
    const {t} = useTranslation('taxonomy')
    const fieldId = useId()
    const [name, setName] = useState(category?.name ?? '')
    const {slug, onName, onSlug} = useSlug(category?.slug)
    const [parent, setParent] = useState(category?.parent_id ?? '')
    const [error, setError] = useState<unknown>()
    const [pending, setPending] = useState(false)
    // Parent candidates exclude the edited category and its descendants (cycle).
    const options = [
        {value: '', label: t('noParent')},
        ...flattenTree(tree, category?.id).map(({category: c, depth}) => ({
            value: c.id,
            label: `${'— '.repeat(depth)}${c.name}`,
        })),
    ]
    async function submit(e: FormEvent) {
        e.preventDefault()
        setPending(true)
        setError(undefined)
        const body = {name, slug, parent_id: parent || null}
        try {
            await (category ? patchCategory(category.id, body) : createCategory(body))
            onDone()
        } catch (failure) {
            setError(failure)
            setPending(false)
        }
    }
    return (
        <form
            onSubmit={submit}
            className="space-y-3"
            aria-label={category ? t('editCategory') : t('newCategory')}
        >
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
            <Field label={t('parent')}>
                <Select aria-label={t('parent')} value={parent} options={options} onChange={setParent} />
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
