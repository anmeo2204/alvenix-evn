import type {ReactNode} from 'react'
import {AnimatePresence, motion} from 'motion/react'
import {collapse} from '@/lib/motion'

/** Animated expand/collapse (height auto ↔ 0) for submenus and accordions. */
export function Collapse({open, children}: {open: boolean; children: ReactNode}) {
    return (
        <AnimatePresence initial={false}>
            {open && (
                <motion.div
                    variants={collapse}
                    initial="hidden"
                    animate="visible"
                    exit="exit"
                    className="overflow-hidden"
                >
                    {children}
                </motion.div>
            )}
        </AnimatePresence>
    )
}
