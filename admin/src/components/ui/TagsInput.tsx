import {useState, type KeyboardEvent} from 'react'
import {X} from 'lucide-react'
import {fieldBase} from './Input'
import {cn} from '@/lib/cn'

export interface TagsInputProps {
    value: string[]
    onChange: (tags: string[]) => void
    placeholder?: string
    /** Accessible label prefix for a tag's remove button (falls back to the tag text). */
    removeLabel?: string
    max?: number
    invalid?: boolean
    disabled?: boolean
    id?: string
    className?: string
}

/** Tag/token input — type + Enter to add, Backspace/✕ to remove. De-dupes and respects `max`. */
export function TagsInput({
    value,
    onChange,
    placeholder,
    removeLabel,
    max,
    invalid,
    disabled,
    id,
    className,
}: TagsInputProps) {
    const [draft, setDraft] = useState('')

    const add = () => {
        const t = draft.trim()
        if (!t || value.includes(t) || (max !== undefined && value.length >= max)) {
            setDraft('')
            return
        }
        onChange([...value, t])
        setDraft('')
    }

    const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
        if (e.key === 'Enter') {
            e.preventDefault()
            add()
        } else if (e.key === 'Backspace' && !draft && value.length) {
            onChange(value.slice(0, -1))
        }
    }

    return (
        <div
            aria-invalid={invalid || undefined}
            className={cn(
                fieldBase,
                'flex h-auto min-h-10 flex-wrap items-center gap-1.5 py-1.5',
                disabled && 'pointer-events-none opacity-50',
                className,
            )}
        >
            {value.map((tag) => (
                <span
                    key={tag}
                    className="inline-flex items-center gap-1 rounded-md bg-primary/10 px-2 py-0.5 text-xs font-medium text-primary"
                >
                    {tag}
                    <button
                        type="button"
                        aria-label={removeLabel ? `${removeLabel}: ${tag}` : tag}
                        onClick={() => onChange(value.filter((x) => x !== tag))}
                        className="text-primary/70 transition-colors hover:text-primary"
                    >
                        <X className="h-3 w-3" />
                    </button>
                </span>
            ))}
            <input
                id={id}
                value={draft}
                disabled={disabled}
                onChange={(e) => setDraft(e.target.value)}
                onKeyDown={onKeyDown}
                placeholder={value.length ? undefined : placeholder}
                className="min-w-[6rem] flex-1 bg-transparent text-sm text-foreground placeholder:text-muted-foreground focus:outline-none"
            />
        </div>
    )
}
