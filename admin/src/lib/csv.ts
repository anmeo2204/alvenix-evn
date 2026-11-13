// Tiny CSV writer + download helper (pure JS, no deps) — the lib/ics.ts idiom.

/** Quote a value when it contains a delimiter/quote/newline; double inner quotes. */
export function escapeCsv(value: string): string {
    return /[",\n\r]/.test(value) ? `"${value.replace(/"/g, '""')}"` : value
}

/** Rows → CSV text (CRLF line endings, per RFC 4180). */
export function toCsv(rows: string[][]): string {
    return rows.map((r) => r.map(escapeCsv).join(',')).join('\r\n')
}

/** Trigger a client-side download of CSV text. The BOM keeps Excel reading UTF-8 correctly. */
export function downloadCsv(filename: string, text: string): void {
    const blob = new Blob(['﻿' + text], {type: 'text/csv;charset=utf-8'})
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = filename.endsWith('.csv') ? filename : `${filename}.csv`
    document.body.appendChild(a)
    a.click()
    a.remove()
    URL.revokeObjectURL(url)
}
