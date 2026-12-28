import {useEffect, useRef, useState} from 'react'
import {AnimatePresence, motion, useReducedMotion} from 'motion/react'
import {DURATION, EASE_OUT, spring} from '@/lib/motion'
import {useLayout} from '@/context/LayoutContext'
import {SplashMark} from './SplashMark'

const SESSION_KEY = 'app-splash-shown'
const MIN_MS = 1100

/**
 * Full-screen branded splash shown on initial app load. Style follows
 * `config.pageLoader`; `config.splashFrequency === 'once'` gates it to one show
 * per browser session. Simulated progress creeps to 90%, snaps to 100% once a
 * minimum display time elapses, then fades out. Reduced motion → static + quick fade.
 */
export function AppSplash() {
    const {config} = useLayout()
    const reduce = useReducedMotion()
    const style = config.pageLoader

    const [visible, setVisible] = useState(
        () => !(config.splashFrequency === 'once' && sessionStorage.getItem(SESSION_KEY)),
    )
    const [progress, setProgress] = useState(reduce ? 100 : 8)
    // Bumped to replay the splash on demand (e.g. from the Page Loader preview page).
    const [runKey, setRunKey] = useState(0)
    const raf = useRef(0)

    // Runs the splash sequence on initial mount and on each replay (runKey bump).
    useEffect(() => {
        if (!visible) return
        if (config.splashFrequency === 'once') sessionStorage.setItem(SESSION_KEY, '1')

        setProgress(reduce ? 100 : 8)
        let cur = reduce ? 100 : 8
        const tick = () => {
            cur += (90 - cur) * 0.05
            setProgress(Math.min(cur, 90))
            if (cur < 89) raf.current = requestAnimationFrame(tick)
        }
        if (!reduce) raf.current = requestAnimationFrame(tick)

        const finish = window.setTimeout(
            () => {
                setProgress(100)
                window.setTimeout(() => setVisible(false), reduce ? 0 : 420)
            },
            reduce ? 250 : MIN_MS,
        )
        return () => {
            cancelAnimationFrame(raf.current)
            clearTimeout(finish)
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [runKey])

    // Allow other parts of the app to replay the splash (Page Loader preview demo).
    useEffect(() => {
        const onReplay = () => {
            setVisible(true)
            setRunKey((k) => k + 1)
        }
        window.addEventListener('app:replay-splash', onReplay)
        return () => window.removeEventListener('app:replay-splash', onReplay)
    }, [])

    return (
        <AnimatePresence>
            {visible && (
                <motion.div
                    key="app-splash"
                    initial={{opacity: 1}}
                    animate={{opacity: 1}}
                    exit={{opacity: 0}}
                    transition={{duration: DURATION.base, ease: EASE_OUT}}
                    className="fixed inset-0 z-[9999] flex flex-col items-center justify-center gap-6 bg-background"
                >
                    <motion.div
                        initial={reduce ? false : {opacity: 0, scale: 0.9, y: 6}}
                        animate={{opacity: 1, scale: 1, y: 0}}
                        transition={spring}
                    >
                        <SplashMark tagline />
                    </motion.div>

                    {style === 'branded' && (
                        <div className="flex w-56 flex-col items-center gap-2">
                            <div className="h-1.5 w-full overflow-hidden rounded-full bg-surface-muted">
                                <motion.div
                                    className="h-full rounded-full bg-primary"
                                    initial={{width: 0}}
                                    animate={{width: `${progress}%`}}
                                    transition={reduce ? {duration: 0} : spring}
                                />
                            </div>
                            <span className="font-data text-xs tabular-nums text-muted-foreground">
                                {Math.round(progress)}%
                            </span>
                        </div>
                    )}

                    {style === 'minimal' && (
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
                    )}

                    {style === 'playful' && (
                        <div className="flex items-center gap-1.5">
                            {[0, 1, 2].map((i) => (
                                <motion.span
                                    key={i}
                                    className="h-2.5 w-2.5 rounded-full bg-primary"
                                    animate={reduce ? undefined : {y: [0, -8, 0]}}
                                    transition={{
                                        duration: 0.6,
                                        repeat: Infinity,
                                        ease: 'easeInOut',
                                        delay: i * 0.15,
                                    }}
                                />
                            ))}
                        </div>
                    )}
                </motion.div>
            )}
        </AnimatePresence>
    )
}
