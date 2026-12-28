import type {ComponentPropsWithoutRef, ReactNode} from 'react'
import {motion} from 'motion/react'
import {X} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {springSnappy} from '@/lib/motion'
import {cn} from '@/lib/cn'

type Tone = 'neutral' | 'primary' | 'success' | 'warning' | 'danger' | 'info'
/** Visual treatment: tinted `soft` (default), high-contrast `solid`,
 *  border-only `outline`, or a surface chip with a leading status `dot`. */
export type BadgeVariant = 'soft' | 'solid' | 'outline' | 'dot'
export type BadgeSize = 'sm' | 'md' | 'lg'

const soft: Record<Tone, string> = {
    neutral: 'bg-surface-muted text-muted-foreground',
    primary: 'bg-primary/10 text-primary',
    success: 'bg-success/10 text-success',
    warning: 'bg-warning/10 text-warning',
    danger: 'bg-danger/10 text-danger',
    info: 'bg-info/10 text-info',
}

const solid: Record<Tone, string> = {
    neutral: 'bg-foreground text-background',
    primary: 'bg-primary text-primary-foreground',
    success: 'bg-success text-success-foreground',
    warning: 'bg-warning text-warning-foreground',
    danger: 'bg-danger text-danger-foreground',
    info: 'bg-info text-info-foreground',
}

const outline: Record<Tone, string> = {
    neutral: 'border border-border text-muted-foreground',
    primary: 'border border-primary/50 text-primary',
    success: 'border border-success/50 text-success',
    warning: 'border border-warning/50 text-warning',
    danger: 'border border-danger/50 text-danger',
    info: 'border border-info/50 text-info',
}

/** Dot chips sit on a bordered surface; the tone colors only the dot. */
const dotColor: Record<Tone, string> = {
    neutral: 'bg-muted-foreground',
    primary: 'bg-primary',
    success: 'bg-success',
    warning: 'bg-warning',
    danger: 'bg-danger',
    info: 'bg-info',
}

const variants: Record<Exclude<BadgeVariant, 'dot'>, Record<Tone, string>> = {soft, solid, outline}

const sizes: Record<BadgeSize, string> = {
    sm: 'px-2 py-px text-[11px] gap-1',
    md: 'px-2.5 py-0.5 text-xs gap-1.5',
    lg: 'px-3 py-1 text-sm gap-1.5',
}

const dotSizes: Record<BadgeSize, string> = {
    sm: 'h-1.5 w-1.5',
    md: 'h-1.5 w-1.5',
    lg: 'h-2 w-2',
}

interface BadgeProps extends Omit<ComponentPropsWithoutRef<typeof motion.span>, 'children'> {
    /** Narrowed from motion's `children` union so dot/remove render beside it. */
    children?: ReactNode
    tone?: Tone
    variant?: BadgeVariant
    size?: BadgeSize
    /** Renders a trailing × button — makes the badge a removable chip. */
    onRemove?: () => void
}

export function Badge({
    tone = 'neutral',
    variant = 'soft',
    size = 'md',
    onRemove,
    className,
    children,
    ...props
}: BadgeProps) {
    const {t} = useTranslation('common')
    const isDot = variant === 'dot'
    return (
        <motion.span
            whileHover={{scale: 1.05}}
            transition={springSnappy}
            className={cn(
                'inline-flex items-center rounded-full font-medium',
                sizes[size],
                isDot ? 'border border-border bg-surface text-foreground' : variants[variant][tone],
                className,
            )}
            {...props}
        >
            {isDot && <span className={cn('shrink-0 rounded-full', dotSizes[size], dotColor[tone])} />}
            {children}
            {onRemove && (
                <button
                    type="button"
                    onClick={onRemove}
                    aria-label={t('common:remove')}
                    className="-mr-0.5 rounded-full p-0.5 opacity-60 transition-opacity hover:opacity-100"
                >
                    <X className={size === 'lg' ? 'h-3.5 w-3.5' : 'h-3 w-3'} />
                </button>
            )}
        </motion.span>
    )
}
