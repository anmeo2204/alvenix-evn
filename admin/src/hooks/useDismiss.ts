import {useEffect, useRef, type RefObject} from 'react'

/**
 * Close-on-outside-click + Escape for popovers/dropdowns. Returns a ref to put
 * on the wrapping element; while `open`, a `mousedown` outside it or an Escape
 * key calls `onClose`. Mirrors the inline logic in LanguageMenu/ProfileMenu.
 *
 * `extraRefs` lets a portaled panel (rendered outside the wrapper) count as
 * "inside" so clicking it doesn't dismiss — refs are stable, so the array is
 * read at event time and needn't be a dependency.
 */
export function useDismiss<T extends HTMLElement>(
    open: boolean,
    onClose: () => void,
    extraRefs: RefObject<HTMLElement | null>[] = [],
) {
    const ref = useRef<T>(null)
    useEffect(() => {
        if (!open) return
        const onDown = (e: MouseEvent) => {
            const target = e.target as Node
            if (ref.current?.contains(target)) return
            if (extraRefs.some((r) => r.current?.contains(target))) return
            // A body-portaled child opened FROM this popover (a nested menu, or a react-select
            // menu marked `.rs-portal`) lands outside ref/panelRef — don't dismiss on those.
            if (target instanceof Element && target.closest('[role="menu"],[role="listbox"],.rs-portal'))
                return
            onClose()
        }
        const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
        document.addEventListener('mousedown', onDown)
        document.addEventListener('keydown', onKey)
        return () => {
            document.removeEventListener('mousedown', onDown)
            document.removeEventListener('keydown', onKey)
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [open, onClose])
    return ref
}
