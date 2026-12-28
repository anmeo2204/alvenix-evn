import {useEffect, useRef, type ReactNode} from 'react'
import {createPortal} from 'react-dom'
import {AnimatePresence, motion, useReducedMotion} from 'motion/react'
import {spring} from '@/lib/motion'
import {cn} from '@/lib/cn'

interface SheetModalProps {
    open: boolean
    onClose: () => void
    children: ReactNode
    /** id of the heading inside, for aria-labelledby. */
    labelledBy?: string
    className?: string
}

// Body scroll lock shared by every open dialog. Each dialog saving and restoring `overflow` itself breaks
// with stacked dialogs (e.g. a confirm over a form): closing them in another order leaves the page locked.
let scrollLocks = 0
let unlockedOverflow = ''
function lockScroll() {
    if (scrollLocks++ === 0) {
        unlockedOverflow = document.body.style.overflow
        document.body.style.overflow = 'hidden'
    }
}
function unlockScroll() {
    if (scrollLocks > 0 && --scrollLocks === 0) document.body.style.overflow = unlockedOverflow
}

/**
 * Responsive modal: a centered dialog on desktop, a drag-to-dismiss bottom sheet
 * on mobile (the free `react-sheet-modal` technique — `drag="y"` + a release
 * threshold). Backdrop click + Esc close it; reduced motion disables the drag.
 */
export function SheetModal({open, onClose, children, labelledBy, className}: SheetModalProps) {
    const reduce = useReducedMotion()
    const dialogRef = useRef<HTMLDivElement>(null)

    // Honour the role="dialog" aria-modal contract: lock body scroll, move focus into the dialog,
    // trap Tab within it, and restore focus to the opener on close. Esc also closes.
    useEffect(() => {
        if (!open) return
        const dialog = dialogRef.current
        const previouslyFocused = document.activeElement as HTMLElement | null
        lockScroll()

        const focusables = () =>
            dialog
                ? Array.from(
                      dialog.querySelectorAll<HTMLElement>(
                          'a[href],button:not([disabled]),textarea:not([disabled]),input:not([disabled]),select:not([disabled]),[tabindex]:not([tabindex="-1"])',
                      ),
                  ).filter((el) => el.offsetParent !== null)
                : []

        // Initial focus — but respect a child's autoFocus (it runs before this effect).
        if (dialog && !dialog.contains(document.activeElement)) {
            ;(focusables()[0] ?? dialog).focus()
        }

        const onKey = (e: KeyboardEvent) => {
            if (e.key === 'Escape') return onClose()
            if (e.key !== 'Tab' || !dialog) return
            const items = focusables()
            if (items.length === 0) {
                e.preventDefault()
                dialog.focus()
                return
            }
            const first = items[0]
            const last = items[items.length - 1]
            const active = document.activeElement
            if (e.shiftKey && (active === first || active === dialog)) {
                e.preventDefault()
                last.focus()
            } else if (!e.shiftKey && active === last) {
                e.preventDefault()
                first.focus()
            }
        }
        document.addEventListener('keydown', onKey)
        return () => {
            document.removeEventListener('keydown', onKey)
            unlockScroll()
            previouslyFocused?.focus?.()
        }
    }, [open, onClose])

    return createPortal(
        <AnimatePresence>
            {open && (
                <div className="fixed inset-0 z-[60] flex items-end justify-center sm:items-center sm:p-4">
                    <motion.div
                        initial={{opacity: 0}}
                        animate={{opacity: 1}}
                        exit={{opacity: 0}}
                        onClick={onClose}
                        className="absolute inset-0 bg-black/40 backdrop-blur-[2px]"
                        aria-hidden
                    />
                    <motion.div
                        ref={dialogRef}
                        role="dialog"
                        aria-modal="true"
                        aria-labelledby={labelledBy}
                        tabIndex={-1}
                        initial={{opacity: 0, y: 60}}
                        animate={{opacity: 1, y: 0}}
                        exit={{opacity: 0, y: 60}}
                        transition={spring}
                        drag={reduce ? false : 'y'}
                        dragConstraints={{top: 0, bottom: 0}}
                        dragElastic={{top: 0, bottom: 0.5}}
                        onDragEnd={(_, info) => {
                            if (info.offset.y > 120) onClose()
                        }}
                        className={cn(
                            'relative w-full overflow-hidden border border-border bg-surface shadow-2xl',
                            'max-h-[85vh] rounded-t-2xl sm:max-w-lg sm:rounded-2xl',
                            className,
                        )}
                    >
                        {/* Mobile grab handle */}
                        <div className="flex justify-center pt-2 sm:hidden" aria-hidden>
                            <span className="h-1.5 w-10 rounded-full bg-border" />
                        </div>
                        {children}
                    </motion.div>
                </div>
            )}
        </AnimatePresence>,
        document.body,
    )
}
