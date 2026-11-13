import type {ReactNode} from 'react'
import {cn} from '@/lib/cn'

export interface ToggleOption {
    value: string
    label: ReactNode
    icon?: ReactNode
}

interface BaseProps {
    options: ToggleOption[]
    size?: 'sm' | 'md'
    className?: string
    'aria-label'?: string
}

interface SingleProps extends BaseProps {
    multiple?: false
    value: string
    onChange: (value: string) => void
}
interface MultiProps extends BaseProps {
    multiple: true
    value: string[]
    onChange: (value: string[]) => void
}

export type ToggleGroupProps = SingleProps | MultiProps

/** Segmented / toggle button group — single-select (default) or `multiple`. Labels are pre-rendered
 *  (i18n-agnostic). New component; leaves the customizer-bound `OptionPills` untouched. */
export function ToggleGroup(props: ToggleGroupProps) {
    const {options, size = 'md', className} = props
    const isActive = (v: string) => (props.multiple ? props.value.includes(v) : props.value === v)
    const toggle = (v: string) => {
        if (props.multiple) {
            const set = new Set(props.value)
            set.has(v) ? set.delete(v) : set.add(v)
            props.onChange(Array.from(set))
        } else {
            props.onChange(v)
        }
    }
    const pad = size === 'sm' ? 'px-2.5 py-1 text-xs' : 'px-3 py-1.5 text-sm'

    return (
        <div
            role="group"
            aria-label={props['aria-label']}
            className={cn(
                'inline-flex flex-wrap gap-1 rounded-lg border border-border bg-surface-muted p-1',
                className,
            )}
        >
            {options.map((o) => (
                <button
                    key={o.value}
                    type="button"
                    aria-pressed={isActive(o.value)}
                    onClick={() => toggle(o.value)}
                    className={cn(
                        'inline-flex items-center gap-1.5 rounded-md font-medium transition-colors',
                        pad,
                        isActive(o.value)
                            ? 'bg-surface text-foreground shadow-sm'
                            : 'text-muted-foreground hover:text-foreground',
                    )}
                >
                    {o.icon}
                    {o.label}
                </button>
            ))}
        </div>
    )
}
