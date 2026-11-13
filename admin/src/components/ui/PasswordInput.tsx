import {useState} from 'react'
import {Check, Circle, Eye, EyeOff} from 'lucide-react'
import {fieldBase} from './Input'
import {passwordScore, type PasswordTone} from '@/lib/password'
import {cn} from '@/lib/cn'

export interface PasswordRequirementLabels {
    length: string
    case: string
    number: string
    symbol: string
}

export interface PasswordInputProps {
    value: string
    onChange: (value: string) => void
    placeholder?: string
    /** Show the strength meter + label below the field. */
    strength?: boolean
    /** Labels for scores 1–4 (weak, fair, good, strong). */
    strengthLabels?: [string, string, string, string]
    /** Show a requirements checklist (needs `requirementLabels`). */
    requirements?: boolean
    requirementLabels?: PasswordRequirementLabels
    showLabel?: string
    hideLabel?: string
    invalid?: boolean
    disabled?: boolean
    id?: string
    autoComplete?: string
    className?: string
}

const TEXT: Record<PasswordTone, string> = {
    danger: 'text-danger',
    warning: 'text-warning',
    info: 'text-info',
    success: 'text-success',
}

/** Password field with show/hide toggle, an optional strength meter and requirements checklist. */
export function PasswordInput({
    value,
    onChange,
    placeholder,
    strength,
    strengthLabels,
    requirements,
    requirementLabels,
    showLabel,
    hideLabel,
    invalid,
    disabled,
    id,
    autoComplete,
    className,
}: PasswordInputProps) {
    const [show, setShow] = useState(false)
    const {score, tone} = passwordScore(value)

    const reqs = requirementLabels
        ? [
              {label: requirementLabels.length, met: value.length >= 8},
              {label: requirementLabels.case, met: /[a-z]/.test(value) && /[A-Z]/.test(value)},
              {label: requirementLabels.number, met: /\d/.test(value)},
              {label: requirementLabels.symbol, met: /[^A-Za-z0-9]/.test(value)},
          ]
        : []

    return (
        <div className={className}>
            <div className="relative">
                <input
                    id={id}
                    type={show ? 'text' : 'password'}
                    value={value}
                    disabled={disabled}
                    autoComplete={autoComplete}
                    aria-invalid={invalid || undefined}
                    onChange={(e) => onChange(e.target.value)}
                    placeholder={placeholder}
                    className={cn(fieldBase, 'h-10 pr-10')}
                />
                <button
                    type="button"
                    onClick={() => setShow((s) => !s)}
                    aria-label={show ? hideLabel : showLabel}
                    className="absolute right-2 top-1/2 inline-flex h-7 w-7 -translate-y-1/2 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground"
                >
                    {show ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
            </div>

            {strength && value && (
                <div className="mt-2.5 flex items-center gap-3">
                    {/* Single gradient bar: the danger→success gradient spans the full track and is
                        revealed left-to-right by strength (clip-path), so the fill edge colour tracks it. */}
                    <div className="relative h-2 flex-1 overflow-hidden rounded-full bg-border">
                        <div
                            className="absolute inset-0 rounded-full transition-all duration-300"
                            style={{
                                background:
                                    'linear-gradient(to right, var(--danger), var(--warning), var(--info), var(--success))',
                                clipPath: `inset(0 ${100 - (score / 4) * 100}% 0 0)`,
                            }}
                        />
                    </div>
                    {strengthLabels && (
                        <span className={cn('w-12 shrink-0 text-right text-xs font-semibold', TEXT[tone])}>
                            {strengthLabels[score - 1]}
                        </span>
                    )}
                </div>
            )}

            {requirements && reqs.length > 0 && (
                <ul className="mt-3 grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                    {reqs.map((r) => (
                        <li key={r.label} className="flex items-center gap-1.5 text-xs">
                            {r.met ? (
                                <Check className="h-3.5 w-3.5 shrink-0 text-success" strokeWidth={3} />
                            ) : (
                                <Circle className="h-3.5 w-3.5 shrink-0 text-muted-foreground/50" />
                            )}
                            <span className={r.met ? 'text-foreground' : 'text-muted-foreground'}>
                                {r.label}
                            </span>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    )
}
