import {useState} from 'react'
import {createPortal} from 'react-dom'
import {AnimatePresence, motion, useReducedMotion} from 'motion/react'
import {AlertTriangle, Bell, CheckCircle2, Info, X, XCircle} from 'lucide-react'
import type {LucideIcon} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {spring} from '@/lib/motion'
import {cn} from '@/lib/cn'
import {useLayout} from '@/context/LayoutContext'
import {useToastList, type Toast, type ToastTone} from './ToastProvider'

export type ToastPosition = 'center' | 'top-center' | 'top-right' | 'bottom-left' | 'bottom-right'

const toneIcon: Record<ToastTone, LucideIcon> = {
    neutral: Bell,
    success: CheckCircle2,
    warning: AlertTriangle,
    danger: XCircle,
    info: Info,
}

const toneAccent: Record<ToastTone, string> = {
    neutral: 'bg-surface-muted text-muted-foreground',
    success: 'bg-success/10 text-success',
    warning: 'bg-warning/10 text-warning',
    danger: 'bg-danger/10 text-danger',
    info: 'bg-info/10 text-info',
}

/** Tone-filled card for `variant: 'solid'` — on-color text via the *-foreground tokens. */
const toneSolid: Record<ToastTone, string> = {
    neutral: 'bg-foreground text-background',
    success: 'bg-success text-success-foreground',
    warning: 'bg-warning text-warning-foreground',
    danger: 'bg-danger text-danger-foreground',
    info: 'bg-info text-info-foreground',
}

/** Left edge bar (`variant: 'accent'`) + countdown bar color. */
const toneBar: Record<ToastTone, string> = {
    neutral: 'bg-muted-foreground',
    success: 'bg-success',
    warning: 'bg-warning',
    danger: 'bg-danger',
    info: 'bg-info',
}

const positionClass: Record<ToastPosition, string> = {
    center: 'top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 items-center',
    'top-center': 'top-4 left-1/2 -translate-x-1/2 items-center',
    'top-right': 'top-4 right-4 items-end',
    'bottom-left': 'bottom-4 left-4 items-start',
    'bottom-right': 'bottom-4 right-4 items-end',
}

/**
 * Toast stack. Free reimplementation of Motion+'s locked `react-toast-stack`:
 * collapsed, the cards recede behind the newest with a scale/translate "3D" stack
 * (`react-notifications-stack` technique); hovering spreads them to a readable
 * column. Reduced motion → always spread. `position` defaults to top-center; pass
 * `top-right` / `bottom-left` / `bottom-right` to relocate.
 */
export function Toaster({position}: {position?: ToastPosition} = {}) {
    const {toasts, dismiss} = useToastList()
    const {config} = useLayout()
    const [expanded, setExpanded] = useState(false)
    const reduce = useReducedMotion()
    const spread = expanded || !!reduce
    // Position comes from layout settings (config.toastPosition); an explicit prop overrides.
    const pos = position ?? config.toastPosition
    // 'center' + 'top-*' stack downward (behind cards recede +y); 'bottom-*' upward.
    const isTop = pos === 'center' || pos.startsWith('top')
    const isLeft = pos.endsWith('left')

    // Newest first so it sits at the stack front (top of column / bottom of reverse column).
    const ordered = [...toasts].reverse()

    return createPortal(
        <div
            className={cn(
                'pointer-events-none fixed z-[100] flex w-[22rem] max-w-[calc(100vw-2rem)]',
                isTop ? 'flex-col' : 'flex-col-reverse',
                positionClass[pos],
            )}
            onMouseEnter={() => setExpanded(true)}
            onMouseLeave={() => setExpanded(false)}
        >
            <AnimatePresence initial={false}>
                {ordered.map((t, i) => (
                    <ToastCard
                        key={t.id}
                        toast={t}
                        index={i}
                        spread={spread}
                        isTop={isTop}
                        isLeft={isLeft}
                        onDismiss={() => dismiss(t.id)}
                    />
                ))}
            </AnimatePresence>
        </div>,
        document.body,
    )
}

