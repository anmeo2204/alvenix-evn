import type {AppRoute} from '@/routes'
import {ChartNoAxesCombined} from 'lucide-react'
import type {MenuItem} from '@/types/menu'
import {RosterReportPage} from './RosterReportPage'

export const rosterreportRoutes: AppRoute[] = [
    {path: '/rosterreport', element: <RosterReportPage />, requiredPermission: 'rosterreport.read'},
]
export const rosterreportMenuItems: MenuItem[] = [
    {
        key: 'rosterreport',
        label: 'Roster reports',
        to: '/rosterreport',
        icon: ChartNoAxesCombined,
        requiredPermission: 'rosterreport.read',
    },
]
