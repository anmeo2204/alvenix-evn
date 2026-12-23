import type {MenuItem} from '@/types/menu'
import {FolderTree, Tags} from 'lucide-react'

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
