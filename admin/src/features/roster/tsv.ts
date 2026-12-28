/**
 * Parses text copied from Excel: tab-separated cells, rows on new lines. Excel quotes cells that hold a
 * line break or a quote ("CA I\nTừ 6h"), doubling inner quotes. Blank rows are dropped.
 */
export function parseTsv(text: string): string[][] {
    const rows: string[][] = []
    let row: string[] = []
    let cell = ''
    let quoted = false
    for (let i = 0; i < text.length; i++) {
        const c = text[i]
        if (quoted) {
            if (c === '"' && text[i + 1] === '"') {
                cell += '"'
                i++
            } else if (c === '"') quoted = false
            else cell += c
        } else if (c === '"' && cell === '') quoted = true
        else if (c === '\t') {
            row.push(cell)
            cell = ''
        } else if (c === '\n' || c === '\r') {
            if (c === '\r' && text[i + 1] === '\n') i++
            row.push(cell)
            rows.push(row)
            row = []
            cell = ''
        } else cell += c
    }
    if (cell !== '' || row.length) rows.push([...row, cell])
    return rows.filter((r) => r.some((x) => x.trim() !== ''))
}

/** Column index of CA I / CA II / CA III in the first header row that has all three, or null. */
export function shiftColumns(rows: string[][]): {header: number; cols: [number, number, number]} | null {
    const norm = (s: string) => s.split('\n')[0].trim().replace(/\s+/g, ' ').toUpperCase()
    for (let r = 0; r < rows.length; r++) {
        const cols = ['CA I', 'CA II', 'CA III'].map((h) => rows[r].findIndex((c) => norm(c) === h))
        if (cols.every((c) => c >= 0)) return {header: r, cols: cols as [number, number, number]}
    }
    return null
}

/** Back to Excel's clipboard text: quotes cells holding a tab, line break or quote. */
export function toTsv(rows: string[][]): string {
    const cell = (c: string) => (/[\t\n\r"]/.test(c) ? `"${c.replace(/"/g, '""')}"` : c)
    return rows.map((r) => r.map(cell).join('\t')).join('\n')
}
