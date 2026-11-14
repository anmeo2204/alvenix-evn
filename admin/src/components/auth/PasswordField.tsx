import {useId, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Eye, EyeOff} from 'lucide-react'
import {Field, Input} from '@/components/ui'

interface PasswordFieldProps {
    label: string
    value: string
    onChange: (value: string) => void
    onBlur?: () => void
    /** Resolved error message (already translated) — colours the field danger. */
    error?: string
    invalid?: boolean
    placeholder?: string
    autoComplete?: string
    required?: boolean
    id?: string
}

/** Labelled password input with a show/hide eye toggle. */
export function PasswordField({
    label,
    value,
    onChange,
    onBlur,
    error,
    invalid,
    placeholder,
    autoComplete,
    required,
    id,
}: PasswordFieldProps) {
    const {t} = useTranslation('auth')
    const reactId = useId()
    const fieldId = id ?? reactId
    const [show, setShow] = useState(false)

    return (
        <Field label={label} htmlFor={fieldId} required={required} error={error}>
            <div className="relative">
                <Input
                    id={fieldId}
                    type={show ? 'text' : 'password'}
                    value={value}
                    onChange={(e) => onChange(e.target.value)}
                    onBlur={onBlur}
                    invalid={invalid}
                    placeholder={placeholder}
                    autoComplete={autoComplete}
                    className="pr-10"
                />
                <button
                    type="button"
                    onClick={() => setShow((s) => !s)}
                    aria-label={show ? t('hidePassword') : t('showPassword')}
                    className="absolute right-2 top-1/2 -translate-y-1/2 rounded-md p-1.5 text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground"
                >
                    {show ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
            </div>
        </Field>
    )
}
