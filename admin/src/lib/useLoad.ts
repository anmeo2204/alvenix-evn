import {useCallback, useEffect, useState} from 'react'

/** Loads on mount and when `load` or `enabled` changes; aborts the stale request. `reload` refetches. */
export function useLoad<T>(load: (signal: AbortSignal) => Promise<T>, enabled = true) {
    const [revision, setRevision] = useState(0)
    const [state, setState] = useState<{data?: T; error?: unknown; loading: boolean}>({loading: enabled})
    useEffect(() => {
        if (!enabled) return
        let owned = true
        const controller = new AbortController()
        setState((s) => ({...s, loading: true, error: undefined}))
        load(controller.signal).then(
            (data) => owned && setState({data, loading: false}),
            (error: unknown) => owned && setState((s) => ({...s, error, loading: false})),
        )
        return () => {
            owned = false
            controller.abort()
        }
    }, [load, enabled, revision])
    const reload = useCallback(() => setRevision((n) => n + 1), [])
    return {...state, reload}
}
