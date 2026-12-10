import type {AppRoute} from '@/routes'
import type {MenuItem} from '@/data/menu'
import {FileText} from 'lucide-react'
import {ContentList} from './ContentList'
import {ContentTrash} from './ContentTrash'
import {ContentEdit, ContentNew} from './ContentForm'

export const contentRoutes: AppRoute[] = [
    {path: '/contents', element: <ContentList />, requiredPermission: 'content.read'},
    {path: '/contents/new', element: <ContentNew />, requiredPermission: 'content.create'},
    {path: '/contents/trash', element: <ContentTrash />, requiredPermission: 'content.delete'},
    {path: '/contents/:id', element: <ContentEdit />, requiredPermission: 'content.read'},
]
export const contentMenuItems: MenuItem[] = [
    {key: 'contents', label: 'Content', to: '/contents', icon: FileText, requiredPermission: 'content.read'},
]
