import {createContext, forwardRef, useContext, type ReactNode} from 'react'
import {motion, type HTMLMotionProps} from 'motion/react'
import {Loader2} from 'lucide-react'
import {springSnappy} from '@/lib/motion'
import {cn} from '@/lib/cn'

type Variant = 'primary' | 'secondary' | 'outline' | 'ghost' | 'soft' | 'gradient' | 'danger' | 'solid'
/** Status color for the tone-aware `solid` / `soft` variants (mirrors Badge/Alert tones). */
type Tone = 'primary' | 'success' | 'warning' | 'danger' | 'info'
type Size = 'xs' | 'sm' | 'md' | 'lg' | 'icon-sm' | 'icon' | 'icon-lg'

// Tone × variant lives here (not in per-page className recipes) so status buttons are centralized
// and can't re-introduce the ghost-hover grey leak. `primary` keeps its dedicated hover token;
// the other tones darken via `hover:brightness-90` (there are no `--<tone>-hover` tokens) while
// keeping their fill — so hover never falls back to a surface color.
const solidTone: Record<Tone, string> = {
    primary: 'bg-primary text-primary-foreground hover:bg-primary-hover shadow-sm',
    success: 'bg-success text-success-foreground hover:brightness-90 shadow-sm',
    warning: 'bg-warning text-warning-foreground hover:brightness-90 shadow-sm',
    danger: 'bg-danger text-danger-foreground hover:brightness-90 shadow-sm',
    info: 'bg-info text-info-foreground hover:brightness-90 shadow-sm',
}
const softTone: Record<Tone, string> = {
    primary: 'bg-primary/10 text-primary hover:bg-primary/15',
    success: 'bg-success/10 text-success hover:bg-success/15',
    warning: 'bg-warning/10 text-warning hover:bg-warning/15',
    danger: 'bg-danger/10 text-danger hover:bg-danger/15',
    info: 'bg-info/10 text-info hover:bg-info/15',
}
/** Structure-only variants (color is fixed, tone doesn't apply). */
const structuralVariants: Record<'secondary' | 'outline' | 'ghost' | 'gradient', string> = {
    secondary: 'bg-surface-muted text-foreground hover:bg-border',
    outline: 'border border-border bg-surface text-foreground hover:bg-surface-muted',
    ghost: 'text-foreground hover:bg-surface-muted',
    gradient:
        'bg-gradient-to-br from-primary via-primary to-primary-hover text-primary-foreground shadow-sm hover:opacity-95',
}

function variantClass(variant: Variant, tone: Tone): string {
    switch (variant) {
        case 'solid':
            return solidTone[tone]
        case 'soft':
            return softTone[tone]
        case 'primary':
            return solidTone.primary
        case 'danger':
            return solidTone.danger
        default:
            return structuralVariants[variant]
    }
}

const sizes: Record<Size, string> = {
    xs: 'h-7 px-2.5 text-xs gap-1',
    sm: 'h-8 px-3 text-xs gap-1.5',
    md: 'h-10 px-4 text-sm gap-2',
    lg: 'h-11 px-6 text-sm gap-2',
    'icon-sm': 'h-8 w-8',
    icon: 'h-10 w-10',
    'icon-lg': 'h-11 w-11',
}

/** Spinner size follows the button's text/height scale. */
const spinnerSizes: Record<Size, string> = {
    xs: 'h-3 w-3',
    sm: 'h-3.5 w-3.5',
    md: 'h-4 w-4',
    lg: 'h-4 w-4',
    'icon-sm': 'h-3.5 w-3.5',
    icon: 'h-4 w-4',
    'icon-lg': 'h-4 w-4',
}

/**
 * Lets a container set the default size for the Buttons inside it without each
 * button passing `size`. Page-header actions wrap their slot with size="sm".
 * An explicit `size` prop on a Button always wins.
 */
const ButtonSizeContext = createContext<Size | undefined>(undefined)

export function ButtonSizeProvider({size, children}: {size: Size; children: ReactNode}) {
    return <ButtonSizeContext.Provider value={size}>{children}</ButtonSizeContext.Provider>
}

export interface ButtonProps extends Omit<HTMLMotionProps<'button'>, 'children'> {
    /** Narrowed from motion's `children` union so the spinner can render beside it. */
    children?: ReactNode
    variant?: Variant
    /** Status color for `solid` / `soft` variants (ignored by structural variants). */
    tone?: Tone
    size?: Size
    /** Fully rounded (capsule) shape. */
    pill?: boolean
    /** Shows a spinner and disables the button; children stay rendered so width holds. */
    loading?: boolean
}

export const Button = forwardRef<HTMLButtonElement, ButtonProps>(
    (
        {
            className,
            variant = 'primary',
            tone = 'primary',
            size,
            pill = false,
            loading = false,
            children,
            disabled,
            ...props
        },
        ref,
    ) => {
        const ctxSize = useContext(ButtonSizeContext)
        const resolved = size ?? ctxSize ?? 'md'
        return (
            <motion.button
                ref={ref}
                whileHover={{scale: 1.02}}
                whileTap={{scale: 0.97}}
                transition={springSnappy}
                disabled={disabled || loading}
                className={cn(
                    'inline-flex items-center justify-center rounded-lg font-medium transition-colors',
                    'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background',
                    'disabled:pointer-events-none disabled:opacity-50',
                    variantClass(variant, tone),
                    sizes[resolved],
                    pill && 'rounded-full',
                    className,
                )}
                {...props}
            >
                {loading && <Loader2 className={cn('animate-spin', spinnerSizes[resolved])} aria-hidden />}
                {children}
            </motion.button>
        )
    },
)
Button.displayName = 'Button'
