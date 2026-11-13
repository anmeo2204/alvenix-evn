import {useEffect, useRef, useState} from 'react'
import {useReducedMotion} from 'motion/react'

const CHARS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789#@%&*'

interface ScrambleTextProps {
    text: string
    className?: string
    duration?: number
    /** 'mount' scrambles once on appear; 'hover' replays on pointer-enter. */
    trigger?: 'mount' | 'hover'
}

/**
 * Decodes `text` from random glyphs to the final string. Free implementation of
 * the `react-scramble-text` example (no Motion+). Renders plain text under
 * reduced motion.
 */
export function ScrambleText({text, className, duration = 900, trigger = 'mount'}: ScrambleTextProps) {
    const reduce = useReducedMotion()
    const [display, setDisplay] = useState(text)
    const raf = useRef<number | undefined>(undefined)

    const run = () => {
        if (reduce) {
            setDisplay(text)
            return
        }
        const start = performance.now()
        const tick = (now: number) => {
            const p = Math.min((now - start) / duration, 1)
            const revealed = Math.floor(p * text.length)
            let out = ''
            for (let i = 0; i < text.length; i++) {
                out +=
                    i < revealed || text[i] === ' '
                        ? text[i]
                        : CHARS[Math.floor(Math.random() * CHARS.length)]
            }
            setDisplay(out)
            if (p < 1) raf.current = requestAnimationFrame(tick)
        }
        raf.current = requestAnimationFrame(tick)
    }

    useEffect(() => {
        if (trigger === 'mount') run()
        return () => {
            if (raf.current) cancelAnimationFrame(raf.current)
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [text])

    return (
        <span className={className} onMouseEnter={trigger === 'hover' ? run : undefined}>
            {display}
        </span>
    )
}
