import {useState, type FormEvent} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, Input, Modal, Select} from '@/components/ui'
import {ApiErrorAlert, LoadState} from '@/components/ApiErrorAlert'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {useLoad} from '@/lib/useLoad'
import {
    createCategory,
    deleteCategory,
    flattenTree,
    getCategoryTree,
    patchCategory,
    type Category,
} from './api'

type Editing = {category?: Category} | null

export function CategoriesPage() {
    const {t} = useTranslation('taxonomy')
    const can = usePermission()
    const {data, loading, error, reload} = useLoad(getCategoryTree, can('categories.read'))
    const [editing, setEditing] = useState<Editing>(null)
    const [removing, setRemoving] = useState<Category | null>(null)
    const [actionError, setActionError] = useState<unknown>()
    const manage = can('categories.manage')
    const flat = flattenTree(data ?? [])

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
    return (
        <>
            <PageHeader title={t('categories')} />
            <Card>
                <CardBody className="space-y-4">
                    {manage && <Button onClick={() => setEditing({})}>{t('newCategory')}</Button>}
                    <LoadState loading={loading} error={error} reload={reload} />
                    <ApiErrorAlert error={actionError} />
                    {data && flat.length === 0 && <p>{t('noCategories')}</p>}
                    <ul className="space-y-1">
                        {flat.map(({category, depth}) => (
                            <li
                                key={category.id}
                                className="flex items-center gap-3"
                                style={{paddingLeft: `${depth * 1.5}rem`}}
                            >
                                <span>{category.name}</span>
                                <code className="text-xs text-muted-foreground">{category.slug}</code>
                                {manage && (
                                    <>
                                        <Button
                                            size="sm"
                                            variant="outline"
                                            onClick={() => setEditing({category})}
                                        >
                                            {t('edit')}
                                            <span className="sr-only"> {category.name}</span>
                                        </Button>
                                        <Button
                                            size="sm"
                                            variant="danger"
                                            onClick={() => setRemoving(category)}
                                        >
                                            {t('delete')}
                                            <span className="sr-only"> {category.name}</span>
                                        </Button>
                                    </>
                                )}
                            </li>
                        ))}
                    </ul>
                    {editing && manage && (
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
                </CardBody>
            </Card>
            <Modal
                open={!!removing}
                title={t('deleteCategory')}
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
    const [name, setName] = useState(category?.name ?? '')
    const [slug, setSlug] = useState(category?.slug ?? '')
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
            <label className="block">
                {t('name')}
                <Input required value={name} onChange={(e) => setName(e.target.value)} />
            </label>
            <label className="block">
                {t('slug')}
                <Input required value={slug} onChange={(e) => setSlug(e.target.value)} />
            </label>
            <div>
                <span>{t('parent')}</span>
                <Select aria-label={t('parent')} value={parent} options={options} onChange={setParent} />
            </div>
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
