import type {AppRoute} from '@/routes'
import type {MenuItem} from '@/data/menu'
import {Image} from 'lucide-react'
import {MediaLibrary} from './MediaLibrary'

export const mediaRoutes: AppRoute[] = [
    {path: '/media', element: <MediaLibrary />, requiredPermission: 'media.read'},
]
export const mediaMenuItems: MenuItem[] = [
    {key: 'media', label: 'Media', to: '/media', icon: Image, requiredPermission: 'media.read'},
]
