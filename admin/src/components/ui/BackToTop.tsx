import {useState} from 'react'
import {AnimatePresence, motion, useMotionValueEvent, useScroll} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {ArrowUp} from 'lucide-react'
import {spring} from '@/lib/motion'

/**
 * Floating "back to top" button — appears once the window is scrolled past a
 * threshold (`useScroll` + `useMotionValueEvent`, no re-render per scroll tick),
 * smooth-scrolls to the top on click. Sits above the chat launcher corner.
 */
export function BackToTop() {
    const {t} = useTranslation('common')
    const {scrollY} = useScroll()
    const [show, setShow] = useState(false)

    useMotionValueEvent(scrollY, 'change', (v) => setShow(v > 400))

    return (
        <AnimatePresence>
            {show && (
                <motion.button
                    initial={{opacity: 0, scale: 0.8, y: 8}}
                    animate={{opacity: 1, scale: 1, y: 0}}
                    exit={{opacity: 0, scale: 0.8, y: 8}}
                    transition={spring}
                    whileHover={{scale: 1.08}}
                    whileTap={{scale: 0.94}}
                    onClick={() => window.scrollTo({top: 0, behavior: 'smooth'})}
                    aria-label={t('backToTop')}
                    className="fixed bottom-24 right-5 z-40 flex h-10 w-10 items-center justify-center rounded-full border border-border bg-surface text-foreground shadow-lg hover:bg-surface-muted"
                >
                    <ArrowUp className="h-5 w-5" />
                </motion.button>
            )}
        </AnimatePresence>
    )
}
