import {useCallback, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, CardHeader, Checkbox} from '@/components/ui'
import {ApiErrorAlert, LoadState} from '@/components/ApiErrorAlert'
import {usePermission} from '@/features/identity/PermissionGate'
import {flattenTree, getCategoryTree, listTags} from '@/features/taxonomy/api'
import {useLoad} from '@/lib/useLoad'
import {getContentCategories, getContentTags, setContentCategories, setContentTags} from './api'

interface Item {
    id: string
    label: string
}

export function ContentTaxonomy({contentId}: {contentId: string}) {
    const {t} = useTranslation('content')
    const can = usePermission()
    const loadLinked = useCallback((s: AbortSignal) => getContentCategories(contentId, s), [contentId])
    const loadLinkedTags = useCallback((s: AbortSignal) => getContentTags(contentId, s), [contentId])
    const loadTags = useCallback((s: AbortSignal) => listTags(1, s, 100), [])
    const linkedCategories = useLoad(loadLinked)
    const linkedTags = useLoad(loadLinkedTags)
    // Candidates need categories.read / tags.read; without them show only the current labels.
    const tree = useLoad(getCategoryTree, can('categories.list'))
    const tags = useLoad(loadTags, can('tags.list'))
    return (
        <Card role="region" aria-label={t('taxonomy')}>
            <CardHeader title={t('taxonomy')} />
            <CardBody className="space-y-4">
                <LoadState
                    loading={linkedCategories.loading}
                    error={linkedCategories.error}
                    reload={linkedCategories.reload}
                />
                {linkedCategories.data && (
                    <LinkSection
                        title={t('categories')}
                        linked={linkedCategories.data.map((c) => ({id: c.id, label: c.name}))}
                        candidates={
                            can('categories.list') && tree.data
                                ? flattenTree(tree.data).map(({category, depth}) => ({
                                      id: category.id,
                                      label: `${'— '.repeat(depth)}${category.name}`,
                                  }))
                                : undefined
                        }
                        onSave={(ids) => setContentCategories(contentId, ids)}
                    />
                )}
                <LoadState loading={linkedTags.loading} error={linkedTags.error} reload={linkedTags.reload} />
                {linkedTags.data && (
                    <LinkSection
                        title={t('tags')}
                        linked={linkedTags.data.map((tag) => ({id: tag.id, label: tag.name}))}
                        // shortcut: first 100 tags only, add search/paging when a site has more.
                        candidates={
                            can('tags.list') && tags.data
                                ? tags.data.items.map((tag) => ({id: tag.id, label: tag.name}))
                                : undefined
                        }
                        onSave={(ids) => setContentTags(contentId, ids)}
                    />
                )}
            </CardBody>
        </Card>
    )
}

function LinkSection({
    title,
    linked,
    candidates,
    onSave,
}: {
    title: string
    linked: Item[]
    candidates?: Item[]
    onSave: (ids: string[]) => Promise<unknown>
}) {
    const {t} = useTranslation('content')
    const can = usePermission()
    const [selected, setSelected] = useState(linked.map((i) => i.id))
    const [current, setCurrent] = useState(linked)
    const [error, setError] = useState<unknown>()
    const [saved, setSaved] = useState(false)
    const editable = can('content.update') && !!candidates
    // Keep linked items missing from the candidate list (e.g. beyond the first page) selectable.
    const options = [...(candidates ?? []), ...current.filter((c) => !candidates?.some((o) => o.id === c.id))]

    async function save() {
        setError(undefined)
        setSaved(false)
        try {
            await onSave(selected)
            setCurrent(options.filter((o) => selected.includes(o.id)))
            setSaved(true)
        } catch (e) {
            setError(e)
        }
    }
    return (
        <fieldset className="min-w-0 space-y-2">
            <legend className="mb-1 text-sm font-medium text-foreground">{title}</legend>
            {!editable && (
                <p className="text-sm text-muted-foreground">
                    {current.map((c) => c.label).join(', ') || t('none')}
                </p>
            )}
            {editable &&
                options.map((o) => (
                    <div key={o.id} className="[overflow-wrap:anywhere]">
                        <Checkbox
                            label={o.label}
                            checked={selected.includes(o.id)}
                            onChange={(e) =>
                                setSelected(
                                    e.target.checked
                                        ? [...selected, o.id]
                                        : selected.filter((id) => id !== o.id),
                                )
                            }
                        />
                    </div>
                ))}
            {editable && (
                <Button variant="outline" size="sm" onClick={() => void save()}>
                    {t('saveTitle', {title})}
                </Button>
            )}
            {saved && <p role="status">{t('saved')}</p>}
            <ApiErrorAlert error={error} />
        </fieldset>
    )
}
