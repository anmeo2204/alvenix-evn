import {useTranslation} from 'react-i18next'
import {cn} from '@/lib/cn'

interface OptionPillsProps<T extends string> {
    /** Section label. */
    label: string
    /** `{id, key}` options; `key` resolves in the `customizer` i18n namespace. */
    options: readonly {id: T; key: string}[]
    value: T
    onChange: (id: T) => void
    /** Outer wrapper classes (spacing differs between the dense panel and the full page). */
    className?: string
    /** Pill-container layout classes (e.g. `grid grid-cols-2` vs `mt-2 flex flex-wrap`). */
    groupClassName?: string
    /** Extra per-pill classes (e.g. horizontal padding density). */
    pillClassName?: string
}

/**
 * A labelled group of single-select "pill" buttons — the shared control behind the Layout
 * Customizer panel and the Layout Settings page pickers (toast position, page transition, page
 * loader, splash frequency). Layout/padding come in via className props so both hosts render
 * identically to their hand-written originals.
 */
export function OptionPills<T extends string>({
    label,
    options,
    value,
    onChange,
    className,
    groupClassName,
    pillClassName,
}: OptionPillsProps<T>) {
    const {t} = useTranslation('customizer')
    return (
        <div className={className}>
            <p className="text-sm font-medium text-foreground">{label}</p>
            <div className={cn('gap-1.5', groupClassName)}>
                {options.map((o) => (
                    <button
                        key={o.id}
                        onClick={() => onChange(o.id)}
                        aria-pressed={value === o.id}
                        className={cn(
                            'rounded-lg border py-1.5 text-xs font-medium transition-colors',
                            pillClassName,
                            value === o.id
                                ? 'border-primary bg-primary/10 text-primary'
                                : 'border-border text-foreground hover:bg-surface-muted',
                        )}
                    >
                        {t(o.key)}
                    </button>
                ))}
            </div>
        </div>
    )
}
