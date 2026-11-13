import {useState} from 'react'
import {useTranslation} from 'react-i18next'
import {motion, useReducedMotion} from 'motion/react'
import {Bell, Clock, Cog, Settings} from 'lucide-react'
import {Button, Input, useToast} from '@/components/ui'
import {EASE_OUT} from '@/lib/motion'
import {ErrorLayout} from './ErrorLayout'

/** Two large meshing gears rotating opposite ways, centred behind the number. */
function Deco503({reduce}: {reduce: boolean}) {
    return (
        <div className="absolute left-1/2 top-1/2 h-[13rem] w-[13rem] -translate-x-1/2 -translate-y-1/2 sm:h-[20rem] sm:w-[20rem]">
            <motion.div
                className="absolute left-0 top-3 text-warning/20"
                animate={reduce ? undefined : {rotate: 360}}
                transition={{duration: 22, repeat: Infinity, ease: 'linear'}}
            >
                <Settings className="h-32 w-32 sm:h-52 sm:w-52" strokeWidth={0.9} />
            </motion.div>
            <motion.div
                className="absolute bottom-0 right-0 text-primary/20"
                animate={reduce ? undefined : {rotate: -360}}
                transition={{duration: 15, repeat: Infinity, ease: 'linear'}}
            >
                <Cog className="h-24 w-24 sm:h-40 sm:w-40" strokeWidth={0.9} />
            </motion.div>
        </div>
    )
}

/** Maintenance status card: live recovery progress, ETA, and a presentational notify-me capture. */
function MaintenanceCard({reduce}: {reduce: boolean}) {
    const {t} = useTranslation('errors')
    const {toast} = useToast()
    const [email, setEmail] = useState('')

    return (
        <div className="w-full max-w-sm rounded-2xl border border-border bg-surface/70 p-5 text-left shadow-sm backdrop-blur-sm">
            <div className="flex items-center justify-between">
                <span className="inline-flex items-center gap-2 text-sm font-medium text-foreground">
                    <span className="relative flex h-2 w-2">
                        <span className="absolute inline-flex h-full w-full rounded-full bg-warning/60 motion-safe:animate-ping" />
                        <span className="relative inline-flex h-2 w-2 rounded-full bg-warning" />
                    </span>
                    {t('progressLabel')}
                </span>
                <span className="text-sm font-semibold text-warning">68%</span>
            </div>
            <div className="mt-2 h-2 w-full overflow-hidden rounded-full bg-surface-muted">
                <motion.div
                    className="h-full rounded-full bg-gradient-to-r from-warning to-primary"
                    initial={reduce ? false : {width: 0}}
                    animate={{width: '68%'}}
                    transition={{duration: 1.1, ease: EASE_OUT}}
                />
            </div>
            <p className="mt-3 flex items-center gap-1.5 text-xs text-muted-foreground">
                <Clock className="h-3.5 w-3.5" />
                {t('eta')}:<span className="font-medium text-foreground">{t('etaValue')}</span>
            </p>

            <div className="mt-4 border-t border-border pt-4">
                <p className="text-xs font-medium text-foreground">{t('notifyTitle')}</p>
                <form
                    className="mt-2 flex gap-2"
                    onSubmit={(e) => {
                        e.preventDefault()
                        if (!email) return
                        toast({title: t('notifiedToast'), tone: 'success'})
                        setEmail('')
                    }}
                >
                    <Input
                        type="email"
                        value={email}
                        onChange={(e) => setEmail(e.target.value)}
                        placeholder={t('notifyPlaceholder')}
                        className="h-9"
                    />
                    <Button size="sm" type="submit" className="shrink-0">
                        <Bell className="h-4 w-4" />
                        {t('notify')}
                    </Button>
                </form>
            </div>
        </div>
    )
}

export function Error503Page() {
    const {t} = useTranslation('errors')
    const reduce = !!useReducedMotion()
    return (
        <ErrorLayout
            docTitle="503"
            tone="warning"
            code="503"
            title={t('title503')}
            description={t('desc503')}
            decoration={<Deco503 reduce={reduce} />}
            extra={<MaintenanceCard reduce={reduce} />}
        />
    )
}