function ToastCard({
    toast,
    index,
    spread,
    isTop,
    isLeft,
    onDismiss,
}: {
    toast: Toast
    index: number
    spread: boolean
    isTop: boolean
    isLeft: boolean
    onDismiss: () => void
}) {
    const {t} = useTranslation('common')
    const Icon = toneIcon[toast.tone]
    const behind = index > 0
    const depth = Math.min(index, 3)
    // Collapsed: cards recede away from the screen edge they're anchored to. Behind cards
    // anchor to the front card's FAR edge (bottom for top stacks, top for bottom stacks) so
    // the peeking edges step evenly even when the toasts have different heights.
    const stackY = isTop ? depth * 12 : -depth * 12
    const reduce = useReducedMotion()
    const solid = toast.variant === 'solid'
    const accent = toast.variant === 'accent'
    const showProgress = !!toast.progress && toast.duration > 0 && !reduce

    return (
        <motion.div
            layout
            initial={{opacity: 0, y: isTop ? -20 : 20, scale: 0.9}}
            animate={{
                opacity: !spread && index > 2 ? 0 : 1,
                scale: spread ? 1 : 1 - depth * 0.05,
                y: spread ? 0 : stackY,
            }}
            exit={{opacity: 0, scale: 0.9, x: isLeft ? -24 : 24, transition: {duration: 0.2}}}
            transition={spring}
            style={{zIndex: 50 - index}}
            className={cn(
                'pointer-events-auto w-full overflow-hidden rounded-xl p-3.5 pr-9 text-left shadow-lg',
                solid ? toneSolid[toast.tone] : 'border border-border bg-surface',
                accent && 'pl-4.5',
                spread
                    ? 'relative mb-2'
                    : behind
                      ? cn('absolute inset-x-0', isTop ? 'bottom-0' : 'top-0')
                      : 'relative',
            )}
        >
            {accent && (
                <span className={cn('absolute inset-y-0 left-0 w-1', toneBar[toast.tone])} aria-hidden />
            )}
            <div className="flex items-center gap-3">
                {toast.icon ? (
                    <span className="shrink-0">{toast.icon}</span>
                ) : solid ? (
                    <Icon className="h-5 w-5 shrink-0 text-current" />
                ) : (
                    <span
                        className={cn(
                            'flex h-8 w-8 shrink-0 items-center justify-center rounded-lg',
                            toneAccent[toast.tone],
                        )}
                    >
                        <Icon className="h-[18px] w-[18px]" />
                    </span>
                )}
                <div className="min-w-0 flex-1 pr-5">
                    <p
                        className={cn(
                            'break-words text-sm font-semibold',
                            solid ? 'text-current' : 'text-foreground',
                        )}
                    >
                        {toast.title}
                    </p>
                    {toast.description && (
                        <p
                            className={cn(
                                'mt-0.5 break-words text-xs',
                                solid ? 'text-current/80' : 'text-muted-foreground',
                            )}
                        >
                            {toast.description}
                        </p>
                    )}
                </div>
                {toast.action && (
                    <button
                        type="button"
                        onClick={() => {
                            toast.action?.onClick()
                            onDismiss()
                        }}
                        className={cn(
                            'shrink-0 rounded-lg px-2.5 py-1.5 text-xs font-semibold transition-colors',
                            solid
                                ? 'bg-current/15 text-current hover:bg-current/25'
                                : 'bg-primary/10 text-primary hover:bg-primary/15',
                        )}
                    >
                        {toast.action.label}
                    </button>
                )}
            </div>
            <button
                onClick={onDismiss}
                aria-label={t('common:dismiss')}
                className={cn(
                    'absolute right-1.5 top-1.5 rounded-md p-1 transition-colors',
                    solid
                        ? 'text-current/70 hover:bg-current/15 hover:text-current'
                        : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground',
                )}
            >
                <X className="h-3.5 w-3.5" />
            </button>
            {showProgress && (
                <motion.span
                    initial={{width: '100%'}}
                    animate={{width: '0%'}}
                    transition={{duration: toast.duration / 1000, ease: 'linear'}}
                    className={cn(
                        'absolute bottom-0 left-0 h-0.5',
                        solid ? 'bg-current/40' : toneBar[toast.tone],
                    )}
                    aria-hidden
                />
            )}
        </motion.div>
    )
}
