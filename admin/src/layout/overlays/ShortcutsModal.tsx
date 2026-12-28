import {useEffect, useState} from 'react'
import {motion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {SheetModal} from '@/components/motion'
import {EASE_OUT} from '@/lib/motion'

interface Shortcut {
    keys: string[]
    labelKey: string
}

const groups: {titleKey: string; items: Shortcut[]}[] = [
    {
        titleKey: 'shortcutsGeneral',
        items: [
            {keys: ['⌘', 'K'], labelKey: 'shortcutSearch'},
            {keys: ['?'], labelKey: 'shortcutHelp'},
            {keys: ['Esc'], labelKey: 'shortcutClose'},
        ],
    },
]

/**
 * Keyboard-shortcuts cheatsheet. Opens on `?` (outside form fields) and on the
 * ProfileMenu "Keyboard shortcuts" row (via the `open-shortcuts` window event).
 * Uses the responsive SheetModal (bottom sheet on mobile).
 */
export function ShortcutsModal() {
    const {t} = useTranslation('common')
    const [open, setOpen] = useState(false)

    useEffect(() => {
        const onKey = (e: KeyboardEvent) => {
            const el = e.target as HTMLElement | null
            const typing = !!el && (/^(input|textarea|select)$/i.test(el.tagName) || el.isContentEditable)
            if (e.key === '?' && !typing) {
                e.preventDefault()
                setOpen(true)
            }
        }
        const onEvent = () => setOpen(true)
        window.addEventListener('keydown', onKey)
        window.addEventListener('open-shortcuts', onEvent)
        return () => {
            window.removeEventListener('keydown', onKey)
            window.removeEventListener('open-shortcuts', onEvent)
        }
    }, [])

    return (
        <SheetModal open={open} onClose={() => setOpen(false)} labelledBy="shortcuts-title">
            <div className="p-5">
                <h2 id="shortcuts-title" className="text-base font-semibold text-foreground">
                    {t('shortcutsTitle')}
                </h2>
                <p className="mt-0.5 text-sm text-muted-foreground">{t('shortcutsSubtitle')}</p>

                <div className="mt-4 space-y-4">
                    {groups.map((g) => (
                        <div key={g.titleKey}>
                            <p className="pb-1.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground/70">
                                {t(g.titleKey)}
                            </p>
                            <ul className="divide-y divide-border rounded-lg border border-border">
                                {g.items.map((s, i) => (
                                    <motion.li
                                        key={s.labelKey}
                                        initial={{opacity: 0, y: 8}}
                                        animate={{opacity: 1, y: 0}}
                                        transition={{duration: 0.22, ease: EASE_OUT, delay: 0.12 + i * 0.05}}
                                        className="flex items-center justify-between px-3 py-2.5"
                                    >
                                        <span className="text-sm text-foreground">{t(s.labelKey)}</span>
                                        <span className="flex items-center gap-1">
                                            {s.keys.map((k) => (
                                                <kbd
                                                    key={k}
                                                    className="min-w-6 rounded border border-border bg-surface-muted px-1.5 py-0.5 text-center text-[11px] font-medium text-muted-foreground"
                                                >
                                                    {k}
                                                </kbd>
                                            ))}
                                        </span>
                                    </motion.li>
                                ))}
                            </ul>
                        </div>
                    ))}
                </div>
            </div>
        </SheetModal>
    )
}
