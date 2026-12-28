import {useEffect, useRef, useState} from 'react'
import {AnimatePresence, motion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {Check} from 'lucide-react'
import {Button} from '@/components/ui'
import {useLanguage} from '@/hooks/useLanguage'
import {trackHeaderAction, trackSettingsChange} from '@/lib/analytics'
import {popUp} from '@/lib/motion'
import {cn} from '@/lib/cn'

/** Header globe dropdown — pick the UI language. Mirrors the popover pattern. */
export function LanguageMenu() {
    const {t} = useTranslation('header')
    const {code, language, languages, setLanguage} = useLanguage()
    const [open, setOpen] = useState(false)
    const ref = useRef<HTMLDivElement>(null)

    useEffect(() => {
        if (!open) return
        const onDown = (e: MouseEvent) => {
            if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false)
        }
        const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
        document.addEventListener('mousedown', onDown)
        document.addEventListener('keydown', onKey)
        return () => {
            document.removeEventListener('mousedown', onDown)
            document.removeEventListener('keydown', onKey)
        }
    }, [open])

    return (
        <div ref={ref} className="relative">
            <Button
                variant="ghost"
                size="icon"
                onClick={() => {
                    if (!open) trackHeaderAction('open_language')
                    setOpen((o) => !o)
                }}
                aria-label={t('header:language')}
                aria-haspopup="menu"
                aria-expanded={open}
            >
                <img
                    src={language.flag}
                    alt=""
                    className="h-4 w-5 rounded-sm object-cover ring-1 ring-border"
                />
            </Button>

            <AnimatePresence>
                {open && (
                    <motion.div
                        variants={popUp}
                        initial="hidden"
                        animate="visible"
                        exit="exit"
                        className={cn(
                            'z-50 overflow-hidden rounded-xl border border-border bg-surface p-2 shadow-2xl',
                            // Mobile: the 22rem panel anchored to this mid-header trigger runs off the
                            // left edge, so pin it under the header and span the viewport instead.
                            'fixed inset-x-2 top-[4.5rem] origin-top',
                            // sm+: anchor to the trigger — there's room for the fixed-width popover.
                            'sm:absolute sm:inset-x-auto sm:right-0 sm:top-full sm:mt-2 sm:w-[22rem] sm:origin-top-right',
                        )}
                    >
                        <p className="px-2 pb-2 pt-1 text-xs font-semibold uppercase tracking-wide text-muted-foreground">
                            {t('header:language')}
                        </p>
                        <ul role="menu" className="grid grid-cols-2 gap-1">
                            {languages.map((l) => {
                                const active = l.code === code
                                return (
                                    <li key={l.code} role="none">
                                        <button
                                            role="menuitemradio"
                                            aria-checked={active}
                                            onClick={() => {
                                                trackSettingsChange('language', l.code)
                                                setLanguage(l.code)
                                                setOpen(false)
                                            }}
                                            className={cn(
                                                'flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm transition-colors',
                                                active
                                                    ? 'bg-primary/10 font-semibold text-foreground'
                                                    : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground',
                                            )}
                                        >
                                            <img
                                                src={l.flag}
                                                alt=""
                                                className="h-5 w-6 shrink-0 rounded-sm object-cover ring-1 ring-border"
                                            />
                                            <span className="flex min-w-0 flex-1 flex-col leading-tight">
                                                <span className="truncate">{l.native}</span>
                                                {l.native !== l.label && (
                                                    <span className="truncate text-xs font-normal text-muted-foreground">
                                                        {l.label}
                                                    </span>
                                                )}
                                            </span>
                                            {active && <Check className="h-4 w-4 shrink-0 text-primary" />}
                                        </button>
                                    </li>
                                )
                            })}
                        </ul>
                    </motion.div>
                )}
            </AnimatePresence>
        </div>
    )
}
