import {useCallback, useEffect, useId, useState, type FormEvent} from 'react'
import {useTranslation} from 'react-i18next'
import {Pencil, Plus, Trash2} from 'lucide-react'
import {
    Badge,
    Button,
    Card,
    DatePicker,
    Field,
    Input,
    Modal,
    Select,
    Tab,
    TabList,
    Tabs,
    useToast,
} from '@/components/ui'
import {ActionsTh, EmptyState, THead, Table, Td, Th, Tr} from '@/components/DataTable'
import {LoadingRows} from '@/components/ApiErrorAlert'
import {ConfirmModal} from '@/components/ConfirmModal'
import {useConfirm} from '@/components/useConfirm'
import {PageHeader} from '@/layout/PageHeader'
import {formatDMY, fromISODate, toISODate} from '@/lib/dates'
import {errorDetails, errorText, isAbortError} from '@/lib/api'
import {usePermission} from '@/features/identity/PermissionGate'
import {
    createHoliday,
    deleteHoliday,
    listHolidays,
    suggestHolidays,
    updateHoliday,
    type Holiday,
    type HolidayKind,
    type HolidaySuggestion,
} from './api'

/** Years offered as tabs: the current one and the next few, whose holidays are only suggestions until saved. */
const YEARS_AHEAD = 3

const KIND_TONE = {off: 'danger', makeup: 'success', note: 'neutral'} as const

type Row = Omit<Holiday, 'id'> & {id?: string}

