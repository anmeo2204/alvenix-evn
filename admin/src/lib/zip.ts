// Client-side zip + download helper (the lib/csv.ts / lib/ics.ts download idiom).
// fflate is small and imported here so it only lands in the chunk that imports this
// module — keep this module out of the main bundle (lazy-import it at call sites).
import {strToU8, zipSync} from 'fflate'

/** path → file text  →  a zipped Uint8Array. */
export function filesToZip(files: Record<string, string>): Uint8Array {
    const entries: Record<string, Uint8Array> = {}
    for (const [path, content] of Object.entries(files)) entries[path] = strToU8(content)
    return zipSync(entries, {level: 6})
}

/** Trigger a client-side download of a zip built from a path→text file map. */
export function downloadZip(filename: string, files: Record<string, string>): void {
    const zipped = filesToZip(files)
    // Copy into a fresh ArrayBuffer-backed view so the type satisfies BlobPart
    // (fflate's Uint8Array is typed with the wider ArrayBufferLike).
    const blob = new Blob([new Uint8Array(zipped)], {type: 'application/zip'})
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = filename.endsWith('.zip') ? filename : `${filename}.zip`
    document.body.appendChild(a)
    a.click()
    a.remove()
    URL.revokeObjectURL(url)
}
