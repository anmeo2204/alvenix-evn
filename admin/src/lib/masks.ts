/** Pure format-on-type helpers for masked inputs. Use with a controlled `Input onChange`. */

/** Strip everything but digits. */
export const digits = (s: string) => s.replace(/\D/g, '')

/** "4242424242424242" → "4242 4242 4242 4242" (max 16 digits). */
export function maskCardNumber(v: string): string {
    return digits(v)
        .slice(0, 16)
        .replace(/(.{4})/g, '$1 ')
        .trim()
}

/** "1228" → "12/28" (MM/YY). */
export function maskExpiry(v: string): string {
    const d = digits(v).slice(0, 4)
    return d.length <= 2 ? d : `${d.slice(0, 2)}/${d.slice(2)}`
}

/** Numeric CVC, max 4 digits. */
export const maskCvc = (v: string) => digits(v).slice(0, 4)

/** "5551234567" → "(555) 123-4567" (US-style, max 10 digits). */
export function maskPhone(v: string): string {
    const d = digits(v).slice(0, 10)
    const a = d.slice(0, 3)
    const b = d.slice(3, 6)
    const c = d.slice(6, 10)
    if (d.length <= 3) return a
    if (d.length <= 6) return `(${a}) ${b}`
    return `(${a}) ${b}-${c}`
}
