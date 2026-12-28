import {useState} from 'react'
import {ChevronDown} from 'lucide-react'
import {Popover} from './Popover'
import {COUNTRIES, type Country} from '@/data/countries'
import {maskPhone} from '@/lib/masks'
import {cn} from '@/lib/cn'

export interface PhoneInputProps {
    /** The national number (already masked). */
    value: string
    onChange: (value: string) => void
    /** Optional dial-code change callback. */
    onCountryChange?: (country: Country) => void
    /** ISO code of the initial country. */
    defaultCountry?: string
    invalid?: boolean
    disabled?: boolean
    id?: string
    placeholder?: string
    className?: string
}

/** Phone field: a dial-code country picker (Popover, emoji flags) + a masked national number. */
export function PhoneInput({
    value,
    onChange,
    onCountryChange,
    defaultCountry = 'US',
    invalid,
    disabled,
    id,
    placeholder = '(555) 000-0000',
    className,
}: PhoneInputProps) {
    const [country, setCountry] = useState<Country>(
        COUNTRIES.find((c) => c.code === defaultCountry) ?? COUNTRIES[0],
    )

    return (
        <div
            className={cn(
                'flex h-10 items-stretch overflow-hidden rounded-lg border bg-surface transition-colors',
                'focus-within:ring-2 focus-within:ring-ring focus-within:ring-offset-2 focus-within:ring-offset-background',
                invalid ? 'border-danger ring-2 ring-danger/30' : 'border-border',
                disabled && 'pointer-events-none opacity-50',
                className,
            )}
        >
            <Popover
                align="start"
                portal
                trigger={
                    <button
                        type="button"
                        className="flex items-center gap-1 border-r border-border bg-surface-muted px-3 text-sm text-foreground"
                    >
                        <span className="text-base leading-none">{country.flag}</span>
                        <span className="text-muted-foreground">{country.dial}</span>
                        <ChevronDown className="h-3.5 w-3.5 text-muted-foreground" />
                    </button>
                }
            >
                {(close) => (
                    <ul className="max-h-64 w-56 overflow-auto">
                        {COUNTRIES.map((c) => (
                            <li key={c.code}>
                                <button
                                    type="button"
                                    onClick={() => {
                                        setCountry(c)
                                        onCountryChange?.(c)
                                        close()
                                    }}
                                    className={cn(
                                        'flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-sm transition-colors hover:bg-surface-muted',
                                        c.code === country.code ? 'text-primary' : 'text-foreground',
                                    )}
                                >
                                    <span className="text-base leading-none">{c.flag}</span>
                                    <span className="min-w-0 flex-1 truncate">{c.name}</span>
                                    <span className="text-muted-foreground">{c.dial}</span>
                                </button>
                            </li>
                        ))}
                    </ul>
                )}
            </Popover>
            <input
                id={id}
                type="tel"
                value={value}
                disabled={disabled}
                onChange={(e) => onChange(maskPhone(e.target.value))}
                placeholder={placeholder}
                className="h-full w-full min-w-0 bg-transparent px-3 text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
            />
        </div>
    )
}
