import type {Assignment, OffDay} from './api'

export function totals(assignments: Assignment[], employeeId: string, offDays: OffDay[]) {
    const own = assignments.filter((a) => a.employee_id === employeeId)
    return {
        shifts: own.filter((a) => a.shift_code !== 'HC').length,
        nights: own.filter((a) => a.shift_code === 'C33').length,
        work: own.length + offDays.filter((o) => o.employee_id === employeeId && o.kind === 'comp').length,
    }
}
