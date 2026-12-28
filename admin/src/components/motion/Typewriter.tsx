import {useEffect, useState} from 'react'
import {useReducedMotion} from 'motion/react'

interface TypewriterProps {
    words: string[]
    className?: string
    typingSpeed?: number
    pause?: number
}

/**
 * Cycles through `words`, typing then deleting each. Free implementation of the
 * `react-typewriter` example (no Motion+). Static (first word) under reduced motion.
 */
export function Typewriter({words, className, typingSpeed = 70, pause = 1400}: TypewriterProps) {
    const reduce = useReducedMotion()
    const [index, setIndex] = useState(0)
    const [text, setText] = useState('')
    const [deleting, setDeleting] = useState(false)

    useEffect(() => {
        if (reduce) {
            setText(words[0] ?? '')
            return
        }
        const current = words[index % words.length] ?? ''
        if (!deleting && text === current) {
            const to = setTimeout(() => setDeleting(true), pause)
            return () => clearTimeout(to)
        }
        if (deleting && text === '') {
            setDeleting(false)
            setIndex((i) => i + 1)
            return
        }
        const to = setTimeout(
            () => setText(deleting ? current.slice(0, text.length - 1) : current.slice(0, text.length + 1)),
            deleting ? typingSpeed / 2 : typingSpeed,
        )
        return () => clearTimeout(to)
    }, [text, deleting, index, words, reduce, typingSpeed, pause])

    return (
        <span className={className}>
            {text}
            <span className="ml-0.5 inline-block w-px animate-pulse" aria-hidden>
                |
            </span>
        </span>
    )
}
