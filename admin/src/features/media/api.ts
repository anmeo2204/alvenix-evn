import {apiRequest, apiUpload} from '@/lib/api'
import type {Pagination} from '@/features/taxonomy/api'

export interface Media {
    id: string
    folder_id: string | null
    name: string
    verified_mime: string
    bytes: number
    kind: 'image' | 'pdf' | 'document'
    visibility: 'private' | 'public'
    status: 'uploading' | 'processing' | 'ready' | 'failed'
    created_at: string
}
export interface MediaPage {
    items: Media[]
    pagination: Pagination
}
export interface Folder {
    id: string
    parent_id: string | null
    name: string
    created_at: string
    updated_at: string
}
export interface MediaQuery {
    page: number
    kind?: string
    status?: string
    folder_id?: string
}

/** Same-origin session cookie authorizes the file URL, so `<img src>` works. */
export const mediaFileUrl = (id: string) => `/api/v1/media/${encodeURIComponent(id)}/file`
const path = (id: string) => `/media/${encodeURIComponent(id)}`
const folderPath = (id: string) => `/media/folders/${encodeURIComponent(id)}`

export function listMedia(query: MediaQuery, signal: AbortSignal) {
    const params = new URLSearchParams({page: String(query.page), per_page: '20'})
    for (const key of ['kind', 'status', 'folder_id'] as const) {
        if (query[key]) params.set(key, query[key])
    }
    return apiRequest<MediaPage>(`/media?${params}`, {signal, requiredPermission: 'media.read'})
}
export const uploadMedia = (file: File) =>
    apiUpload<Media>('/media', file, {expectedStatus: 201, requiredPermission: 'media.upload'})
export const moveMedia = (id: string, folder_id: string | null) =>
    apiRequest<Media>(path(id), {method: 'PATCH', body: {folder_id}, requiredPermission: 'media.update'})
export const deleteMedia = (id: string) =>
    apiRequest(path(id), {method: 'DELETE', expectedStatus: 204, requiredPermission: 'media.delete'})
export const setMediaVisibility = (id: string, publish: boolean) =>
    apiRequest<Media>(`${path(id)}/${publish ? 'publish' : 'unpublish'}`, {
        method: 'POST',
        requiredPermission: 'media.publish',
    })

export const listFolders = (signal: AbortSignal) =>
    apiRequest<Folder[]>('/media/folders', {signal, requiredPermission: 'media.manage'})
export const createFolder = (body: {name: string; parent_id?: string | null}) =>
    apiRequest<Folder>('/media/folders', {method: 'POST', body, requiredPermission: 'media.manage'})
export const renameFolder = (id: string, name: string) =>
    apiRequest<Folder>(folderPath(id), {method: 'PATCH', body: {name}, requiredPermission: 'media.manage'})
export const deleteFolder = (id: string) =>
    apiRequest(folderPath(id), {method: 'DELETE', expectedStatus: 204, requiredPermission: 'media.manage'})

/** Content ↔ media link; the picker edits `featured` and `gallery`, and keeps other roles untouched. */
export interface MediaRef {
    media_id: string
    role: 'featured' | 'gallery' | 'attachment'
    position: number
}

/** Builds the full replacement list: featured, gallery in order, plus untouched other roles. */
export function buildRefs(featured: string | undefined, gallery: string[], rest: MediaRef[]): MediaRef[] {
    return [
        ...(featured ? [{media_id: featured, role: 'featured' as const, position: 0}] : []),
        ...gallery.map((media_id, position) => ({media_id, role: 'gallery' as const, position})),
        ...rest,
    ]
}
