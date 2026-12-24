import type {AppRoute} from '@/routes'
import {CategoriesPage} from './CategoriesPage'
import {TagsPage} from './TagsPage'

export {taxonomyMenuItems} from './menu'

export const taxonomyRoutes: AppRoute[] = [
    {path: '/categories', element: <CategoriesPage />, requiredPermission: 'categories.list'},
    {path: '/tags', element: <TagsPage />, requiredPermission: 'tags.list'},
]
