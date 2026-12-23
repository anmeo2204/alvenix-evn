import type {MenuItem} from '@/types/menu'
import {FileText} from 'lucide-react'

export const contentMenuItems: MenuItem[] = [
    {key: 'contents', label: 'Content', to: '/contents', icon: FileText, requiredPermission: 'content.read'},
]
