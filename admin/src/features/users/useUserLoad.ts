import {useEffect, useRef, useState} from 'react'

/** Local ownership also fences transports that ignore AbortSignal. */
export function useUserLoad<T>(load: (signal: AbortSignal) => Promise<T>, enabled = true) {
    const generation = useRef(0)
    const [state, setState] = useState<{data?: T; error?: unknown; loading: boolean}>({loading: true})
    const [revision, setRevision] = useState(0)
    useEffect(() => {
        if (!enabled) return
        const gen = ++generation.current
        let owned = true
        const controller = new AbortController()
        setState((previous) => ({...previous, loading: true}))
        load(controller.signal).then(
            (data) => {
                if (owned && generation.current === gen) setState({data, loading: false})
            },
            (error: unknown) => {
                if (owned && generation.current === gen)
                    setState((previous) => ({...previous, error, loading: false}))
            },
        )
        return () => {
            owned = false
            controller.abort()
        }
    }, [load, revision, enabled])
    return {...state, reload: () => setRevision((n) => n + 1)}
}
