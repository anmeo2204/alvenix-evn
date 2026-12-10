import type {AppRoute} from '@/routes'
import type {MenuItem} from '@/data/menu'
import {Image} from 'lucide-react'
import {MediaLibrary} from './MediaLibrary'
import {MediaTrash} from './MediaTrash'

export const mediaRoutes: AppRoute[] = [
    {path: '/media', element: <MediaLibrary />, requiredPermission: 'media.read'},
    {path: '/media/trash', element: <MediaTrash />, requiredPermission: 'media.restore'},
]
export const mediaMenuItems: MenuItem[] = [
    {key: 'media', label: 'Media', to: '/media', icon: Image, requiredPermission: 'media.read'},
]
