import {apiRequest} from '@/lib/api'
import type {Pagination, Category, Tag} from '@/features/taxonomy/api'
import type {MediaRef} from '@/features/media/api'

export const contentStatuses = ['draft', 'scheduled', 'published', 'archived'] as const
export type ContentStatus = (typeof contentStatuses)[number]
export const statusTone = {
    draft: 'neutral',
    scheduled: 'info',
    published: 'success',
    archived: 'warning',
} as const satisfies Record<ContentStatus, string>
export interface Content {
    id: string
    title: string
    slug: string
    body: string
    status: ContentStatus
    scheduled_at: string | null
    published_at: string | null
    created_at: string
    updated_at: string
}
export interface ContentPage {
    items: Content[]
    pagination: Pagination
}
export interface DeletedContent extends Content {
    deleted_at: string
}
export interface DeletedContentPage {
    items: DeletedContent[]
    pagination: Pagination
}
export interface ContentQuery {
    page: number
    status: string
    category_id: string
    tag_id: string
}
export type Transition = 'publish' | 'schedule' | 'cancel-schedule' | 'unpublish' | 'archive' | 'restore'

const path = (id: string) => `/contents/${encodeURIComponent(id)}`

export function listContents(query: ContentQuery, signal: AbortSignal) {
    const params = new URLSearchParams({page: String(query.page), per_page: '20'})
    for (const key of ['status', 'category_id', 'tag_id'] as const) {
        if (query[key]) params.set(key, query[key])
    }
    return apiRequest<ContentPage>(`/contents?${params}`, {signal, requiredPermission: 'content.list'})
}
export const getContent = (id: string, signal: AbortSignal) =>
    apiRequest<Content>(path(id), {signal, requiredPermission: 'content.read'})
export const createContent = (body: {title: string; slug: string; body: string}) =>
    apiRequest<Content>('/contents', {method: 'POST', body, requiredPermission: 'content.create'})
/** Never sends `status`: lifecycle changes go through `transitionContent`. */
export const patchContent = (id: string, body: {title: string; slug: string; body: string}) =>
    apiRequest<Content>(path(id), {method: 'PATCH', body, requiredPermission: 'content.update'})
export const deleteContent = (id: string) =>
    apiRequest(path(id), {method: 'DELETE', expectedStatus: 204, requiredPermission: 'content.delete'})
export const listDeletedContents = (page: number, signal: AbortSignal) =>
    apiRequest<DeletedContentPage>(
        `/contents/deleted?${new URLSearchParams({page: String(page), per_page: '20'})}`,
        {
            signal,
            requiredPermission: 'content.restore',
        },
    )
export const undeleteContent = (id: string) =>
    apiRequest<Content>(`${path(id)}/undelete`, {method: 'POST', requiredPermission: 'content.restore'})
export const purgeContent = (id: string) =>
    apiRequest(`${path(id)}/purge`, {
        method: 'DELETE',
        expectedStatus: 204,
        requiredPermission: 'content.purge',
    })
export const transitionContent = (id: string, action: Transition, scheduledAt?: string) =>
    apiRequest<Content>(`${path(id)}/${action}`, {
        method: 'POST',
        body: action === 'schedule' ? {scheduled_at: scheduledAt} : undefined,
        requiredPermission: 'content.publish',
    })

export const getContentCategories = (id: string, signal: AbortSignal) =>
    apiRequest<Category[]>(`${path(id)}/categories`, {signal, requiredPermission: 'content.read'})
export const setContentCategories = (id: string, categories: string[]) =>
    apiRequest<Category[]>(`${path(id)}/categories`, {
        method: 'PUT',
        body: {categories},
        requiredPermission: 'content.update',
    })
export const getContentTags = (id: string, signal: AbortSignal) =>
    apiRequest<Tag[]>(`${path(id)}/tags`, {signal, requiredPermission: 'content.read'})
export const setContentTags = (id: string, tags: string[]) =>
    apiRequest<Tag[]>(`${path(id)}/tags`, {
        method: 'PUT',
        body: {tags},
        requiredPermission: 'content.update',
    })

export const getContentMedia = (id: string, signal: AbortSignal) =>
    apiRequest<{media: MediaRef[]}>(`${path(id)}/media`, {signal, requiredPermission: 'content.read'})
export const putContentMedia = (id: string, media: MediaRef[]) =>
    apiRequest<{media: MediaRef[]}>(`${path(id)}/media`, {
        method: 'PUT',
        body: {media},
        requiredPermission: 'content.update',
    })
