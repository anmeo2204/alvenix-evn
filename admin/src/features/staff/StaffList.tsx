import {useCallback, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Plus, UserMinus} from 'lucide-react'
import {Badge, Button, Card, Input, Pagination, Select, useToast} from '@/components/ui'
import {
    ActionLink,
    ActionsTh,
    EmptyState,
    RowLink,
    THead,
    Table,
    Td,
    Th,
    Toolbar,
    Tr,
    ViewAction,
} from '@/components/DataTable'
import {LoadState} from '@/components/ApiErrorAlert'
import {ConfirmModal} from '@/components/ConfirmModal'
import {useConfirm} from '@/components/useConfirm'
import {PageHeader} from '@/layout/PageHeader'
import {errorDetails, errorText} from '@/lib/api'
import {usePermission} from '@/features/identity/PermissionGate'
import {deactivateEmployee, listEmployees, type Employee, type EmployeeQuery} from './api'
import {useStaffLoad} from './useStaffLoad'

export function StaffList() {
    const {t} = useTranslation('staff')
    const {t: tc} = useTranslation('common')
    const can = usePermission()
    const {toast} = useToast()
    const {ask, confirmProps} = useConfirm()
    const [query, setQuery] = useState<EmployeeQuery>({q: '', active: 'true', page: 1})
    const load = useCallback((signal: AbortSignal) => listEmployees(query, signal), [query])
    const {data, error, loading, reload} = useStaffLoad(load, can('staff.list'))
    function deactivate(employee: Employee) {
        ask({
            title: t('confirmDeactivate'),
            description: `${employee.hr_code} — ${employee.full_name}`,
            confirmLabel: t('deactivate'),
            danger: true,
            run: async () => {
                try {
                    await deactivateEmployee(employee.id)
                    reload()
                } catch (e) {
                    toast({tone: 'danger', title: errorText(e, tc), description: errorDetails(e, tc)})
                }
            },
        })
    }
    return (
        <>
            <PageHeader
                title={t('title')}
                action={
                    can('staff.create') && (
                        <ActionLink to="/staff/new">
                            <Plus aria-hidden className="h-3.5 w-3.5" />
                            {t('new')}
                        </ActionLink>
                    )
                }
            />
            <Card>
                <Toolbar>
                    <Input
                        aria-label={t('search')}
                        placeholder={t('search')}
                        value={query.q}
                        onChange={(e) => setQuery({...query, q: e.target.value, page: 1})}
                    />
                    <Select
                        aria-label={t('status')}
                        value={query.active}
                        options={[
                            {value: '', label: t('allStatuses')},
                            {value: 'true', label: t('active')},
                            {value: 'false', label: t('inactive')},
                        ]}
                        onChange={(active) => setQuery({...query, active, page: 1})}
                    />
                </Toolbar>
                <LoadState loading={loading} error={error} reload={reload} />
                {data &&
                    (!data.items?.length ? (
                        <EmptyState message={t('empty')} />
                    ) : (
                        <Table>
                            <THead>
                                <Th>{t('hrCode')}</Th>
                                <Th>{t('name')}</Th>
                                <Th>{t('shortName')}</Th>
                                <Th>{t('status')}</Th>
                                <ActionsTh />
                            </THead>
                            <tbody>
                                {(data.items ?? []).map((employee) => (
                                    <Tr key={employee.id} to={`/staff/${employee.id}`}>
                                        <Td>
                                            <RowLink to={`/staff/${employee.id}`}>{employee.hr_code}</RowLink>
                                        </Td>
                                        <Td>{employee.full_name}</Td>
                                        <Td className="text-muted-foreground">{employee.short_name}</Td>
                                        <Td>
                                            <Badge
                                                tone={employee.active ? 'success' : 'neutral'}
                                                variant="dot"
                                            >
                                                {t(employee.active ? 'active' : 'inactive')}
                                            </Badge>
                                        </Td>
                                        <Td className="text-right">
                                            <div className="flex items-center justify-end gap-1">
                                                <ViewAction to={`/staff/${employee.id}`} />
                                                {can('staff.update') && employee.active && (
                                                    <Button
                                                        size="icon-sm"
                                                        variant="ghost"
                                                        className="text-muted-foreground hover:text-danger"
                                                        aria-label={t('deactivate')}
                                                        title={t('deactivate')}
                                                        onClick={() => deactivate(employee)}
                                                    >
                                                        <UserMinus aria-hidden className="h-4 w-4" />
                                                    </Button>
                                                )}
                                            </div>
                                        </Td>
                                    </Tr>
                                ))}
                            </tbody>
                        </Table>
                    ))}
                {data && (
                    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border px-4 py-3">
                        <p role="status" className="text-sm text-muted-foreground">
                            {t('total', {count: data.pagination.total})}
                        </p>
                        <Pagination
                            page={query.page}
                            pageCount={data.pagination.total_pages}
                            onPageChange={(page) => !loading && setQuery({...query, page})}
                        />
                    </div>
                )}
            </Card>
            <ConfirmModal {...confirmProps} />
        </>
    )
}
