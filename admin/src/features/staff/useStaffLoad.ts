import {useCallback, useEffect, useState} from 'react'
export function useStaffLoad<T>(load: (signal: AbortSignal) => Promise<T>, enabled: boolean) {
    const [data, setData] = useState<T>()
    const [error, setError] = useState<unknown>()
    const [loading, setLoading] = useState(false)
    const [nonce, setNonce] = useState(0)
    useEffect(() => {
        if (!enabled) return
        const controller = new AbortController()
        setLoading(true)
        setError(undefined)
        void load(controller.signal)
            .then(setData)
            .catch((e: unknown) => {
                if (!controller.signal.aborted) setError(e)
            })
            .finally(() => {
                if (!controller.signal.aborted) setLoading(false)
            })
        return () => controller.abort()
    }, [enabled, load, nonce])
    const reload = useCallback(() => setNonce((n) => n + 1), [])
    return {data, error, loading, reload}
}
