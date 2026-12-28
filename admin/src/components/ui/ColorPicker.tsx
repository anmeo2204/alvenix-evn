import {HexColorInput, HexColorPicker} from 'react-colorful'
import {ChevronDown} from 'lucide-react'
import {Popover} from './Popover'
import {cn} from '@/lib/cn'

/** A pleasant default swatch palette (literal color values are intentional here). */
const DEFAULT_PRESETS = [
    '#0f172a',
    '#ef4444',
    '#f97316',
    '#f59e0b',
    '#22c55e',
    '#14b8a6',
    '#0ea5e9',
    '#6366f1',
    '#8b5cf6',
    '#ec4899',
]

export interface ColorPickerProps {
    value: string
    onChange: (hex: string) => void
    presets?: string[]
    disabled?: boolean
    id?: string
    'aria-label'?: string
    className?: string
}

/** Color picker built on react-colorful (MIT): saturation/hue area + hex field + preset swatches. */
export function ColorPicker({
    value,
    onChange,
    presets = DEFAULT_PRESETS,
    disabled,
    id,
    'aria-label': ariaLabel,
    className,
}: ColorPickerProps) {
    return (
        <Popover
            align="start"
            portal
            trigger={
                <button
                    type="button"
                    id={id}
                    disabled={disabled}
                    aria-label={ariaLabel}
                    className={cn(
                        'inline-flex h-10 items-center gap-2 rounded-lg border border-border bg-surface px-3 text-sm text-foreground transition-colors hover:border-muted-foreground/40',
                        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background',
                        'disabled:pointer-events-none disabled:opacity-50',
                        className,
                    )}
                >
                    <span
                        className="h-5 w-5 shrink-0 rounded-md border border-border"
                        style={{background: value}}
                    />
                    <span className="font-mono uppercase">{value}</span>
                    <ChevronDown className="h-4 w-4 text-muted-foreground" />
                </button>
            }
        >
            <div className="color-picker w-56 space-y-3 p-1">
                <HexColorPicker color={value} onChange={onChange} />
                <div className="flex items-center gap-2">
                    <span
                        className="h-8 w-8 shrink-0 rounded-md border border-border"
                        style={{background: value}}
                    />
                    <span className="flex h-9 flex-1 items-center rounded-lg border border-border bg-surface px-2 text-sm text-foreground focus-within:ring-2 focus-within:ring-ring">
                        <span className="text-muted-foreground">#</span>
                        <HexColorInput
                            color={value}
                            onChange={onChange}
                            aria-label={ariaLabel}
                            className="w-full bg-transparent font-mono uppercase text-foreground focus:outline-none"
                        />
                    </span>
                </div>
                <div className="grid grid-cols-5 gap-2 border-t border-border pt-3">
                    {presets.map((c) => (
                        <button
                            key={c}
                            type="button"
                            aria-label={c}
                            onClick={() => onChange(c)}
                            style={{background: c}}
                            className={cn(
                                'h-7 w-7 rounded-md border transition-transform hover:scale-110',
                                value.toLowerCase() === c.toLowerCase()
                                    ? 'border-foreground ring-2 ring-ring'
                                    : 'border-border',
                            )}
                        />
                    ))}
                </div>
            </div>
        </Popover>
    )
}
