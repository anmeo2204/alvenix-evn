import {useState, type FormEvent} from 'react'
import {useTranslation} from 'react-i18next'
import {Button, Card, CardBody, Input} from '@/components/ui'
import {ApiErrorAlert, LoadState} from '@/components/ApiErrorAlert'
import {createFolder, deleteFolder, renameFolder, type Folder} from './api'

export function Folders({
    folders,
    onChange,
}: {
    folders: {data?: Folder[]; loading: boolean; error?: unknown; reload: () => void}
    onChange: () => void
}) {
    const {t} = useTranslation('media')
    const [name, setName] = useState('')
    const [renaming, setRenaming] = useState<Folder | null>(null)
    const [error, setError] = useState<unknown>()
    async function run(action: () => Promise<unknown>) {
        setError(undefined)
        try {
            await action()
            setName('')
            setRenaming(null)
            onChange()
        } catch (e) {
            setError(e)
        }
    }
    function submit(e: FormEvent) {
        e.preventDefault()
        void run(() => (renaming ? renameFolder(renaming.id, name) : createFolder({name})))
    }
    return (
        <Card>
            <CardBody className="space-y-3">
                <h2 className="text-base font-semibold text-foreground">{t('folders')}</h2>
                <LoadState loading={folders.loading} error={folders.error} reload={folders.reload} />
                <ul className="space-y-2">
                    {folders.data?.map((f) => (
                        <li key={f.id} className="flex flex-wrap items-center gap-2">
                            <span className="min-w-0 flex-1 truncate">{f.name}</span>
                            <Button
                                size="sm"
                                variant="outline"
                                onClick={() => {
                                    setRenaming(f)
                                    setName(f.name)
                                }}
                            >
                                {t('rename')}
                                <span className="sr-only"> {f.name}</span>
                            </Button>
                            <Button
                                size="sm"
                                variant="danger"
                                onClick={() => void run(() => deleteFolder(f.id))}
                            >
                                {t('delete')}
                                <span className="sr-only"> {f.name}</span>
                            </Button>
                        </li>
                    ))}
                </ul>
                <form onSubmit={submit} className="flex flex-wrap items-end gap-3">
                    <label className="block">
                        {t('folderName')}
                        <Input required value={name} onChange={(e) => setName(e.target.value)} />
                    </label>
                    <Button type="submit">{renaming ? t('saveFolder') : t('createFolder')}</Button>
                    {renaming && (
                        <Button
                            type="button"
                            onClick={() => {
                                setRenaming(null)
                                setName('')
                            }}
                        >
                            {t('cancel')}
                        </Button>
                    )}
                </form>
                <ApiErrorAlert error={error} />
            </CardBody>
        </Card>
    )
}
