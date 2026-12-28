import type {AppRoute} from '@/routes'
import {MediaLibrary} from './MediaLibrary'
import {MediaTrash} from './MediaTrash'

export {mediaMenuItems} from './menu'

export const mediaRoutes: AppRoute[] = [
    {path: '/media', element: <MediaLibrary />, requiredPermission: 'media.list'},
    {path: '/media/trash', element: <MediaTrash />, requiredPermission: 'media.restore'},
]
