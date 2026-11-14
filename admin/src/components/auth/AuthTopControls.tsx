import {AnimatePresence, motion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {Moon, Sun} from 'lucide-react'
import {Button} from '@/components/ui'
import {LanguageMenu} from '@/layout/LanguageMenu'
import {useTheme} from '@/hooks/useTheme'
import {DURATION, EASE_OUT} from '@/lib/motion'

/**
 * Top-corner utility cluster for the standalone auth screens (which render outside the app shell):
 * a light/dark toggle + the language switcher — mirrors the header controls. Positioned by the caller ({@link AuthLayout}).
 */
export function AuthTopControls() {
    const {t} = useTranslation('header')
    const {theme, toggleTheme} = useTheme()

    return (
        <div className="flex items-center gap-1">
            <Button
                variant="ghost"
                size="icon"
                onClick={toggleTheme}
                aria-label={t('header:toggleTheme')}
                className="overflow-hidden"
            >
                <AnimatePresence mode="wait" initial={false}>
                    <motion.span
                        key={theme}
                        initial={{y: -12, opacity: 0, rotate: -45}}
                        animate={{y: 0, opacity: 1, rotate: 0}}
                        exit={{y: 12, opacity: 0, rotate: 45}}
                        transition={{duration: DURATION.fast, ease: EASE_OUT}}
                        className="flex"
                    >
                        {theme === 'dark' ? <Sun className="h-5 w-5" /> : <Moon className="h-5 w-5" />}
                    </motion.span>
                </AnimatePresence>
            </Button>
            <LanguageMenu />
        </div>
    )
}
