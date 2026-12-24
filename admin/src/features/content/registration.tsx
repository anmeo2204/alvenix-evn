import type {AppRoute} from '@/routes'
import {ContentList} from './ContentList'
import {ContentTrash} from './ContentTrash'
import {ContentEdit, ContentNew} from './ContentForm'

export {contentMenuItems} from './menu'

export const contentRoutes: AppRoute[] = [
    {path: '/contents', element: <ContentList />, requiredPermission: 'content.list'},
    {path: '/contents/new', element: <ContentNew />, requiredPermission: 'content.create'},
    {path: '/contents/trash', element: <ContentTrash />, requiredPermission: 'content.restore'},
    {path: '/contents/:id', element: <ContentEdit />, requiredPermission: 'content.read'},
]
