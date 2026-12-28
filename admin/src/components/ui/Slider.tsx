import {cn} from '@/lib/cn'

export interface SliderProps {
    value: number
    onChange: (value: number) => void
    min?: number
    max?: number
    step?: number
    disabled?: boolean
    /** Show the current value to the right of the track. */
    showValue?: boolean
    /** Format the shown value (e.g. add "%", "$"). */
    formatValue?: (value: number) => string
    id?: string
    className?: string
    'aria-label'?: string
}

/**
 * Range slider — a native `<input type=range>` (keyboard + a11y) with a token-filled track
 * (computed gradient) and a styled thumb. Re-skins via the raw `--primary` / `--border` vars.
 */
export function Slider({
    value,
    onChange,
    min = 0,
    max = 100,
    step = 1,
    disabled,
    showValue,
    formatValue,
    id,
    className,
    'aria-label': ariaLabel,
}: SliderProps) {
    const pct = max === min ? 0 : ((value - min) / (max - min)) * 100
    return (
        <div className={cn('flex items-center gap-3', className)}>
            <input
                id={id}
                type="range"
                min={min}
                max={max}
                step={step}
                value={value}
                disabled={disabled}
                aria-label={ariaLabel}
                onChange={(e) => onChange(Number(e.target.value))}
                style={{
                    background: `linear-gradient(to right, var(--primary) 0%, var(--primary) ${pct}%, var(--border) ${pct}%, var(--border) 100%)`,
                }}
                className={cn(
                    'h-2 w-full cursor-pointer appearance-none rounded-full outline-none transition-opacity',
                    'focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background',
                    'disabled:pointer-events-none disabled:opacity-50',
                    // WebKit thumb
                    '[&::-webkit-slider-thumb]:h-4 [&::-webkit-slider-thumb]:w-4 [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:rounded-full [&::-webkit-slider-thumb]:border-2 [&::-webkit-slider-thumb]:border-surface [&::-webkit-slider-thumb]:bg-primary [&::-webkit-slider-thumb]:shadow',
                    // Firefox thumb
                    '[&::-moz-range-thumb]:h-4 [&::-moz-range-thumb]:w-4 [&::-moz-range-thumb]:rounded-full [&::-moz-range-thumb]:border-2 [&::-moz-range-thumb]:border-surface [&::-moz-range-thumb]:bg-primary',
                )}
            />
            {showValue && (
                <span className="w-12 shrink-0 text-right text-sm font-medium text-foreground">
                    {formatValue ? formatValue(value) : value}
                </span>
            )}
        </div>
    )
}
