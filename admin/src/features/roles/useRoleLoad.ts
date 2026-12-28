import {useEffect, useRef, useState} from 'react'

export function useRoleLoad<T>(
    load: (signal: AbortSignal) => Promise<T>,
    enabled: boolean,
    authority?: unknown,
) {
    const [revision, setRevision] = useState(0)
    const [state, setState] = useState<{data?: T; error?: unknown; loading: boolean}>({loading: true})
    useEffect(() => {
        if (!enabled) return
        let owned = true
        const controller = new AbortController()
        setState((s) => ({...s, loading: true, error: undefined}))
        load(controller.signal).then(
            (data) => {
                if (owned) setState({data, loading: false})
            },
            (error) => {
                if (owned) setState((s) => ({...s, error, loading: false}))
            },
        )
        return () => {
            owned = false
            controller.abort()
        }
    }, [load, enabled, revision, authority])
    return {...state, reload: () => setRevision((n) => n + 1)}
}
/** Ignore mutation completions after the retained route has been replaced/unmounted. */
export function useOwned() {
    const owned = useRef(true)
    useEffect(() => {
        owned.current = true
        return () => {
            owned.current = false
        }
    }, [])
    return owned
}
