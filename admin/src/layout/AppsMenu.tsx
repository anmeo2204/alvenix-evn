import {useCallback, useState} from 'react'
import {AnimatePresence, MotionConfig, motion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {useNavigate} from 'react-router-dom'
import {Grid3x3} from 'lucide-react'
import {Button} from '@/components/ui'
import {useToast} from '@/components/ui'
import {useDismiss} from '@/hooks/useDismiss'
import {apps, type AppLink} from '@/data/apps'
import {accentTile} from '@/lib/accent'
import {trackHeaderAction, trackNavigation} from '@/lib/analytics'
import {popUp, springGentle} from '@/lib/motion'
import {cn} from '@/lib/cn'

/**
 * Header "waffle" app launcher. Free reimplementation of Motion+'s locked
 * `react-ios-app-folder`: one shared gentle spring (`MotionConfig`) drives the
 * panel pop while each tile scales in from center with a small stagger.
 */
export function AppsMenu() {
    const {t} = useTranslation('header')
    const navigate = useNavigate()
    const {toast} = useToast()
    const [open, setOpen] = useState(false)
    const close = useCallback(() => setOpen(false), [])
    const ref = useDismiss<HTMLDivElement>(open, close)

    function handle(app: AppLink) {
        setOpen(false)
        trackNavigation('apps', t(app.key), app.to || app.key)
        if (app.to) navigate(app.to)
        else toast({title: t(app.key), description: t('appStub'), tone: 'info'})
    }

    return (
        <div ref={ref} className="relative">
            <Button
                variant="ghost"
                size="icon"
                onClick={() => {
                    if (!open) trackHeaderAction('open_apps')
                    setOpen((o) => !o)
                }}
                aria-label={t('apps')}
                aria-expanded={open}
            >
                <Grid3x3 className="h-5 w-5" />
            </Button>

            <AnimatePresence>
                {open && (
                    <MotionConfig transition={springGentle}>
                        <motion.div
                            variants={popUp}
                            initial="hidden"
                            animate="visible"
                            exit="exit"
                            role="menu"
                            className="absolute right-0 top-full z-50 mt-2 w-80 origin-top-right rounded-2xl border border-border bg-surface p-3 shadow-2xl"
                        >
                            <p className="px-1 pb-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground/70">
                                {t('apps')}
                            </p>
                            <div className="grid grid-cols-3 gap-1.5">
                                {apps.map((app, i) => (
                                    <motion.button
                                        key={app.key}
                                        initial={{opacity: 0, scale: 0.6}}
                                        animate={{opacity: 1, scale: 1}}
                                        transition={{...springGentle, delay: i * 0.03}}
                                        onClick={() => handle(app)}
                                        role="menuitem"
                                        className="flex flex-col items-center gap-1.5 rounded-xl p-3 text-center transition-colors hover:bg-surface-muted"
                                    >
                                        <span
                                            className={cn(
                                                'flex h-10 w-10 items-center justify-center rounded-xl',
                                                accentTile[app.accent],
                                            )}
                                        >
                                            <app.icon className="h-5 w-5" />
                                        </span>
                                        <span className="w-full truncate text-[11px] font-medium text-foreground">
                                            {t(app.key)}
                                        </span>
                                    </motion.button>
                                ))}
                            </div>
                        </motion.div>
                    </MotionConfig>
                )}
            </AnimatePresence>
        </div>
    )
}