export function CalendarHolidays() {
    const {t, i18n} = useTranslation('calendar')
    const {t: tc} = useTranslation('common')
    const {toast} = useToast()
    const can = usePermission()
    const {ask, confirmProps} = useConfirm()
    const thisYear = new Date().getFullYear()
    const [year, setYear] = useState(thisYear)
    const [saved, setSaved] = useState<Holiday[]>([])
    const [suggested, setSuggested] = useState<HolidaySuggestion[]>([])
    const [loading, setLoading] = useState(true)
    const [editing, setEditing] = useState<Row | null>(null)
    const [date, setDate] = useState<Date | null>(null)
    const [busy, setBusy] = useState(false)
    const dayId = useId(),
        labelId = useId(),
        lunarId = useId(),
        kindId = useId()
    const fail = useCallback(
        (e: unknown) => {
            if (isAbortError(e)) return
            toast({tone: 'danger', title: errorText(e, tc), description: errorDetails(e, tc)})
        },
        [toast, tc],
    )
    const load = useCallback(async () => {
        try {
            const [list, ideas] = await Promise.all([
                listHolidays(year, new AbortController().signal),
                suggestHolidays(year),
            ])
            setSaved(list.items ?? [])
            setSuggested((ideas.items ?? []).filter((x) => !x.exists))
        } catch (e) {
            fail(e)
        } finally {
            setLoading(false)
        }
    }, [year, fail])
    useEffect(() => {
        setLoading(true)
        void load()
    }, [load])

    async function run(action: () => Promise<unknown>) {
        setBusy(true)
        try {
            await action()
            await load()
            return true
        } catch (e) {
            fail(e)
            return false
        } finally {
            setBusy(false)
        }
    }
    function openEditor(row: Row) {
        setEditing(row)
        setDate(fromISODate(row.day))
    }
    async function save(e: FormEvent<HTMLFormElement>) {
        e.preventDefault()
        if (!editing || !date) return
        const f = new FormData(e.currentTarget)
        const body = {
            day: toISODate(date),
            label: String(f.get('label')),
            lunar_label: String(f.get('lunar_label')) || null,
            kind: editing.kind,
        }
        const id = editing.id
        if (await run(() => (id ? updateHoliday(id, body) : createHoliday(body)))) setEditing(null)
    }
    async function addAllSuggested() {
        const ok = await run(async () => {
            for (const {day, label, lunar_label, kind} of suggested)
                await createHoliday({day, label, lunar_label, kind})
        })
        if (ok) toast({tone: 'success', title: t('suggestDone')})
    }

    const rows: Row[] = [...saved, ...suggested].sort((a, b) => a.day.localeCompare(b.day))
    const weekday = (d: string) => fromISODate(d).toLocaleDateString(i18n.language, {weekday: 'long'})
    const isWeekend = (d: string) => [0, 6].includes(fromISODate(d).getDay())

    return (
        <>
            <PageHeader
                title={t('holidays')}
                action={
                    can('calendar.create') && (
                        <Button
                            onClick={() =>
                                openEditor({day: `${year}-01-01`, label: '', lunar_label: null, kind: 'off'})
                            }
                        >
                            <Plus aria-hidden className="h-3.5 w-3.5" />
                            {t('newHoliday')}
                        </Button>
                    )
                }
            />
            <Card>
                <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-4 pt-3">
                    <Tabs value={String(year)} defaultValue={String(year)} onValueChange={(v) => setYear(+v)}>
                        <TabList>
                            {Array.from({length: YEARS_AHEAD + 1}, (_, i) => thisYear + i).map((y) => (
                                <Tab key={y} value={String(y)}>
                                    {y}
                                </Tab>
                            ))}
                        </TabList>
                    </Tabs>
                    {can('calendar.create') && suggested.length > 0 && (
                        <Button
                            size="sm"
                            variant="outline"
                            loading={busy}
                            onClick={() => void addAllSuggested()}
                        >
                            {t('suggestAdd', {count: suggested.length})}
                        </Button>
                    )}
                </div>
                <p className="border-b border-border px-4 py-3 text-xs text-muted-foreground">
                    {t('suggestHint')}
                </p>
                {loading ? (
                    <LoadingRows label={`${tc('loading')}…`} />
                ) : rows.length === 0 ? (
                    <EmptyState message={t('empty')} />
                ) : (
                    <Table>
                        <THead>
                            <Th>{t('day')}</Th>
                            <Th>{t('weekday')}</Th>
                            <Th>{t('label')}</Th>
                            <Th>{t('lunarLabel')}</Th>
                            <Th>{t('kind')}</Th>
                            <Th>{t('state')}</Th>
                            <ActionsTh />
                        </THead>
                        <tbody>
                            {rows.map((x) => (
                                <Tr key={x.id ?? `s:${x.day}`}>
                                    <Td className="whitespace-nowrap font-medium text-foreground">
                                        {formatDMY(x.day)}
                                    </Td>
                                    <Td className="whitespace-nowrap text-muted-foreground">
                                        <span className="capitalize">{weekday(x.day)}</span>
                                        {isWeekend(x.day) && x.kind === 'off' && (
                                            <Badge tone="warning" size="sm" className="ml-2">
                                                {t('weekend')}
                                            </Badge>
                                        )}
                                    </Td>
                                    <Td>{x.label}</Td>
                                    <Td className="text-muted-foreground">{x.lunar_label ?? '—'}</Td>
                                    <Td>
                                        <Badge tone={KIND_TONE[x.kind]}>{t(`kind_${x.kind}`)}</Badge>
                                    </Td>
                                    <Td>
                                        <Badge tone={x.id ? 'success' : 'neutral'} variant="dot">
                                            {x.id ? t('saved') : t('suggested')}
                                        </Badge>
                                    </Td>
                                    <Td className="text-right">
                                        <div className="flex items-center justify-end gap-1">
                                            {x.id ? (
                                                <>
                                                    {can('calendar.update') && (
                                                        <Button
                                                            size="icon-sm"
                                                            variant="ghost"
                                                            aria-label={t('edit')}
                                                            title={t('edit')}
                                                            onClick={() => openEditor(x)}
                                                        >
                                                            <Pencil aria-hidden className="h-4 w-4" />
                                                        </Button>
                                                    )}
                                                    {can('calendar.delete') && (
                                                        <Button
                                                            size="icon-sm"
                                                            variant="ghost"
                                                            className="hover:text-danger"
                                                            aria-label={t('delete')}
                                                            title={t('delete')}
                                                            onClick={() => {
                                                                const id = x.id!
                                                                ask({
                                                                    title: t('confirmDelete'),
                                                                    description: `${formatDMY(x.day)} — ${x.label}`,
                                                                    confirmLabel: t('delete'),
                                                                    danger: true,
                                                                    run: () => run(() => deleteHoliday(id)),
                                                                })
                                                            }}
                                                        >
                                                            <Trash2 aria-hidden className="h-4 w-4" />
                                                        </Button>
                                                    )}
                                                </>
                                            ) : (
                                                can('calendar.create') && (
                                                    <Button
                                                        size="sm"
                                                        variant="soft"
                                                        onClick={() => openEditor(x)}
                                                    >
                                                        <Plus aria-hidden className="h-3.5 w-3.5" />
                                                        {t('add')}
                                                    </Button>
                                                )
                                            )}
                                        </div>
                                    </Td>
                                </Tr>
                            ))}
                        </tbody>
                    </Table>
                )}
            </Card>
            <Modal
                open={editing !== null}
                onClose={() => setEditing(null)}
                title={editing?.id ? t('editHoliday') : t('newHoliday')}
                footer={
                    <>
                        <Button variant="outline" disabled={busy} onClick={() => setEditing(null)}>
                            {t('cancel')}
                        </Button>
                        <Button type="submit" form="holiday-form" loading={busy} disabled={!date}>
                            {t('save')}
                        </Button>
                    </>
                }
            >
                {editing && (
                    <form
                        key={editing.id ?? editing.day}
                        id="holiday-form"
                        aria-label={editing.id ? t('editHoliday') : t('newHoliday')}
                        onSubmit={(e) => void save(e)}
                        className="space-y-4"
                    >
                        <Field label={t('day')} htmlFor={dayId} required>
                            <DatePicker id={dayId} value={date} onChange={setDate} dateFormat="dd/MM/yyyy" />
                        </Field>
                        <Field label={t('label')} htmlFor={labelId} required>
                            <Input id={labelId} name="label" required defaultValue={editing.label} />
                        </Field>
                        <Field label={t('lunarLabel')} htmlFor={lunarId}>
                            <Input id={lunarId} name="lunar_label" defaultValue={editing.lunar_label ?? ''} />
                        </Field>
                        <Field label={t('kind')} htmlFor={kindId} hint={t(`kindHint_${editing.kind}`)}>
                            <Select
                                id={kindId}
                                value={editing.kind}
                                onChange={(v) => setEditing({...editing, kind: v as HolidayKind})}
                                options={(['off', 'makeup', 'note'] as const).map((k) => ({
                                    value: k,
                                    label: t(`kind_${k}`),
                                }))}
                            />
                        </Field>
                    </form>
                )}
            </Modal>
            <ConfirmModal {...confirmProps} />
        </>
    )
}
