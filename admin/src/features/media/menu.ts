import type {MenuItem} from '@/types/menu'
import {Image} from 'lucide-react'

export const mediaMenuItems: MenuItem[] = [
    {key: 'media', label: 'Media', to: '/media', icon: Image, requiredPermission: 'media.list'},
]
