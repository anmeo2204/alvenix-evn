/**
 * Tiny HTML syntax tokenizer for the `CodeBlock` viewer — pure JS, no deps (the `ics.ts`/`csv.ts`
 * idiom). Returns STRUCTURED tokens (one array per source line), which the renderer emits as plain
 * React text nodes inside styled `<span>`s — no `dangerouslySetInnerHTML`, so there is no injection
 * surface regardless of input. Reassembling every token's `text` round-trips the source exactly.
 */
export type HtmlTokenType = 'comment' | 'doctype' | 'bracket' | 'tag' | 'attr' | 'value' | 'text' | 'entity'

export interface HtmlToken {
    type: HtmlTokenType
    text: string
}

type State = 'text' | 'comment' | 'tag'

/** Tokenize `source` into lines of typed tokens. Never throws; unknown syntax falls back to `text`. */
export function highlightHtml(source: string): HtmlToken[][] {
    const lines: HtmlToken[][] = [[]]
    let line = lines[0]
    let state: State = 'text'
    let buf = ''
    let bufType: HtmlTokenType = 'text'
    let i = 0

    const flush = () => {
        if (buf) {
            line.push({type: bufType, text: buf})
            buf = ''
        }
    }
    const push = (type: HtmlTokenType, text: string) => {
        flush()
        line.push({type, text})
    }
    const newline = () => {
        flush()
        line = []
        lines.push(line)
    }
    /** Append a char to the current run, starting a new run when the type changes. */
    const take = (type: HtmlTokenType, ch: string) => {
        if (bufType !== type) flush()
        bufType = type
        buf += ch
    }

    while (i < source.length) {
        const ch = source[i]

        if (ch === '\n') {
            newline()
            i++
            continue
        }

        if (state === 'comment') {
            if (source.startsWith('-->', i)) {
                take('comment', '-->')
                i += 3
                state = 'text'
            } else {
                take('comment', ch)
                i++
            }
            continue
        }

        if (state === 'text') {
            if (source.startsWith('<!--', i)) {
                state = 'comment'
                take('comment', '<')
                i++
            } else if (source.startsWith('<!', i)) {
                // <!DOCTYPE …> — consume through the closing bracket (doctypes never span lines here)
                const end = source.indexOf('>', i)
                const stop = end === -1 ? source.length : end + 1
                push('doctype', source.slice(i, stop))
                i = stop
            } else if (ch === '<') {
                push('bracket', '<')
                i++
                if (source[i] === '/') {
                    push('bracket', '/')
                    i++
                }
                // Tag name runs until whitespace or a closing bracket
                let tag = ''
                while (i < source.length && !/[\s/>]/.test(source[i])) {
                    tag += source[i]
                    i++
                }
                if (tag) push('tag', tag)
                state = 'tag'
            } else if (ch === '&') {
                const m = /^&[a-zA-Z#][a-zA-Z0-9]*;/.exec(source.slice(i, i + 12))
                if (m) {
                    push('entity', m[0])
                    i += m[0].length
                } else {
                    take('text', ch)
                    i++
                }
            } else {
                take('text', ch)
                i++
            }
            continue
        }

        // state === 'tag' — inside <… >: attr names, ="quoted values", and the closing bracket
        if (ch === '>') {
            push('bracket', '>')
            i++
            state = 'text'
        } else if (ch === '/' && source[i + 1] === '>') {
            push('bracket', '/>')
            i += 2
            state = 'text'
        } else if (ch === '"' || ch === "'") {
            // Quoted attribute value (may span lines inside conditional comments' style blocks)
            const quote = ch
            take('value', ch)
            i++
            while (i < source.length && source[i] !== quote) {
                if (source[i] === '\n') {
                    newline()
                    bufType = 'value'
                } else {
                    take('value', source[i])
                }
                i++
            }
            if (i < source.length) {
                take('value', quote)
                i++
            }
        } else if (/[\s=]/.test(ch)) {
            take('text', ch)
            i++
        } else {
            take('attr', ch)
            i++
        }
    }
    flush()
    return lines
}
