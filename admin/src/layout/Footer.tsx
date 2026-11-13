import {motion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {brand} from '@/config/brand'
import {Badge} from '@/components/ui'
import {DURATION, EASE_OUT} from '@/lib/motion'

export function Footer() {
    const {t} = useTranslation('footer')
    const year = new Date().getFullYear()
    return (
        <motion.footer
            initial={{opacity: 0, y: 12}}
            animate={{opacity: 1, y: 0}}
            transition={{duration: DURATION.base, ease: EASE_OUT}}
            className="app-footer border-t border-border bg-surface px-4 py-4 text-sm text-muted-foreground lg:px-6"
        >
            <div className="flex flex-col items-center justify-between gap-2 sm:flex-row">
                <span className="flex items-center gap-2">
                    <span>{t('footer:rights', {year, brand: brand.name})}</span>
                    <Badge tone="neutral" className="hidden sm:inline-flex">
                        {t('footer:version', {version: brand.version})}
                    </Badge>
                </span>
                <span className="flex items-center gap-4">
                    <span className="flex items-center gap-1.5">
                        <span className="relative flex h-2 w-2">
                            <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-success opacity-60" />
                            <span className="relative inline-flex h-2 w-2 rounded-full bg-success" />
                        </span>
                        {t('footer:status')}
                    </span>
                    <a href="#" className="hover:text-foreground">
                        {t('footer:docs')}
                    </a>
                    <a href="#" className="hover:text-foreground">
                        {t('footer:support')}
                    </a>
                    <a href="#" className="hover:text-foreground">
                        {t('footer:license')}
                    </a>
                </span>
            </div>
        </motion.footer>
    )
}
