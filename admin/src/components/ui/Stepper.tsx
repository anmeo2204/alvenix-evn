import {Check} from 'lucide-react'
import {cn} from '@/lib/cn'

export interface StepperStep {
    label: string
    description?: string
}

export interface StepperProps {
    steps: StepperStep[]
    /** Zero-based index of the active step. */
    current: number
    /** If set, completed/active steps become clickable. */
    onStepClick?: (index: number) => void
    /** When true (default), only completed/current steps are clickable; false = any step (non-linear wizard). */
    linear?: boolean
    className?: string
}

/** Horizontal step indicator (done / current / upcoming) with connector lines. Drives a wizard. */
export function Stepper({steps, current, onStepClick, linear = true, className}: StepperProps) {
    return (
        <ol className={cn('flex items-center', className)}>
            {steps.map((s, i) => {
                const done = i < current
                const active = i === current
                const clickable = !!onStepClick && (linear ? i <= current : true)
                return (
                    <li key={i} className={cn('flex items-center', i < steps.length - 1 && 'flex-1')}>
                        <button
                            type="button"
                            disabled={!clickable}
                            onClick={() => clickable && onStepClick?.(i)}
                            className={cn('flex items-center gap-2.5', clickable && 'cursor-pointer')}
                        >
                            <span
                                className={cn(
                                    'flex h-8 w-8 shrink-0 items-center justify-center rounded-full border text-sm font-semibold transition-colors',
                                    done
                                        ? 'border-primary bg-primary text-primary-foreground'
                                        : active
                                          ? 'border-primary text-primary'
                                          : 'border-border text-muted-foreground',
                                )}
                            >
                                {done ? <Check className="h-4 w-4" /> : i + 1}
                            </span>
                            <span className="hidden text-left sm:block">
                                <span
                                    className={cn(
                                        'block text-sm font-medium',
                                        done || active ? 'text-foreground' : 'text-muted-foreground',
                                    )}
                                >
                                    {s.label}
                                </span>
                                {s.description && (
                                    <span className="block text-xs text-muted-foreground">
                                        {s.description}
                                    </span>
                                )}
                            </span>
                        </button>
                        {i < steps.length - 1 && (
                            <span className={cn('mx-3 h-px flex-1', done ? 'bg-primary' : 'bg-border')} />
                        )}
                    </li>
                )
            })}
        </ol>
    )
}
