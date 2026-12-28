import type {ReactNode} from 'react'
import {MotionConfig} from 'motion/react'
import {spring} from '@/lib/motion'

/**
 * Global motion settings. `reducedMotion="user"` makes every animation respect
 * the OS "Reduce Motion" preference automatically — never disable this.
 */
export function MotionProvider({children}: {children: ReactNode}) {
    return (
        <MotionConfig reducedMotion="user" transition={spring}>
            {children}
        </MotionConfig>
    )
}
