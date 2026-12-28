/**
 * App branding — the single source of truth for the product name.
 *
 * Update the values here and everything follows: the sidebar logo, the
 * header brand (header-only layout), the footer copyright (`footer:rights`
 * interpolates `{{brand}}`), and the document title.
 */
export const brand = {
    /** Full product name — plain text (document title, footer, …). */
    name: 'Alvenix EVN',
    /** Kept for callers that still split a wordmark. The painted logo is the SVG. */
    nameLead: 'Alvenix EVN',
    nameAccent: '',
    /** Short descriptor appended to the document title. */
    tagline: 'EVN Tools',
    /** Release version — shown in the footer. */
    version: '0.2.0',
} as const
