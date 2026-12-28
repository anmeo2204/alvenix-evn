import type {AppRoute} from '@/routes'
import {CalendarClock} from 'lucide-react'
import type {MenuItem} from '@/types/menu'
import {RosterPage} from './RosterPage'

export const rosterRoutes: AppRoute[] = [
    {path: '/roster', element: <RosterPage />, requiredPermission: 'roster.read'},
]
export const rosterMenuItems: MenuItem[] = [
    {key: 'roster', label: 'Roster', to: '/roster', icon: CalendarClock, requiredPermission: 'roster.list'},
]
