import {mediaFileUrl, type Media} from './api'

export type MediaView = 'grid' | 'list'
export type MediaSort = 'newest' | 'oldest' | 'name' | 'size'

/** Search and sort run on the loaded page only: the API has no name search or sort parameter. */
export function viewMedia<T extends Media>(items: T[], search: string, sort: MediaSort): T[] {
    const q = search.trim().toLowerCase()
    const found = q ? items.filter((m) => m.name.toLowerCase().includes(q)) : items
    if (sort === 'oldest') return [...found].reverse()
    if (sort === 'name') return [...found].sort((a, b) => a.name.localeCompare(b.name))
    if (sort === 'size') return [...found].sort((a, b) => b.bytes - a.bytes)
    return found
}

export const formatSize = (bytes: number, lang: string) =>
    `${(bytes / 1024).toLocaleString(lang, {maximumFractionDigits: 1})} KB`

/** Absolute URL of the unauthenticated delivery route; only works for published files. */
export const publicFileUrl = (id: string) =>
    `${window.location.origin}/api/v1/public/media/${encodeURIComponent(id)}/file`

/** Fetches with the session cookie so a failure (403, 404, network) can be reported per file. */
export async function downloadMedia(m: Media) {
    const res = await fetch(mediaFileUrl(m.id), {credentials: 'same-origin'})
    if (!res.ok) throw new Error(String(res.status))
    const url = URL.createObjectURL(await res.blob())
    const a = document.createElement('a')
    a.href = url
    a.download = m.name
    a.click()
    URL.revokeObjectURL(url)
}

/** `minMs`: least time a file stays in the uploading state, and the time its bar takes to fill. Local uploads finish in milliseconds, too fast to see; tests set 0. */
export const uploadTiming = {minMs: 1200}
