import {useEffect, useState} from 'react'

/**
 * Live height (px) of the sticky `.app-footer`, so a full-bleed page can size itself to
 * `calc(100dvh - var(--app-header-height) - <height>px)` without overlapping the pinned footer.
 * Returns 0 when `enabled` is false (no fixed footer to subtract). Re-measures on footer resize.
 *
 * Pass `config.fixedFooter` for routes that only pin the footer when the user enables it; pass the
 * default `true` for routes that always force a fixed footer (e.g. the chat workspace).
 */
export function useFixedFooterHeight(enabled = true): number {
    const [footerH, setFooterH] = useState(0)
    useEffect(() => {
        if (!enabled) {
            setFooterH(0)
            return
        }
        const el = document.querySelector('.app-footer')
        if (!el) return
        const measure = () => setFooterH(el.getBoundingClientRect().height)
        measure()
        const ro = new ResizeObserver(measure)
        ro.observe(el)
        return () => ro.disconnect()
    }, [enabled])
    return footerH
}
