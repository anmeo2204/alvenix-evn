import {useRef, type ClipboardEvent, type KeyboardEvent} from 'react'
import {cn} from '@/lib/cn'

export interface OtpInputProps {
    /** Number of boxes. */
    length?: number
    value: string
    onChange: (value: string) => void
    /** Fired once every box is filled. */
    onComplete?: (value: string) => void
    invalid?: boolean
    disabled?: boolean
    /** `number` restricts to digits (default); `text` allows any character. */
    type?: 'number' | 'text'
    className?: string
    'aria-label'?: string
}

/** Segmented one-time-code / PIN input with auto-advance, backspace, arrow nav and paste-to-fill. */
export function OtpInput({
    length = 6,
    value,
    onChange,
    onComplete,
    invalid,
    disabled,
    type = 'number',
    className,
    'aria-label': ariaLabel,
}: OtpInputProps) {
    const refs = useRef<(HTMLInputElement | null)[]>([])
    const chars = Array.from({length}, (_, i) => value[i] ?? '')

    const sanitize = (s: string) => (type === 'number' ? s.replace(/\D/g, '') : s)

    const commit = (next: string[]) => {
        const joined = next.join('')
        onChange(joined)
        if (joined.length === length && !next.includes('')) onComplete?.(joined)
    }

    const handleChange = (i: number, raw: string) => {
        const ch = sanitize(raw).slice(-1)
        const next = [...chars]
        next[i] = ch
        commit(next)
        if (ch && i < length - 1) refs.current[i + 1]?.focus()
    }

    const handleKeyDown = (i: number, e: KeyboardEvent<HTMLInputElement>) => {
        if (e.key === 'Backspace' && !chars[i] && i > 0) {
            e.preventDefault()
            const next = [...chars]
            next[i - 1] = ''
            commit(next)
            refs.current[i - 1]?.focus()
        } else if (e.key === 'ArrowLeft' && i > 0) {
            refs.current[i - 1]?.focus()
        } else if (e.key === 'ArrowRight' && i < length - 1) {
            refs.current[i + 1]?.focus()
        }
    }

    const handlePaste = (e: ClipboardEvent<HTMLInputElement>) => {
        e.preventDefault()
        const text = sanitize(e.clipboardData.getData('text')).slice(0, length)
        if (!text) return
        const next = Array.from({length}, (_, i) => text[i] ?? '')
        commit(next)
        refs.current[Math.min(text.length, length - 1)]?.focus()
    }

    return (
        <div role="group" aria-label={ariaLabel} className={cn('flex gap-2', className)}>
            {chars.map((c, i) => (
                <input
                    key={i}
                    ref={(el) => {
                        refs.current[i] = el
                    }}
                    value={c}
                    inputMode={type === 'number' ? 'numeric' : 'text'}
                    disabled={disabled}
                    aria-invalid={invalid || undefined}
                    onChange={(e) => handleChange(i, e.target.value)}
                    onKeyDown={(e) => handleKeyDown(i, e)}
                    onPaste={handlePaste}
                    onFocus={(e) => e.target.select()}
                    className={cn(
                        'h-11 w-11 rounded-lg border bg-surface text-center text-lg font-semibold text-foreground transition-colors',
                        'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background',
                        'disabled:pointer-events-none disabled:opacity-50',
                        invalid ? 'border-danger' : 'border-border',
                    )}
                />
            ))}
        </div>
    )
}
