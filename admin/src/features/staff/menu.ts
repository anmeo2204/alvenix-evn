import type {MenuItem} from '@/types/menu'
import {Users} from 'lucide-react'
export const staffMenuItems: MenuItem[] = [
    {key: 'staff', label: 'Staff', to: '/staff', icon: Users, requiredPermission: 'staff.list'},
]
