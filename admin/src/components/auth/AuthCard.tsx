import {useEffect, type ReactNode} from 'react'
import {motion, useAnimationControls, useReducedMotion} from 'motion/react'
import {SplashMark} from '@/components/loading/SplashMark'
import {FadeIn} from '@/components/motion'
import {cn} from '@/lib/cn'

interface AuthCardProps {
    title: string
    subtitle?: ReactNode
    children: ReactNode
    footer?: ReactNode
    /** Show the brand lockup above the title (centered/hero variants + mobile). */
    brand?: boolean
    /** Iconographic header medallion (focus variant) — centers the header when set. */
    icon?: ReactNode
    /** Increment to trigger a shake (e.g. on a failed submit). Reduced-motion safe. */
    shakeNonce?: number
    /** Drop the card chrome (border/bg/shadow/padding/max-width) — for embedding inside another
     *  container, e.g. the two-pane V2 hero card, which supplies its own frame + padding. */
    bare?: boolean
    className?: string
}

/** The form container for every auth screen: optional brand, title/subtitle, form, footer. */
export function AuthCard({
    title,
    subtitle,
    children,
    footer,
    brand,
    icon,
    shakeNonce,
    bare,
    className,
}: AuthCardProps) {
    const controls = useAnimationControls()
    const reduce = useReducedMotion()

    useEffect(() => {
        if (shakeNonce && !reduce) {
            controls.start({x: [0, -9, 9, -6, 6, 0], transition: {duration: 0.4}})
        }
    }, [shakeNonce, reduce, controls])

    return (
        <FadeIn className={cn('w-full', bare ? '' : 'max-w-md', className)}>
            <motion.div
                animate={controls}
                className={cn(
                    !bare &&
                        'rounded-2xl border border-border bg-surface p-6 shadow-xl shadow-foreground/5 sm:p-8',
                )}
            >
                {brand && (
                    <div className="mb-6 flex justify-center">
                        <SplashMark />
                    </div>
                )}
                {icon && <div className="mb-5 flex justify-center">{icon}</div>}
                <h1
                    className={cn('text-2xl font-bold tracking-tight text-foreground', icon && 'text-center')}
                >
                    {title}
                </h1>
                {subtitle && (
                    <p className={cn('mt-1.5 text-sm text-muted-foreground', icon && 'text-center')}>
                        {subtitle}
                    </p>
                )}
                <div className="mt-6">{children}</div>
                {footer && <div className="mt-6 text-center text-sm text-muted-foreground">{footer}</div>}
            </motion.div>
        </FadeIn>
    )
}
