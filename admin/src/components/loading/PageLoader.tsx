import {motion, useReducedMotion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {EASE_OUT} from '@/lib/motion'
import {useLayout} from '@/context/LayoutContext'
import {SplashMark} from './SplashMark'

/** Suspense fallback for lazy in-app pages. Matches `config.pageLoader`; when
 *  `config.routeLoader` is off it reserves height without a visible loader. */
export function PageLoader() {
    const {t} = useTranslation('common')
    const {config} = useLayout()
    const reduce = useReducedMotion()

    // Fills the content area (minus the ~4rem header) so the loader sits centered
    // on screen rather than in a short box near the top.
    if (!config.routeLoader) return <div className="min-h-[calc(100dvh-8rem)]" aria-hidden />

    return (
        <div
            className="flex min-h-[calc(100dvh-8rem)] flex-col items-center justify-center gap-4"
            role="status"
            aria-label={t('common:loading')}
        >
            {config.pageLoader === 'branded' && (
                <>
                    <SplashMark />
                    <div className="h-1 w-40 overflow-hidden rounded-full bg-surface-muted">
                        {reduce ? (
                            <div className="h-full w-1/2 rounded-full bg-primary" />
                        ) : (
                            <motion.div
                                className="h-full w-1/2 rounded-full bg-primary"
                                animate={{x: ['-100%', '250%']}}
                                transition={{duration: 1, ease: EASE_OUT, repeat: Infinity}}
                            />
                        )}
                    </div>
                </>
            )}

            {config.pageLoader === 'minimal' && (
                <span className="h-6 w-6 animate-spin rounded-full border-2 border-border border-t-primary" />
            )}

            {config.pageLoader === 'playful' && (
                <div className="flex items-center gap-1.5">
                    {[0, 1, 2].map((i) => (
                        <motion.span
                            key={i}
                            className="h-2.5 w-2.5 rounded-full bg-primary"
                            animate={reduce ? undefined : {y: [0, -8, 0]}}
                            transition={{duration: 0.6, repeat: Infinity, ease: 'easeInOut', delay: i * 0.15}}
                        />
                    ))}
                </div>
            )}
        </div>
    )
}
