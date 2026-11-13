import {useEffect, useState} from 'react'
import {AnimatePresence, motion, useReducedMotion} from 'motion/react'
import {cn} from '@/lib/cn'

/** Default dwell time per word, ms. */
const DEFAULT_INTERVAL = 2400

interface RotatingWordProps {
    /** Words to cycle through (already-resolved i18n strings). */
    words: string[]
    /** Dwell time per word, ms. */
    interval?: number
    className?: string
}

/**
 * Headline word that cycles through a list — the incoming word springs up into place while the
 * previous one slides out the top (the "animated hero" effect). Flows **inline** with the
 * surrounding text (part of the sentence), not on its own block line: an `inline-grid` stacks an
 * invisible sizer (the widest word, holds the box size so the swap never shifts layout) and the
 * animated word in the same cell, so they share the text baseline. Horizontal alignment simply
 * follows the parent's `text-align`. Fully static (first word, no cycling) under reduced motion.
 * All hooks run before any early return so hook order stays stable.
 */
export function RotatingWord({words, interval = DEFAULT_INTERVAL, className}: RotatingWordProps) {
    const reduce = useReducedMotion()
    const [index, setIndex] = useState(0)

    useEffect(() => {
        if (reduce || words.length <= 1) return
        const id = setTimeout(() => setIndex((i) => (i + 1) % words.length), interval)
        return () => clearTimeout(id)
    }, [index, interval, reduce, words.length])

    if (reduce) return <span className={className}>{words[0]}</span>

    const longest = words.reduce((a, b) => (b.length > a.length ? b : a), '')

    return (
        // inline-grid so the word sits inline within the sentence and inherits the parent's
        // font-size / line-height / spacing (no own padding or vertical-align). overflow-hidden
        // masks the slide-in/out; the sizer keeps the box one text-line tall so it never shifts.
        // Symmetric vertical padding + a compensating negative margin gives the mask box room for
        // ascenders/descenders (tight parent line-heights would otherwise clip them) without
        // changing the inline layout.
        <span className="relative inline-grid overflow-hidden py-[0.15em] -my-[0.15em]">
            {/* Invisible sizer = widest word: keeps the box a fixed size through the swap. */}
            <span aria-hidden className={cn('invisible [grid-area:1/1]', className)}>
                {longest}
            </span>
            <AnimatePresence mode="popLayout" initial={false}>
                <motion.span
                    key={index}
                    className={cn('[grid-area:1/1]', className)}
                    initial={{opacity: 0, y: '120%'}}
                    animate={{opacity: 1, y: 0}}
                    exit={{opacity: 0, y: '-120%'}}
                    transition={{type: 'spring', stiffness: 260, damping: 26}}
                >
                    {words[index]}
                </motion.span>
            </AnimatePresence>
        </span>
    )
}
