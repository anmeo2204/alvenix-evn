import {useRef} from 'react'
import {useInView} from 'motion/react'
import {REVEAL_MARGIN} from '@/lib/motion'

/**
 * Scroll-into-view gate for entrance/reveal animations. Returns a `ref` to put on the element (or its
 * fixed-size container) and an `inView` boolean that flips true — once — when it scrolls within
 * `REVEAL_MARGIN` of the viewport. Use it to gate imperative `animate=` targets or to defer mounting a
 * chart-library animation until the element is actually seen.
 */
export function useReveal<T extends Element = HTMLDivElement>() {
    const ref = useRef<T>(null)
    const inView = useInView(ref, {once: true, margin: REVEAL_MARGIN})
    return {ref, inView}
}
