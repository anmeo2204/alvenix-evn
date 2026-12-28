import {useEffect, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Download} from 'lucide-react'
import {ApiErrorAlert, LoadingRows} from '@/components/ApiErrorAlert'
import {Button, Card, Select, Tab, TabList, Tabs} from '@/components/ui'
import {EmptyState, Table, THead, Th, Tr, Td, Toolbar} from '@/components/DataTable'
import {PageHeader} from '@/layout/PageHeader'
import {usePermission} from '@/features/identity/PermissionGate'
import {exportMonth, monthStats, yearSummary, type EmployeeStats, type YearSummary} from './api'

const yearOptions = (current: number) =>
    Array.from({length: 7}, (_, i) => current - 3 + i).map((y) => ({value: String(y), label: String(y)}))

export function RosterReportPage() {
    const {t} = useTranslation('rosterreport')
    const {t: tr} = useTranslation('roster')
    const {t: tc} = useTranslation('common')
    const can = usePermission()
    const thisYear = new Date().getFullYear()
    const [year, setYear] = useState(thisYear)
    const [month, setMonth] = useState(() => new Date().getMonth() + 1)
    const [mode, setMode] = useState<'month' | 'year'>('month')
    const [monthly, setMonthly] = useState<EmployeeStats[]>([])
    const [annual, setAnnual] = useState<YearSummary>()
    const [loading, setLoading] = useState(true)
    const [exporting, setExporting] = useState(false)
    const [error, setError] = useState<unknown>()
    useEffect(() => {
        const load = async () => {
            setLoading(true)
            setError(undefined)
            try {
                if (mode === 'month') setMonthly((await monthStats(year, month)) ?? [])
                else setAnnual(await yearSummary(year))
            } catch (e) {
                setError(e)
            } finally {
                setLoading(false)
            }
        }
        void load()
    }, [mode, year, month])
    const download = async () => {
        setExporting(true)
        try {
            const bytes = await exportMonth(year, month)
            const url = URL.createObjectURL(new Blob([bytes]))
            const a = document.createElement('a')
            a.href = url
            a.download = `roster-${year}-${String(month).padStart(2, '0')}.xlsx`
            a.click()
            URL.revokeObjectURL(url)
        } catch (e) {
            setError(e)
        } finally {
            setExporting(false)
        }
    }
    const rows = mode === 'month' ? monthly : (annual?.employees ?? [])
    const avg = annual?.employees?.length
        ? annual.employees.reduce((s, e) => s + e.shifts, 0) / annual.employees.length
        : 0
    return (
        <>
            <PageHeader
                title={t('title')}
                action={
                    mode === 'month' &&
                    can('rosterreport.export') && (
                        <Button variant="outline" loading={exporting} onClick={() => void download()}>
                            <Download aria-hidden className="h-3.5 w-3.5" />
                            {t('export')}
                        </Button>
                    )
                }
            />
            <Card>
                <div className="border-b border-border px-4 pt-3">
                    <Tabs
                        value={mode}
                        defaultValue={mode}
                        onValueChange={(v) => setMode(v as 'month' | 'year')}
                    >
                        <TabList>
                            <Tab value="month">{t('monthStats')}</Tab>
                            <Tab value="year">{t('yearSummary')}</Tab>
                        </TabList>
                    </Tabs>
                </div>
                <Toolbar>
                    <Select
                        aria-label={t('year')}
                        value={String(year)}
                        options={yearOptions(thisYear)}
                        onChange={(v) => setYear(+v)}
                    />
                    {mode === 'month' && (
                        <Select
                            aria-label={t('month')}
                            value={String(month)}
                            options={Array.from({length: 12}, (_, i) => ({
                                value: String(i + 1),
                                label: tr('monthTab', {n: i + 1}),
                            }))}
                            onChange={(v) => setMonth(+v)}
                        />
                    )}
                </Toolbar>
                {error !== undefined && (
                    <div className="p-4">
                        <ApiErrorAlert error={error} />
                    </div>
                )}
                {loading ? (
                    <LoadingRows label={`${tc('loading')}…`} />
                ) : rows.length === 0 ? (
                    <EmptyState message={t('empty')} />
                ) : (
                    <Table>
                        <THead>
                            <Th>{t('employee')}</Th>
                            <Th className="text-right">C11</Th>
                            <Th className="text-right">C22</Th>
                            <Th className="text-right">C33</Th>
                            <Th className="text-right">{t('weekend')}</Th>
                            <Th className="text-right">{t('shifts')}</Th>
                            {mode === 'month' ? (
                                <>
                                    <Th className="text-right">{t('work')}</Th>
                                    <Th className="text-right">{t('night')}</Th>
                                </>
                            ) : (
                                <Th className="text-right">{t('average')}</Th>
                            )}
                        </THead>
                        <tbody>
                            {rows.map((e) => (
                                <Tr key={e.employee_id}>
                                    <Td className="font-medium text-foreground">{e.full_name}</Td>
                                    <Td className="text-right tabular-nums">{e.c11}</Td>
                                    <Td className="text-right tabular-nums">{e.c22}</Td>
                                    <Td className="text-right tabular-nums">{e.c33}</Td>
                                    <Td className="text-right tabular-nums">{e.weekend_shifts}</Td>
                                    <Td className="text-right tabular-nums">{e.shifts}</Td>
                                    {mode === 'month' ? (
                                        <>
                                            <Td className="text-right tabular-nums">
                                                {(e as EmployeeStats).total_work}
                                            </Td>
                                            <Td className="text-right tabular-nums">
                                                {(e as EmployeeStats).night_shifts}
                                            </Td>
                                        </>
                                    ) : (
                                        <Td className="text-right tabular-nums">
                                            {avg ? `${((e.shifts / avg) * 100).toFixed(0)}%` : '—'}
                                        </Td>
                                    )}
                                </Tr>
                            ))}
                        </tbody>
                    </Table>
                )}
            </Card>
        </>
    )
}
