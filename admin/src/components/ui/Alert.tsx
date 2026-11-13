import type {ReactNode} from 'react'
import {AlertCircle, CheckCircle2, Info, X, XCircle} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {cn} from '@/lib/cn'

type Tone = 'info' | 'success' | 'warning' | 'danger'
/** Visual treatment: tinted `soft` (default), high-contrast `solid`,
 *  border-only `outline`, or surface card with a left `accent` bar. */
export type AlertVariant = 'soft' | 'solid' | 'outline' | 'accent'

const toneIcons: Record<Tone, typeof Info> = {
    info: Info,
    success: CheckCircle2,
    warning: AlertCircle,
    danger: XCircle,
}

/** Wrapper classes per variant × tone. Body/title colors adapt per variant below. */
const variantTones: Record<AlertVariant, Record<Tone, string>> = {
    soft: {
        info: 'rounded-xl border border-info/30 bg-info/10 text-info',
        success: 'rounded-xl border border-success/30 bg-success/10 text-success',
        warning: 'rounded-xl border border-warning/30 bg-warning/10 text-warning',
        danger: 'rounded-xl border border-danger/30 bg-danger/10 text-danger',
    },
    solid: {
        info: 'rounded-xl bg-info text-info-foreground shadow-sm',
        success: 'rounded-xl bg-success text-success-foreground shadow-sm',
        warning: 'rounded-xl bg-warning text-warning-foreground shadow-sm',
        danger: 'rounded-xl bg-danger text-danger-foreground shadow-sm',
    },
    outline: {
        info: 'rounded-xl border border-info/50 bg-surface text-info',
        success: 'rounded-xl border border-success/50 bg-surface text-success',
        warning: 'rounded-xl border border-warning/50 bg-surface text-warning',
        danger: 'rounded-xl border border-danger/50 bg-surface text-danger',
    },
    accent: {
        info: 'rounded-lg border border-border border-l-4 border-l-info bg-surface text-info shadow-sm',
        success:
            'rounded-lg border border-border border-l-4 border-l-success bg-surface text-success shadow-sm',
        warning:
            'rounded-lg border border-border border-l-4 border-l-warning bg-surface text-warning shadow-sm',
        danger: 'rounded-lg border border-border border-l-4 border-l-danger bg-surface text-danger shadow-sm',
    },
}

export interface AlertProps {
    tone?: Tone
    variant?: AlertVariant
    title?: ReactNode
    children?: ReactNode
    /** Replace the tone's default leading icon (pass `null` to hide it). */
    icon?: ReactNode
    /** Right/below action slot — e.g. small Buttons. */
    action?: ReactNode
    /** Show a close button; calls `onClose`. */
    onClose?: () => void
    className?: string
}

export function Alert({
    tone = 'info',
    variant = 'soft',
    title,
    children,
    icon,
    action,
    onClose,
    className,
}: AlertProps) {
    const {t} = useTranslation('common')
    const DefaultIcon = toneIcons[tone]
    const solid = variant === 'solid'
    return (
        <div role="alert" className={cn('flex gap-3 p-4', variantTones[variant][tone], className)}>
            {icon !== null && (
                <span className="mt-0.5 shrink-0 [&>svg]:h-5 [&>svg]:w-5">
                    {icon ?? <DefaultIcon className="h-5 w-5" />}
                </span>
            )}
            <div className="min-w-0 flex-1">
                {title && <p className="text-sm font-semibold">{title}</p>}
                {children && (
                    <div className={cn('text-sm', solid ? 'text-current/85' : 'text-foreground/80')}>
                        {children}
                    </div>
                )}
                {action && <div className="mt-3 flex flex-wrap items-center gap-2">{action}</div>}
            </div>
            {onClose && (
                <button
                    type="button"
                    onClick={onClose}
                    aria-label={t('common:dismiss')}
                    className="-mr-1 -mt-1 shrink-0 rounded-lg p-1 opacity-70 transition-opacity hover:opacity-100"
                >
                    <X className="h-4 w-4" />
                </button>
            )}
        </div>
    )
}
