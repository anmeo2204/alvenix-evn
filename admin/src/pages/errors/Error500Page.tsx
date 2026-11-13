import {useTranslation} from 'react-i18next'
import {motion, useReducedMotion} from 'motion/react'
import {ErrorLayout} from './ErrorLayout'

/** Sparks scattered across the number box. */
const SPARKS = [
    {x: '2%', y: '20%', s: 6, d: 1.4, delay: 0},
    {x: '96%', y: '18%', s: 5, d: 1.8, delay: 0.4},
    {x: '6%', y: '82%', s: 4, d: 1.6, delay: 0.7},
    {x: '92%', y: '78%', s: 6, d: 1.5, delay: 0.2},
    {x: '50%', y: '-2%', s: 5, d: 1.7, delay: 0.9},
]

/** Pulsing danger glow + a red glitch scanline sweeping vertically + sparks. */
function Deco500({reduce}: {reduce: boolean}) {
    return (
        <>
            <motion.div
                className="absolute left-1/2 top-1/2 h-[12rem] w-[12rem] -translate-x-1/2 -translate-y-1/2 rounded-full bg-danger/10 blur-3xl sm:h-[20rem] sm:w-[20rem]"
                animate={reduce ? undefined : {opacity: [0.5, 0.9, 0.5], scale: [0.95, 1.05, 0.95]}}
                transition={{duration: 2.4, repeat: Infinity, ease: 'easeInOut'}}
            />
            <motion.div
                className="absolute left-1/2 h-1 w-[16rem] -translate-x-1/2 rounded-full bg-danger/50 sm:w-[26rem]"
                animate={
                    reduce
                        ? {top: '50%'}
                        : {top: ['16%', '84%', '32%', '68%', '16%'], opacity: [0.6, 0.3, 0.6]}
                }
                transition={{duration: 2.6, repeat: reduce ? 0 : Infinity, ease: 'easeInOut'}}
            />
            {SPARKS.map((s, i) => (
                <motion.span
                    key={i}
                    className="absolute rounded-full bg-warning"
                    style={{left: s.x, top: s.y, width: s.s, height: s.s}}
                    animate={reduce ? undefined : {opacity: [0, 1, 0], scale: [0.4, 1.3, 0.4]}}
                    transition={{duration: s.d, repeat: Infinity, delay: s.delay, ease: 'easeInOut'}}
                />
            ))}
        </>
    )
}

export function Error500Page() {
    const {t} = useTranslation('errors')
    const reduce = !!useReducedMotion()
    return (
        <ErrorLayout
            docTitle="500"
            tone="danger"
            code="500"
            title={t('title500')}
            description={t('desc500')}
            decoration={<Deco500 reduce={reduce} />}
        />
    )
}
