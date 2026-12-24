import {apiRequest} from '@/lib/api'

export interface Pagination {
    page: number
    per_page: number
    total: number
    total_pages: number
}
export interface Category {
    id: string
    name: string
    slug: string
    parent_id: string | null
    sort_order: number
    created_at: string
    updated_at: string
}
export interface CategoryNode extends Category {
    children: CategoryNode[]
}
export interface Tag {
    id: string
    name: string
    slug: string
    created_at: string
    updated_at: string
}
export interface TagPage {
    items: Tag[]
    pagination: Pagination
}
export interface CategoryBody {
    name?: string
    slug?: string
    parent_id?: string | null
}

const categoryPath = (id: string) => `/categories/${encodeURIComponent(id)}`
const tagPath = (id: string) => `/tags/${encodeURIComponent(id)}`

export const getCategoryTree = (signal: AbortSignal) =>
    apiRequest<CategoryNode[]>('/categories/tree', {signal, requiredPermission: 'categories.read'})
export const createCategory = (body: CategoryBody) =>
    apiRequest<Category>('/categories', {method: 'POST', body, requiredPermission: 'categories.create'})
export const patchCategory = (id: string, body: CategoryBody) =>
    apiRequest<Category>(categoryPath(id), {method: 'PATCH', body, requiredPermission: 'categories.update'})
export const moveCategory = (id: string, direction: 'up' | 'down') =>
    apiRequest<Category>(`${categoryPath(id)}/move`, {
        method: 'POST',
        body: {direction},
        requiredPermission: 'categories.reorder',
    })
export const deleteCategory = (id: string) =>
    apiRequest(categoryPath(id), {
        method: 'DELETE',
        expectedStatus: 204,
        requiredPermission: 'categories.delete',
    })

export const listTags = (page: number, signal: AbortSignal, perPage = 20) =>
    apiRequest<TagPage>(`/tags?page=${page}&per_page=${perPage}`, {
        signal,
        requiredPermission: 'tags.read',
    })
export const createTag = (body: {name: string; slug: string}) =>
    apiRequest<Tag>('/tags', {method: 'POST', body, requiredPermission: 'tags.create'})
export const patchTag = (id: string, body: {name?: string; slug?: string}) =>
    apiRequest<Tag>(tagPath(id), {method: 'PATCH', body, requiredPermission: 'tags.update'})
export const deleteTag = (id: string) =>
    apiRequest(tagPath(id), {method: 'DELETE', expectedStatus: 204, requiredPermission: 'tags.delete'})

export interface FlatCategory {
    category: Category
    depth: number
    /** First / last among its siblings (same parent), after `excludeId` is skipped. */
    first: boolean
    last: boolean
}
/** Depth-first flatten of the tree in sibling order, skipping `excludeId` and its descendants. */
export function flattenTree(nodes: CategoryNode[], excludeId?: string, depth = 0): FlatCategory[] {
    const siblings = nodes.filter((n) => n.id !== excludeId)
    return siblings.flatMap((n, i) => [
        {category: n, depth, first: i === 0, last: i === siblings.length - 1},
        ...flattenTree(n.children, excludeId, depth + 1),
    ])
}
