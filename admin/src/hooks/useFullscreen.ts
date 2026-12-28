import {useCallback, useEffect, useState} from 'react'

/**
 * Browser fullscreen toggle. Tracks the current state via the `fullscreenchange`
 * event (covers Esc / F11 exits too).
 */
export function useFullscreen() {
    const [isFullscreen, setIsFullscreen] = useState(
        () => typeof document !== 'undefined' && !!document.fullscreenElement,
    )

    useEffect(() => {
        const onChange = () => setIsFullscreen(!!document.fullscreenElement)
        document.addEventListener('fullscreenchange', onChange)
        return () => document.removeEventListener('fullscreenchange', onChange)
    }, [])

    const toggle = useCallback(() => {
        if (document.fullscreenElement) {
            void document.exitFullscreen?.()
        } else {
            void document.documentElement.requestFullscreen?.()
        }
    }, [])

    return {isFullscreen, toggle}
}
