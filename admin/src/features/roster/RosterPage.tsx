import {useCallback, useEffect, useId, useRef, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {ArrowLeftRight, CalendarHeart, ClipboardPaste, Trash2, TriangleAlert, Upload} from 'lucide-react'
import {errorDetails, errorText, isAbortError} from '@/lib/api'
import {
    Alert,
    Badge,
    Button,
    Card,
    CardHeader,
    Field,
    Input,
    Modal,
    Select,
    Tab,
    TabList,
    Tabs,
    Textarea,
    Tooltip,
    useToast,
} from '@/components/ui'
import {EmptyState, THead, Table, Td, Th, Tr} from '@/components/DataTable'
import {LoadingRows} from '@/components/ApiErrorAlert'
import {ConfirmModal} from '@/components/ConfirmModal'
import {useConfirm} from '@/components/useConfirm'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {useAuth} from '@/features/identity/useAuth'
import {listEmployees, type Employee} from '@/features/staff/api'
import {listHolidays, monthAction, setNormDays} from '@/features/calendar/api'
import {
    addOffDay,
    clearAssignment,
    getRosterMonth,
    importSchedule,
    importScheduleText,
    listImportSheets,
    listSwaps,
    removeOffDay,
    resetMonth,
    requestSwap,
    decideSwap,
    setAssignment,
    validateRoster,
    type ImportResult,
    type RosterMonth,
    type Swap,
    type Validation,
} from './api'
import {totals} from './totals'
import {parseTsv, shiftColumns, toTsv} from './tsv'
import {formatDMY} from '@/lib/dates'

/** Duty shifts are bold in one fixed orange (`--shift-duty`, not theme-dependent) to stand out from HC and days off. */
const shiftText = (code?: string) =>
    code === 'C11' || code === 'C22' || code === 'C33' ? 'font-semibold text-shift-duty' : ''
const iso = (y: number, m: number, d: number) =>
    `${y}-${String(m).padStart(2, '0')}-${String(d).padStart(2, '0')}`
const yearOptions = (current: number) =>
    Array.from({length: 7}, (_, i) => current - 3 + i).map((y) => ({value: String(y), label: String(y)}))
const SWAP_TONE: Record<string, 'warning' | 'success' | 'danger' | 'neutral'> = {
    pending: 'warning',
    approved: 'success',
    rejected: 'danger',
    cancelled: 'neutral',
}
const STATUS_TONE = {draft: 'neutral', published: 'success', locked: 'info'} as const
/** Toolbar row without the list Toolbar's min-width on every child, so buttons keep their natural size. */
const toolbar = 'flex flex-wrap items-end gap-3 border-b border-border p-4'

export function RosterPage() {
    const {t} = useTranslation('roster')
    const {t: tc} = useTranslation('common')
    const {t: tcal} = useTranslation('calendar')
    const {toast} = useToast()
    const {ask, confirmProps} = useConfirm()
    const weekdays = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat']
    const can = usePermission()
    const {user} = useAuth()
    const thisYear = new Date().getFullYear()
    const [year, setYear] = useState(thisYear)
    const [month, setMonth] = useState(() => new Date().getMonth() + 1)
    const [data, setData] = useState<RosterMonth>()
    const [validation, setValidation] = useState<Validation>()
    // Every employee, active or not; `people` below picks the rows of the selected month.
    const [staff, setStaff] = useState<Employee[]>([])
    const [holidayDays, setHolidayDays] = useState(new Set<string>())
    const [makeupDays, setMakeupDays] = useState(new Set<string>())
    // Calendar entries by date (holiday, substitute day off, makeup day) for the column header tooltip.
    const [dayNotes, setDayNotes] = useState(new Map<string, {label: string; kind: string}>())
    const [swaps, setSwaps] = useState<Swap[]>([])
    const [swapStatus, setSwapStatus] = useState('')
    const [requestFor, setRequestFor] = useState<{
        assignmentId: string
        date: string
        employeeId: string
    } | null>(null)
    const [toEmployee, setToEmployee] = useState('')
    const [reason, setReason] = useState('')
    const [sending, setSending] = useState(false)
    const fileRef = useRef<HTMLInputElement>(null)
    const [importing, setImporting] = useState(false)
    const [sheetPick, setSheetPick] = useState<{file: File; sheets: string[]; sheet: string} | null>(null)
    const [pasteOpen, setPasteOpen] = useState(false)
    const [pasted, setPasted] = useState('')
    const [norm, setNorm] = useState(0)
    const [imported, setImported] = useState<ImportResult>()
    const ids = {sheet: useId(), norm: useId(), recipient: useId(), reason: useId()}
    // Errors surface as toasts; aborted requests (effect cleanup) are not errors.
    const fail = useCallback(
        (e: unknown) => {
            if (isAbortError(e)) return
            toast({tone: 'danger', title: errorText(e, tc), description: errorDetails(e, tc)})
        },
        [toast, tc],
    )
    const editable = can('roster.update') && data?.status === 'draft'
    const load = useCallback(async () => {
        try {
            const [m, v, h, swapsResult] = await Promise.all([
                getRosterMonth(year, month),
                validateRoster(year, month),
                listHolidays(year, new AbortController().signal),
                listSwaps(year, month, swapStatus),
            ])
            setData(m)
            setNorm(m.norm_days)
            setValidation(v)
            setSwaps(swapsResult.items ?? [])
            const days = (kind: string) =>
                new Set((h.items ?? []).filter((x) => x.kind === kind).map((x) => x.day.slice(0, 10)))
            setHolidayDays(days('off'))
            setMakeupDays(days('makeup'))
            setDayNotes(
                new Map((h.items ?? []).map((x) => [x.day.slice(0, 10), {label: x.label, kind: x.kind}])),
            )
        } catch (e) {
            fail(e)
        }
    }, [year, month, swapStatus, fail])
    useEffect(() => {
        setData(undefined)
        void load()
    }, [load])
    useEffect(() => {
        const controller = new AbortController()
        void listEmployees({q: '', active: '', page: 1}, controller.signal)
            .then(async (first) => {
                let all = first.items ?? []
                for (let p = 2; p <= first.pagination.total_pages; p++)
                    all = all.concat(
                        (await listEmployees({q: '', active: '', page: p}, controller.signal)).items ?? [],
                    )
                setStaff(all)
            })
            .catch(fail)
        return () => controller.abort()
    }, [fail])
    async function refresh(action: () => Promise<unknown>) {
        try {
            await action()
            await load()
            return true
        } catch (e) {
            fail(e)
            return false
        }
    }
    async function runImport(send: () => Promise<ImportResult>) {
        setImporting(true)
        setImported(undefined)
        try {
            setImported(await send())
            await load()
            return true
        } catch (e) {
            fail(e)
            return false
        } finally {
            setImporting(false)
        }
    }
    function askImport(run: () => Promise<unknown>) {
        ask({title: t('importConfirm'), description: t('importHint'), confirmLabel: t('importAction'), run})
    }
    // A workbook with several sheets asks which one to read; a single sheet goes straight to the confirm.
    async function onFile(file?: File) {
        if (fileRef.current) fileRef.current.value = ''
        if (!file) return
        try {
            const {sheets, suggested} = await listImportSheets(year, month, file)
            if (sheets.length > 1) setSheetPick({file, sheets, sheet: suggested || sheets[0]})
            else askImport(() => runImport(() => importSchedule(year, month, file, sheets[0])))
        } catch (e) {
            fail(e)
        }
    }
    async function importPickedSheet() {
        if (!sheetPick) return
        const {file, sheet} = sheetPick
        if (await runImport(() => importSchedule(year, month, file, sheet))) setSheetPick(null)
    }
    function onPaste() {
        if (!pasted.trim()) return
        askImport(async () => {
            if (await runImport(() => importScheduleText(year, month, pasted))) {
                setPasteOpen(false)
                setPasted('')
            }
        })
    }
    async function sendSwap() {
        if (!requestFor || !toEmployee || !reason.trim()) return
        setSending(true)
        if (await refresh(() => requestSwap(requestFor.assignmentId, toEmployee, reason))) setRequestFor(null)
        setSending(false)
    }
    // Saturday is tinted orange; Sunday and days off red; a worked (makeup) weekend day is not tinted.
    const dayTone = (dow: number, date: string) =>
        makeupDays.has(date)
            ? ''
            : dow === 0 || holidayDays.has(date)
              ? 'bg-danger/10'
              : dow === 6
                ? 'bg-warning/10'
                : ''
    const days = Array.from({length: new Date(year, month, 0).getDate()}, (_, i) => i + 1)
    const byCell = new Map(
        (data?.assignments ?? []).map((a) => [`${a.employee_id}:${a.date.slice(0, 10)}`, a]),
    )
    const offCell = new Map((data?.off_days ?? []).map((o) => [`${o.employee_id}:${o.date.slice(0, 10)}`, o]))
    // Employees whose total work days differ from the month's norm (WARN_NORM_DAYS), keyed by id.
    const shortOf = new Map(
        (validation?.warnings ?? [])
            .filter((w) => w.code === 'WARN_NORM_DAYS')
            .map((w) => [w.employee_id, w.message]),
    )
    // Cells with a day-level warning (HC right after C33), shown with an amber ring.
    const hcAfterNight = new Set(
        (validation?.warnings ?? [])
            .filter((w) => w.code === 'WARN_HC_AFTER_C33')
            .map((w) => `${w.employee_id}:${w.date.slice(0, 10)}`),
    )
    const bad = new Set((validation?.violations ?? []).map((v) => `${v.employee_id}:${v.date.slice(0, 10)}`))
    // Rows: whoever has data in the month (leavers stay in old months). Active employees are added to an
    // empty month, or to a draft of the current or a future month, so new hires never join old data.
    const now = new Date()
    const current = year > now.getFullYear() || (year === now.getFullYear() && month >= now.getMonth() + 1)
    const withData = new Set([
        ...(data?.assignments ?? []).map((a) => a.employee_id),
        ...(data?.off_days ?? []).map((o) => o.employee_id),
    ])
    // A month with no data yet (not saved, not imported) shows every active employee.
    const people = staff.filter(
        (p) =>
            withData.has(p.id) ||
            (p.active && (withData.size === 0 || (data?.status === 'draft' && current))),
    )
    const nameOf = (id: string) => staff.find((p) => p.id === id)?.short_name ?? (id || '—')
    const issues = [
        ...(validation?.violations ?? []).map((v) => ({...v, error: true})),
        ...(validation?.warnings ?? []).map((v) => ({...v, error: false})),
    ]
    const status = data?.status
    // Paste preview: the pasted text as a grid, with the CA I/II/III columns highlighted.
    const pastedRows = parseTsv(pasted)
    const pastedCols = shiftColumns(pastedRows)
    const pastedWidth = Math.max(0, ...pastedRows.map((r) => r.length))
    // Same reading as the server: the last rows (one per day) are the days, under the header if there is one.
    const shiftCols = pastedCols?.cols ?? [0, 1, 2]
    const firstDayRow = Math.max(pastedCols ? pastedCols.header + 1 : 0, pastedRows.length - days.length)
    const staffNames = new Map(
        staff.filter((p) => p.active).map((p) => [p.short_name.toLowerCase(), p.short_name]),
    )
    const unknownName = (r: number, c: number) =>
        r >= firstDayRow &&
        shiftCols.includes(c) &&
        (pastedRows[r][c] ?? '').trim() !== '' &&
        !staffNames.has((pastedRows[r][c] ?? '').trim().toLowerCase())
    const unknownCount = pastedRows.reduce(
        (n, row, r) => n + row.filter((_, c) => unknownName(r, c)).length,
        0,
    )
    function fixPastedCell(r: number, c: number, value: string) {
        const next = pastedRows.map((row) => [...row])
        next[r][c] = value
        setPasted(toTsv(next))
    }

    return (
        <>
            <PageHeader
                title={t('title')}
                action={
                    status && (
                        <div className="flex items-center gap-2">
                            <Badge tone={STATUS_TONE[status]} variant="dot">
                                {t(status)}
                            </Badge>
                            {can('calendar.publish') && status === 'draft' && (
                                <Button
                                    onClick={() =>
                                        ask({
                                            title: t('confirmPublish'),
                                            confirmLabel: t('publish'),
                                            run: () => refresh(() => monthAction(year, month, 'publish')),
                                        })
                                    }
                                >
                                    {t('publish')}
                                </Button>
                            )}
                            {can('calendar.publish') && status === 'published' && (
                                <>
                                    <Button
                                        variant="outline"
                                        onClick={() => void refresh(() => monthAction(year, month, 'reopen'))}
                                    >
                                        {t('reopen')}
                                    </Button>
                                    <Button
                                        variant="danger"
                                        onClick={() =>
                                            ask({
                                                title: t('confirmLock'),
                                                confirmLabel: t('lock'),
                                                danger: true,
                                                run: () => refresh(() => monthAction(year, month, 'lock')),
                                            })
                                        }
                                    >
                                        {t('lock')}
                                    </Button>
                                </>
                            )}
                        </div>
                    )
                }
            />
            <div className="space-y-6">
                <Card>
                    <CardHeader
                        title={t('panelMonth')}
                        subtitle={t('panelMonthHint')}
                        action={
                            <Select
                                aria-label={t('year')}
                                className="w-28"
                                value={String(year)}
                                options={yearOptions(thisYear)}
                                onChange={(v) => setYear(+v)}
                            />
                        }
                    />
                    <div className="overflow-x-auto border-b border-border px-4 pt-3">
                        <Tabs
                            value={String(month)}
                            defaultValue={String(month)}
                            onValueChange={(v) => setMonth(+v)}
                        >
                            <TabList>
                                {Array.from({length: 12}, (_, i) => (
                                    <Tab key={i + 1} value={String(i + 1)}>
                                        {t('monthTab', {n: i + 1})}
                                    </Tab>
                                ))}
                            </TabList>
                        </Tabs>
                    </div>
                    <div className={toolbar}>
                        {data &&
                            (can('calendar.update') && data.status === 'draft' ? (
                                <>
                                    <Field label={t('editNorm')} htmlFor={ids.norm} className="w-28">
                                        <Input
                                            id={ids.norm}
                                            type="number"
                                            min="0"
                                            value={norm}
                                            onChange={(e) => setNorm(+e.target.value)}
                                        />
                                    </Field>
                                    <Button
                                        variant="outline"
                                        disabled={norm === data.norm_days}
                                        onClick={() => void refresh(() => setNormDays(year, month, norm))}
                                    >
                                        {t('save')}
                                    </Button>
                                    <Button
                                        variant="ghost"
                                        onClick={() =>
                                            void refresh(() => monthAction(year, month, 'recompute'))
                                        }
                                    >
                                        {t('recompute')}
                                    </Button>
                                </>
                            ) : (
                                <p className="pb-2.5 text-sm text-muted-foreground">
                                    {t('normDays', {count: data.norm_days})}
                                </p>
                            ))}
                        {editable && (
                            <div className="ml-auto flex flex-wrap items-center gap-3">
                                <input
                                    ref={fileRef}
                                    type="file"
                                    accept=".xlsx"
                                    className="sr-only"
                                    aria-label={t('importSchedule')}
                                    onChange={(e) => void onFile(e.target.files?.[0])}
                                />
                                <Button
                                    variant="outline"
                                    loading={importing}
                                    title={t('importHint')}
                                    onClick={() => fileRef.current?.click()}
                                >
                                    <Upload aria-hidden className="h-4 w-4" />
                                    {importing ? t('importing') : t('importSchedule')}
                                </Button>
                                <Button
                                    variant="outline"
                                    title={t('importHint')}
                                    onClick={() => setPasteOpen(true)}
                                >
                                    <ClipboardPaste aria-hidden className="h-4 w-4" />
                                    {t('pasteSchedule')}
                                </Button>
                                <Button
                                    variant="ghost"
                                    className="text-danger hover:bg-danger/10"
                                    disabled={!data?.assignments?.length}
                                    onClick={() =>
                                        ask({
                                            title: t('resetConfirm', {month, year}),
                                            description: t('resetHint'),
                                            confirmLabel: t('reset'),
                                            danger: true,
                                            run: async () => {
                                                if (await refresh(() => resetMonth(year, month)))
                                                    setImported(undefined)
                                            },
                                        })
                                    }
                                >
                                    <Trash2 aria-hidden className="h-4 w-4" />
                                    {t('reset')}
                                </Button>
                            </div>
                        )}
                    </div>
                    {imported && (
                        <div className="border-b border-border p-4">
                            <Alert
                                tone={imported.shortages.length ? 'warning' : 'success'}
                                title={
                                    t('importDone', {shifts: imported.shifts, hc: imported.hc}) +
                                    (imported.sheet ? ` ${t('importSheet', {sheet: imported.sheet})}` : '')
                                }
                            >
                                {imported.shortages.map((x) => (
                                    <p key={x.employee}>{t('importShort', x)}</p>
                                ))}
                            </Alert>
                        </div>
                    )}
                    {!data ? (
                        <LoadingRows label={`${tc('loading')}…`} rows={6} />
                    ) : (
                        <div className="overflow-auto">
                            <table className="min-w-max border-collapse text-sm">
                                <thead>
                                    <tr className="text-xs uppercase tracking-wider text-muted-foreground">
                                        <th className="sticky left-0 z-10 bg-surface px-4 py-3 text-left font-semibold">
                                            {t('employee')}
                                        </th>
                                        {days.map((d) => {
                                            const date = iso(year, month, d)
                                            const dow = new Date(year, month - 1, d).getDay()
                                            return (
                                                <th
                                                    key={d}
                                                    className={`min-w-16 border border-border px-3 py-2 font-semibold ${dayTone(dow, date)}`}
                                                >
                                                    <span className="text-sm text-foreground">{d}</span>
                                                    <br />
                                                    <span className="inline-flex items-center gap-1 font-normal normal-case tracking-normal">
                                                        {t(weekdays[dow])}
                                                        {dayNotes.has(date) && (
                                                            <Tooltip
                                                                side="bottom"
                                                                label={`${dayNotes.get(date)!.label} · ${tcal(`kind_${dayNotes.get(date)!.kind}`)}`}
                                                            >
                                                                <button
                                                                    type="button"
                                                                    aria-label={dayNotes.get(date)!.label}
                                                                    className="rounded focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                                                                >
                                                                    <CalendarHeart
                                                                        aria-hidden
                                                                        className={`h-3.5 w-3.5 ${dayNotes.get(date)!.kind === 'off' ? 'text-danger' : dayNotes.get(date)!.kind === 'makeup' ? 'text-success' : 'text-muted-foreground'}`}
                                                                    />
                                                                </button>
                                                            </Tooltip>
                                                        )}
                                                    </span>
                                                </th>
                                            )
                                        })}
                                        <th className="sticky right-32 z-10 w-16 min-w-16 border-l border-border bg-surface px-2 py-3 font-semibold">
                                            {t('shifts')}
                                        </th>
                                        <th className="sticky right-16 z-10 w-16 min-w-16 bg-surface px-2 py-3 font-semibold">
                                            {t('nights')}
                                        </th>
                                        <th className="sticky right-0 z-10 w-16 min-w-16 bg-surface px-2 py-3 font-semibold">
                                            {t('work')}
                                        </th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {people.map((person) => (
                                        <tr key={person.id} className="border-b border-border">
                                            <th className="sticky left-0 z-10 bg-surface px-4 py-2 text-left font-medium text-foreground">
                                                <span className="flex items-center justify-between gap-2">
                                                    <span
                                                        className={
                                                            person.active ? '' : 'text-muted-foreground'
                                                        }
                                                    >
                                                        {person.short_name}
                                                        {!person.active && (
                                                            <Badge size="sm" className="ml-2">
                                                                {t('inactive')}
                                                            </Badge>
                                                        )}
                                                    </span>
                                                    {shortOf.has(person.id) && (
                                                        <span title={shortOf.get(person.id)}>
                                                            <TriangleAlert
                                                                aria-label={shortOf.get(person.id)}
                                                                role="img"
                                                                className="h-4 w-4 text-warning"
                                                            />
                                                        </span>
                                                    )}
                                                </span>
                                            </th>
                                            {days.map((d) => {
                                                const date = iso(year, month, d)
                                                const key = `${person.id}:${date}`
                                                const assignment = byCell.get(key)
                                                const off = offCell.get(key)
                                                return (
                                                    <td
                                                        key={date}
                                                        className={`border border-border px-3 py-1 text-center ${dayTone(new Date(year, month - 1, d).getDay(), date)} ${bad.has(key) ? 'ring-2 ring-inset ring-danger' : hcAfterNight.has(key) ? 'ring-2 ring-inset ring-warning' : ''}`}
                                                        title={
                                                            bad.has(key)
                                                                ? (validation?.violations ?? [])
                                                                      .filter(
                                                                          (v) =>
                                                                              v.employee_id === person.id &&
                                                                              v.date.startsWith(date),
                                                                      )
                                                                      .map((v) => v.message)
                                                                      .join('; ')
                                                                : hcAfterNight.has(key)
                                                                  ? t('WARN_HC_AFTER_C33')
                                                                  : undefined
                                                        }
                                                    >
                                                        {editable ? (
                                                            // Native select on purpose: a month grid has hundreds of cells.
                                                            <select
                                                                aria-label={`${person.short_name} ${date}`}
                                                                className={`w-14 cursor-pointer rounded-md bg-transparent py-1 text-center hover:bg-surface-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${shiftText(assignment?.shift_code) || 'text-foreground'}`}
                                                                value={
                                                                    assignment?.shift_code ??
                                                                    (off ? 'off' : '')
                                                                }
                                                                onChange={(e) => {
                                                                    const value = e.target.value
                                                                    if (value === 'off')
                                                                        void refresh(() =>
                                                                            addOffDay({
                                                                                employee_id: person.id,
                                                                                date,
                                                                                kind: 'leave',
                                                                                note: '',
                                                                            }),
                                                                        )
                                                                    else if (value === '')
                                                                        void refresh(() =>
                                                                            assignment
                                                                                ? clearAssignment(
                                                                                      date,
                                                                                      person.id,
                                                                                  )
                                                                                : removeOffDay(
                                                                                      date,
                                                                                      person.id,
                                                                                  ),
                                                                        )
                                                                    else
                                                                        void refresh(() =>
                                                                            setAssignment(
                                                                                date,
                                                                                person.id,
                                                                                value,
                                                                            ),
                                                                        )
                                                                }}
                                                            >
                                                                <option
                                                                    value=""
                                                                    className="font-normal text-foreground"
                                                                >
                                                                    —
                                                                </option>
                                                                {(data.shift_types ?? []).map((s) => (
                                                                    <option
                                                                        key={s.code}
                                                                        value={s.code}
                                                                        className={
                                                                            shiftText(s.code) ||
                                                                            'text-foreground'
                                                                        }
                                                                    >
                                                                        {s.code}
                                                                    </option>
                                                                ))}
                                                                {!assignment && (
                                                                    <option
                                                                        value="off"
                                                                        className="font-normal text-foreground"
                                                                    >
                                                                        {t('off')}
                                                                    </option>
                                                                )}
                                                            </select>
                                                        ) : (
                                                            <span className="inline-flex items-center gap-1">
                                                                <span
                                                                    className={shiftText(
                                                                        assignment?.shift_code,
                                                                    )}
                                                                >
                                                                    {assignment?.shift_code ??
                                                                        (off ? t('off') : '—')}
                                                                </span>
                                                                {assignment &&
                                                                    data.status === 'published' &&
                                                                    can('roster.swap') && (
                                                                        <Button
                                                                            size="xs"
                                                                            variant="ghost"
                                                                            className="h-6 w-6 px-0"
                                                                            aria-label={t('requestSwap')}
                                                                            title={t('requestSwap')}
                                                                            onClick={() => {
                                                                                setRequestFor({
                                                                                    assignmentId:
                                                                                        assignment.id,
                                                                                    date,
                                                                                    employeeId: person.id,
                                                                                })
                                                                                setToEmployee('')
                                                                                setReason('')
                                                                            }}
                                                                        >
                                                                            <ArrowLeftRight
                                                                                aria-hidden
                                                                                className="h-3.5 w-3.5"
                                                                            />
                                                                        </Button>
                                                                    )}
                                                            </span>
                                                        )}
                                                    </td>
                                                )
                                            })}
                                            {(() => {
                                                const x = totals(
                                                    data.assignments ?? [],
                                                    person.id,
                                                    data.off_days ?? [],
                                                )
                                                return (
                                                    <>
                                                        <td className="sticky right-32 z-10 w-16 min-w-16 border-l border-border bg-surface p-2 text-center tabular-nums">
                                                            {x.shifts}
                                                        </td>
                                                        <td className="sticky right-16 z-10 w-16 min-w-16 bg-surface p-2 text-center tabular-nums">
                                                            {x.nights}
                                                        </td>
                                                        <td className="sticky right-0 z-10 w-16 min-w-16 bg-surface p-2 text-center tabular-nums">
                                                            {shortOf.has(person.id) ? (
                                                                <span className="rounded-md bg-warning/10 px-2 py-0.5 font-semibold text-warning">
                                                                    {x.work}
                                                                </span>
                                                            ) : (
                                                                x.work
                                                            )}
                                                        </td>
                                                    </>
                                                )
                                            })()}
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    )}
                </Card>

                <Card>
                    <CardHeader
                        title={t('requests')}
                        subtitle={t('requestsHint')}
                        action={
                            <Select
                                aria-label={t('filterStatus')}
                                className="w-44"
                                value={swapStatus}
                                onChange={setSwapStatus}
                                options={[
                                    {value: '', label: t('all')},
                                    ...['pending', 'approved', 'rejected', 'cancelled'].map((x) => ({
                                        value: x,
                                        label: t(x),
                                    })),
                                ]}
                            />
                        }
                    />
                    {swaps.length === 0 ? (
                        <EmptyState message={t('noSwaps')} />
                    ) : (
                        <Table>
                            <THead>
                                <Th>{t('swapDate')}</Th>
                                <Th>{t('swapShift')}</Th>
                                <Th>{t('swapFrom')}</Th>
                                <Th>{t('swapTo')}</Th>
                                <Th>{t('reason')}</Th>
                                <Th>{t('filterStatus')}</Th>
                                <Th className="w-px whitespace-nowrap text-right">{tc('actions')}</Th>
                            </THead>
                            <tbody>
                                {swaps.map((s) => (
                                    <Tr key={s.id}>
                                        <Td className="whitespace-nowrap">
                                            {s.work_date ? formatDMY(s.work_date) : '—'}
                                        </Td>
                                        <Td>{s.shift_code || '—'}</Td>
                                        <Td>{nameOf(s.from_employee_id)}</Td>
                                        <Td>{nameOf(s.to_employee_id)}</Td>
                                        <Td className="text-muted-foreground">{s.reason}</Td>
                                        <Td>
                                            <Badge tone={SWAP_TONE[s.status] ?? 'neutral'} variant="dot">
                                                {t(s.status)}
                                            </Badge>
                                        </Td>
                                        <Td className="text-right">
                                            <div className="flex items-center justify-end gap-2">
                                                {s.status === 'pending' && can('roster.approve') && (
                                                    <>
                                                        <Button
                                                            size="sm"
                                                            variant="outline"
                                                            onClick={() =>
                                                                void refresh(() =>
                                                                    decideSwap(s.id, 'approve'),
                                                                )
                                                            }
                                                        >
                                                            {t('approve')}
                                                        </Button>
                                                        <Button
                                                            size="sm"
                                                            variant="soft"
                                                            tone="danger"
                                                            onClick={() =>
                                                                void refresh(() => decideSwap(s.id, 'reject'))
                                                            }
                                                        >
                                                            {t('reject')}
                                                        </Button>
                                                    </>
                                                )}
                                                {s.status === 'pending' &&
                                                    can('roster.swap') &&
                                                    s.requested_by === user?.id && (
                                                        <Button
                                                            size="sm"
                                                            variant="ghost"
                                                            onClick={() =>
                                                                void refresh(() => decideSwap(s.id, 'cancel'))
                                                            }
                                                        >
                                                            {t('cancel')}
                                                        </Button>
                                                    )}
                                            </div>
                                        </Td>
                                    </Tr>
                                ))}
                            </tbody>
                        </Table>
                    )}
                </Card>

                <Card>
                    <CardHeader title={t('issues')} subtitle={t('issuesHint')} />
                    {issues.length === 0 ? (
                        <EmptyState message={t('noIssues')} />
                    ) : (
                        <Table>
                            <THead>
                                <Th>{t('severity')}</Th>
                                <Th>{t('rule')}</Th>
                                <Th>{t('swapDate')}</Th>
                                <Th>{t('employee')}</Th>
                                <Th>{t('detail')}</Th>
                            </THead>
                            <tbody>
                                {issues.map((v, i) => (
                                    <Tr key={`${v.code}-${v.date}-${v.employee_id}-${i}`}>
                                        <Td>
                                            <Badge tone={v.error ? 'danger' : 'warning'}>
                                                {v.error ? t('severityError') : t('severityWarning')}
                                            </Badge>
                                        </Td>
                                        <Td className="font-medium text-foreground">
                                            {t(v.code, {defaultValue: v.code})}
                                        </Td>
                                        <Td className="whitespace-nowrap">{formatDMY(v.date)}</Td>
                                        <Td>{v.employee_id ? nameOf(v.employee_id) : '—'}</Td>
                                        <Td className="text-muted-foreground">{v.message}</Td>
                                    </Tr>
                                ))}
                            </tbody>
                        </Table>
                    )}
                </Card>
            </div>

            <Modal
                open={pasteOpen}
                onClose={() => setPasteOpen(false)}
                title={t('pasteTitle')}
                description={t('pasteHint')}
                size="lg"
                footer={
                    <>
                        <Button variant="outline" onClick={() => setPasteOpen(false)}>
                            {t('cancel')}
                        </Button>
                        <Button
                            loading={importing}
                            disabled={!pasted.trim() || unknownCount > 0}
                            onClick={onPaste}
                        >
                            {t('pasteSubmit')}
                        </Button>
                    </>
                }
            >
                {pastedRows.length === 0 ? (
                    <Textarea
                        aria-label={t('pasteSchedule')}
                        rows={8}
                        placeholder={t('pastePlaceholder')}
                        value={pasted}
                        onChange={(e) => setPasted(e.target.value)}
                    />
                ) : (
                    <div className="space-y-3">
                        <div className="flex flex-wrap items-center justify-between gap-2">
                            <div className="flex flex-wrap items-center gap-2">
                                <Badge tone={pastedCols ? 'success' : 'warning'}>
                                    {pastedCols
                                        ? t('pasteDetected', {rows: pastedRows.length - firstDayRow})
                                        : t('pasteNoHeader')}
                                </Badge>
                                {unknownCount > 0 && (
                                    <Badge tone="danger">{t('pasteUnknown', {count: unknownCount})}</Badge>
                                )}
                            </div>
                            <Button size="sm" variant="ghost" onClick={() => setPasted('')}>
                                {t('pasteClear')}
                            </Button>
                        </div>
                        <div className="max-h-80 overflow-auto rounded-lg border border-border">
                            <table className="w-full border-collapse text-xs">
                                <tbody>
                                    {pastedRows.map((row, r) => (
                                        <tr
                                            key={r}
                                            className={
                                                r < firstDayRow
                                                    ? 'bg-surface-muted font-semibold text-foreground'
                                                    : 'border-t border-border'
                                            }
                                        >
                                            <td className="w-8 px-2 py-1 text-right text-muted-foreground tabular-nums">
                                                {r + 1}
                                            </td>
                                            {Array.from({length: pastedWidth}, (_, c) => (
                                                <td
                                                    key={c}
                                                    className={`whitespace-pre-line px-2 py-1 ${unknownName(r, c) ? 'bg-danger/10' : shiftCols.includes(c) && pastedCols ? 'bg-primary/10 text-foreground' : 'text-muted-foreground'}`}
                                                >
                                                    {unknownName(r, c) ? (
                                                        // A misspelt name is fixed in place by picking the employee.
                                                        <Select
                                                            size="sm"
                                                            invalid
                                                            className="min-w-36"
                                                            aria-label={t('pasteFix', {name: row[c]})}
                                                            placeholder={row[c]}
                                                            options={[...staffNames.values()].map((n) => ({
                                                                value: n,
                                                                label: n,
                                                            }))}
                                                            onChange={(v) => fixPastedCell(r, c, v)}
                                                        />
                                                    ) : (
                                                        (row[c] ?? '')
                                                    )}
                                                </td>
                                            ))}
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    </div>
                )}
            </Modal>
            <Modal
                open={requestFor !== null}
                onClose={() => setRequestFor(null)}
                title={t('panelRequest')}
                description={
                    requestFor
                        ? `${nameOf(requestFor.employeeId)} · ${formatDMY(requestFor.date)}`
                        : undefined
                }
                footer={
                    <>
                        <Button variant="outline" disabled={sending} onClick={() => setRequestFor(null)}>
                            {t('cancel')}
                        </Button>
                        <Button
                            type="submit"
                            form="swap-form"
                            loading={sending}
                            disabled={!toEmployee || !reason.trim()}
                        >
                            {t('submit')}
                        </Button>
                    </>
                }
            >
                <form
                    id="swap-form"
                    className="space-y-4"
                    onSubmit={(e) => {
                        e.preventDefault()
                        void sendSwap()
                    }}
                >
                    <Field label={t('recipient')} htmlFor={ids.recipient} required>
                        <Select
                            id={ids.recipient}
                            value={toEmployee}
                            onChange={setToEmployee}
                            placeholder="—"
                            options={staff
                                .filter((p) => p.active && p.id !== requestFor?.employeeId)
                                .map((p) => ({value: p.id, label: p.short_name}))}
                        />
                    </Field>
                    <Field label={t('reason')} htmlFor={ids.reason} required>
                        <Input
                            id={ids.reason}
                            value={reason}
                            onChange={(e) => setReason(e.target.value)}
                            required
                        />
                    </Field>
                </form>
            </Modal>
            <Modal
                open={sheetPick !== null}
                onClose={() => setSheetPick(null)}
                size="sm"
                title={t('sheetTitle')}
                description={sheetPick?.file.name}
                footer={
                    <>
                        <Button variant="outline" disabled={importing} onClick={() => setSheetPick(null)}>
                            {t('cancel')}
                        </Button>
                        <Button loading={importing} onClick={() => void importPickedSheet()}>
                            {t('importAction')}
                        </Button>
                    </>
                }
            >
                {sheetPick && (
                    <div className="space-y-4">
                        <Field label={t('sheet')} htmlFor={ids.sheet} hint={t('sheetHint', {month, year})}>
                            <Select
                                id={ids.sheet}
                                value={sheetPick.sheet}
                                onChange={(sheet) => setSheetPick({...sheetPick, sheet})}
                                options={sheetPick.sheets.map((x) => ({value: x, label: x}))}
                            />
                        </Field>
                        <Alert tone="warning">{t('importHint')}</Alert>
                    </div>
                )}
            </Modal>
            <ConfirmModal {...confirmProps} />
        </>
    )
}
