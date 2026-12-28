import {useEffect, type ReactNode} from 'react'
import {createPortal} from 'react-dom'
import {AnimatePresence, motion} from 'motion/react'
import {EASE_OUT} from '@/lib/motion'
import {cn} from '@/lib/cn'

interface WarpOverlayProps {
    open: boolean
    onClose: () => void
    children: ReactNode
    className?: string
}

/**
 * Full-screen overlay that reveals its content with a `clip-path` warp (center →
 * out), the free equivalent of the `react-warp-overlay` example. Backdrop + Esc
 * close it.
 */
export function WarpOverlay({open, onClose, children, className}: WarpOverlayProps) {
    useEffect(() => {
        if (!open) return
        const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
        document.addEventListener('keydown', onKey)
        return () => document.removeEventListener('keydown', onKey)
    }, [open, onClose])

    return createPortal(
        <AnimatePresence>
            {open && (
                <div className="fixed inset-0 z-[60] flex items-center justify-center p-4">
                    <motion.div
                        initial={{opacity: 0}}
                        animate={{opacity: 1}}
                        exit={{opacity: 0}}
                        onClick={onClose}
                        className="absolute inset-0 bg-black/40 backdrop-blur-[2px]"
                        aria-hidden
                    />
                    <motion.div
                        initial={{clipPath: 'inset(50% 50% 50% 50% round 1rem)', opacity: 0.4}}
                        animate={{clipPath: 'inset(0% 0% 0% 0% round 1rem)', opacity: 1}}
                        exit={{clipPath: 'inset(50% 50% 50% 50% round 1rem)', opacity: 0}}
                        transition={{duration: 0.45, ease: EASE_OUT}}
                        className={cn(
                            'relative max-h-[85vh] w-full max-w-lg overflow-auto rounded-2xl border border-border bg-surface p-5 shadow-2xl',
                            className,
                        )}
                    >
                        {children}
                    </motion.div>
                </div>
            )}
        </AnimatePresence>,
        document.body,
    )
}
