import {useCallback, useState} from 'react'
import {AnimatePresence, motion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {Check, Palette} from 'lucide-react'
import {Button, useToast} from '@/components/ui'
import {useDismiss} from '@/hooks/useDismiss'
import {useLayout, SKINS, type Skin} from '@/context/LayoutContext'
import {popUp, staggerContainer, staggerItem} from '@/lib/motion'
import {trackHeaderAction, trackSettingsChange} from '@/lib/analytics'
import {cn} from '@/lib/cn'

const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

/**
 * Header "design system" switcher — a redesigned dropdown that swaps the app's
 * visual design (skin) live. Each option shows a real per-skin colour swatch
 * (rendered inside a `data-skin` scope so it pulls that skin's actual tokens).
 */
export function DesignSystemMenu() {
    const {t} = useTranslation(['header', 'customizer'])
    const {skin, setSkin} = useLayout()
    const {toast} = useToast()
    const [open, setOpen] = useState(false)
    const close = useCallback(() => setOpen(false), [])
    const ref = useDismiss<HTMLDivElement>(open, close)

    function pick(id: Skin) {
        trackSettingsChange('skin', id)
        setSkin(id)
        setOpen(false)
        toast({
            title: t(`customizer:skin${cap(id)}Label`),
            description: t('header:designSystemApplied'),
            tone: 'success',
        })
    }

    return (
        <div ref={ref} className="relative">
            <Button
                variant="ghost"
                size="icon"
                onClick={() => {
                    if (!open) trackHeaderAction('open_design_system')
                    setOpen((o) => !o)
                }}
                aria-label={t('header:designSystem')}
                aria-expanded={open}
            >
                <Palette className="h-5 w-5" />
            </Button>

            <AnimatePresence>
                {open && (
                    <motion.div
                        variants={popUp}
                        initial="hidden"
                        animate="visible"
                        exit="exit"
                        role="menu"
                        className="absolute right-0 top-full z-50 mt-2 w-[30rem] max-w-[calc(100vw-2rem)] origin-top-right rounded-xl border border-border bg-surface p-3 shadow-2xl"
                    >
                        <p className="px-1 pb-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground/70">
                            {t('header:designSystem')}
                        </p>
                        <motion.div
                            variants={staggerContainer}
                            initial="hidden"
                            animate="visible"
                            className="grid grid-cols-3 gap-2"
                        >
                            {SKINS.map((id) => {
                                const active = skin === id
                                return (
                                    <motion.button
                                        key={id}
                                        variants={staggerItem}
                                        onClick={() => pick(id)}
                                        role="menuitemradio"
                                        aria-checked={active}
                                        className={cn(
                                            'rounded-lg border p-2 text-left transition-colors',
                                            active
                                                ? 'border-primary ring-1 ring-primary'
                                                : 'border-border hover:bg-surface-muted',
                                        )}
                                    >
                                        {/* Real per-skin swatch — data-skin re-scopes the tokens. */}
                                        <span
                                            data-skin={id}
                                            className="mb-2 flex h-8 items-stretch gap-1 overflow-hidden rounded-md border border-border bg-background p-1"
                                        >
                                            <span className="flex-1 rounded-sm bg-primary" />
                                            <span className="w-2 rounded-sm bg-success" />
                                            <span className="w-2 rounded-sm bg-warning" />
                                            <span className="w-2 rounded-sm bg-surface-muted" />
                                        </span>
                                        <span className="flex items-center justify-between gap-1">
                                            <span
                                                className={cn(
                                                    'truncate text-xs font-semibold',
                                                    active ? 'text-primary' : 'text-foreground',
                                                )}
                                            >
                                                {t(`customizer:skin${cap(id)}Label`)}
                                            </span>
                                            {active && (
                                                <Check className="h-3.5 w-3.5 shrink-0 text-primary" />
                                            )}
                                        </span>
                                        <span className="block truncate text-[11px] text-muted-foreground">
                                            {t(`customizer:skin${cap(id)}Hint`)}
                                        </span>
                                    </motion.button>
                                )
                            })}
                        </motion.div>
                    </motion.div>
                )}
            </AnimatePresence>
        </div>
    )
}
