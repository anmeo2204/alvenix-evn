import type {AppRoute} from '@/routes'
import type {MenuItem} from '@/data/menu'
import {FolderTree, Tags} from 'lucide-react'
import {CategoriesPage} from './CategoriesPage'
import {TagsPage} from './TagsPage'

export const taxonomyRoutes: AppRoute[] = [
    {path: '/categories', element: <CategoriesPage />, requiredPermission: 'categories.read'},
    {path: '/tags', element: <TagsPage />, requiredPermission: 'tags.read'},
]
export const taxonomyMenuItems: MenuItem[] = [
    {
        key: 'categories',
        label: 'Categories',
        to: '/categories',
        icon: FolderTree,
        requiredPermission: 'categories.read',
    },
    {key: 'tags', label: 'Tags', to: '/tags', icon: Tags, requiredPermission: 'tags.read'},
]
