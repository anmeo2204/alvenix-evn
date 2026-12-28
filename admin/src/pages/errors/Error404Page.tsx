import {useEffect} from 'react'
import {useTranslation} from 'react-i18next'
import {useLocation} from 'react-router-dom'
import {motion, useReducedMotion} from 'motion/react'
import {track} from '@/lib/analytics'
import {ErrorLayout} from './ErrorLayout'

/** Twinkling stars scattered across the number box. */
const STARS = [
    {x: '0%', y: '18%', s: 6, d: 2.4, delay: 0},
    {x: '98%', y: '14%', s: 5, d: 3, delay: 0.5},
    {x: '8%', y: '84%', s: 4, d: 2.2, delay: 1},
    {x: '94%', y: '80%', s: 7, d: 2.8, delay: 0.3},
    {x: '52%', y: '-4%', s: 4, d: 2.6, delay: 0.8},
    {x: '84%', y: '52%', s: 5, d: 3.2, delay: 1.3},
    {x: '14%', y: '46%', s: 4, d: 2.5, delay: 0.6},
]

/** Rotating dashed orbit ring with a moon + a faint inner ring + twinkling stars. */
function Deco404({reduce}: {reduce: boolean}) {
    return (
        <>
            <motion.div
                className="absolute left-1/2 top-1/2 h-[15rem] w-[15rem] -translate-x-1/2 -translate-y-1/2 rounded-full border border-dashed border-primary/20 sm:h-[24rem] sm:w-[24rem]"
                animate={reduce ? undefined : {rotate: 360}}
                transition={{duration: 40, repeat: Infinity, ease: 'linear'}}
            >
                <span className="absolute left-1/2 top-0 h-3 w-3 -translate-x-1/2 -translate-y-1/2 rounded-full bg-info shadow ring-2 ring-surface" />
            </motion.div>
            <div className="absolute left-1/2 top-1/2 h-[11rem] w-[11rem] -translate-x-1/2 -translate-y-1/2 rounded-full border border-primary/10 sm:h-[18rem] sm:w-[18rem]" />
            {STARS.map((s, i) => (
                <motion.span
                    key={i}
                    className="absolute rounded-full bg-primary"
                    style={{left: s.x, top: s.y, width: s.s, height: s.s}}
                    animate={reduce ? undefined : {opacity: [0.2, 1, 0.2], scale: [0.8, 1.25, 0.8]}}
                    transition={{duration: s.d, repeat: Infinity, delay: s.delay, ease: 'easeInOut'}}
                />
            ))}
        </>
    )
}

export function Error404Page() {
    const {t} = useTranslation('errors')
    const reduce = !!useReducedMotion()
    const {pathname} = useLocation()

    // Report the hit so broken/mistyped URLs surface in GA4 (the catch-all renders this page).
    useEffect(() => {
        track('page_not_found', {page_path: pathname})
    }, [pathname])

    return (
        <ErrorLayout
            docTitle="404"
            tone="primary"
            code="404"
            title={t('title404')}
            description={t('desc404')}
            decoration={<Deco404 reduce={reduce} />}
        />
    )
}
