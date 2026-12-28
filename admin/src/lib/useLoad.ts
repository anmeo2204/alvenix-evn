import {useCallback, useEffect, useRef, useState} from 'react'

/** Loads on mount and when `load` or `enabled` changes; aborts the stale request. `reload` refetches with the loading state; `refresh` refetches silently (keeps data, ignores errors) for polling. */
export function useLoad<T>(load: (signal: AbortSignal) => Promise<T>, enabled = true) {
    const [revision, setRevision] = useState(0)
    const [state, setState] = useState<{data?: T; error?: unknown; loading: boolean}>({loading: enabled})
    const silent = useRef(false)
    useEffect(() => {
        if (!enabled) return
        const quiet = silent.current
        silent.current = false
        let owned = true
        const controller = new AbortController()
        if (!quiet) setState((s) => ({...s, loading: true, error: undefined}))
        load(controller.signal).then(
            (data) => owned && setState({data, loading: false}),
            (error: unknown) => owned && !quiet && setState((s) => ({...s, error, loading: false})),
        )
        return () => {
            owned = false
            controller.abort()
        }
    }, [load, enabled, revision])
    const reload = useCallback(() => setRevision((n) => n + 1), [])
    const refresh = useCallback(() => {
        silent.current = true
        setRevision((n) => n + 1)
    }, [])
    return {...state, reload, refresh}
}
