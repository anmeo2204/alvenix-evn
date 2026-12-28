import type {AppRoute} from '@/routes'
import {CalendarHolidays} from './CalendarPage'
import {CalendarHeart} from 'lucide-react'
import type {MenuItem} from '@/types/menu'
export const calendarRoutes: AppRoute[] = [
    {path: '/calendar/holidays', element: <CalendarHolidays />, requiredPermission: 'calendar.list'},
]
export const calendarMenuItems: MenuItem[] = [
    {
        key: 'calendar-holidays',
        label: 'Holidays',
        to: '/calendar/holidays',
        icon: CalendarHeart,
        requiredPermission: 'calendar.list',
    },
]
