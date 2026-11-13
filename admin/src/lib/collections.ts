/** Immutably toggle a value's membership in a Set (add if absent, remove if present). Returns a
 *  new Set — safe to use directly in a `setState(prev => toggleSet(prev, value))` updater. */
export function toggleSet<T>(set: Set<T>, value: T): Set<T> {
    const next = new Set(set)
    next.has(value) ? next.delete(value) : next.add(value)
    return next
}
