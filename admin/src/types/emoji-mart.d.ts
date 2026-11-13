// emoji-mart v5 ships no TypeScript types — minimal declarations for the core Picker + data.
// We use the framework-agnostic core (a web component), NOT @emoji-mart/react (its peer range
// stops at React 18; the core has no React peer dependency at all).
declare module 'emoji-mart' {
    /** Constructing a Picker returns a mountable `<em-emoji-picker>` custom element. */
    export class Picker {
        constructor(options: Record<string, unknown>)
    }
}

declare module '@emoji-mart/data' {
    const data: Record<string, unknown>
    export default data
}
