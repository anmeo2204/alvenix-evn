import {useMemo, useState} from 'react'
import {Check, Copy, WrapText} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {highlightHtml, type HtmlTokenType} from '@/lib/highlightHtml'
import {Badge} from './Badge'
import {Tooltip} from './Tooltip'
import {cn} from '@/lib/cn'

/** Syntax colors are semantic tokens only, so every theme/skin restyles the code automatically. */
const TOKEN_CLASS: Record<HtmlTokenType, string> = {
    comment: 'italic text-muted-foreground',
    doctype: 'text-warning',
    bracket: 'text-foreground/60',
    tag: 'text-primary',
    attr: 'text-info',
    value: 'text-success',
    entity: 'text-danger/80',
    text: 'text-foreground/80',
}

export interface CodeBlockProps {
    code: string
    /** Shown as the editor "tab", e.g. `welcome.html`. */
    filename?: string
    /** Badge label; `html` is currently the only highlighted language (others render plain). */
    language?: string
    /** Start with soft-wrapped lines instead of horizontal scroll. */
    defaultWrap?: boolean
    /** Tooltip label for the wrap toggle — defaults to the translated `common:wrapLines`. */
    wrapLabel?: string
    /** Tooltip label for the copy button — defaults to the translated `common:copyCode`. */
    copyLabel?: string
    className?: string
}

/**
 * Editor-style read-only code viewer: chrome bar (filename tab + language badge + wrap/copy
 * actions), line-number gutter, and token-based syntax highlighting via `highlightHtml` — tokens
 * render as plain text nodes in styled spans (no innerHTML anywhere). Give it `h-full` via
 * `className` to fill a flex parent (the body scrolls internally either way).
 */
export function CodeBlock({
    code,
    filename,
    language,
    defaultWrap = false,
    wrapLabel,
    copyLabel,
    className,
}: CodeBlockProps) {
    const {t} = useTranslation('common')
    const [wrap, setWrap] = useState(defaultWrap)
    const [copied, setCopied] = useState(false)

    const lines = useMemo(
        () =>
            language === 'html'
                ? highlightHtml(code)
                : code.split('\n').map((text) => [{type: 'text' as const, text}]),
        [code, language],
    )
    const gutterWidth = `${String(lines.length).length}ch`

    const copy = async () => {
        try {
            await navigator.clipboard.writeText(code)
            setCopied(true)
            setTimeout(() => setCopied(false), 1500)
        } catch {
            /* clipboard unavailable */
        }
    }

    return (
        <div
            className={cn(
                'flex min-h-0 flex-col overflow-hidden rounded-xl border border-border bg-surface',
                className,
            )}
        >
            {/* Chrome bar */}
            <div className="flex shrink-0 items-center gap-2 border-b border-border bg-surface-muted px-3 py-1.5">
                {filename && (
                    <span className="truncate font-data text-xs font-medium text-foreground">{filename}</span>
                )}
                {language && (
                    <Badge size="sm" tone="info" variant="soft" className="uppercase">
                        {language}
                    </Badge>
                )}
                <div className="ml-auto flex items-center gap-1">
                    <Tooltip label={wrapLabel ?? t('common:wrapLines')} side="bottom">
                        <button
                            type="button"
                            onClick={() => setWrap((w) => !w)}
                            aria-pressed={wrap}
                            className={cn(
                                'flex h-6 w-7 items-center justify-center rounded-md transition-colors',
                                wrap
                                    ? 'bg-primary/10 text-primary'
                                    : 'text-muted-foreground hover:bg-surface hover:text-foreground',
                            )}
                        >
                            <WrapText className="h-3.5 w-3.5" />
                        </button>
                    </Tooltip>
                    <Tooltip label={copyLabel ?? t('common:copyCode')} side="bottom">
                        <button
                            type="button"
                            onClick={copy}
                            className="flex h-6 w-7 items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-surface hover:text-foreground"
                        >
                            {copied ? (
                                <Check className="h-3.5 w-3.5 text-success" />
                            ) : (
                                <Copy className="h-3.5 w-3.5" />
                            )}
                        </button>
                    </Tooltip>
                </div>
            </div>

            {/* Code */}
            <div className="custom-scroll min-h-0 flex-1 overflow-auto">
                <pre
                    className={cn(
                        'font-data text-xs leading-relaxed',
                        wrap ? 'whitespace-pre-wrap' : 'w-max min-w-full',
                    )}
                >
                    <code className="block py-2">
                        {lines.map((tokens, idx) => (
                            <span key={idx} className="flex gap-3 px-3 hover:bg-surface-muted/60">
                                <span
                                    aria-hidden
                                    style={{minWidth: gutterWidth}}
                                    className="shrink-0 select-none text-right text-muted-foreground/50"
                                >
                                    {idx + 1}
                                </span>
                                <span className={cn('min-w-0', wrap ? 'break-all' : 'whitespace-pre')}>
                                    {tokens.map((tok, tIdx) => (
                                        <span key={tIdx} className={TOKEN_CLASS[tok.type]}>
                                            {tok.text}
                                        </span>
                                    ))}
                                    {tokens.length === 0 && ' '}
                                </span>
                            </span>
                        ))}
                    </code>
                </pre>
            </div>
        </div>
    )
}
