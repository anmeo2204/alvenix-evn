import {useEffect} from 'react'
import {brand} from '@/config/brand'

/** Set the browser-tab title to "<title> · <brand>" (or just the brand if empty). */
export function useDocumentTitle(title?: string) {
    useEffect(() => {
        document.title = title?.trim() ? `${title} · ${brand.name}` : brand.name
    }, [title])
}
