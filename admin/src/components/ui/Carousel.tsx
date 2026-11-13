import {useEffect, useState, type ReactNode} from 'react'
import {AnimatePresence, motion, useReducedMotion} from 'motion/react'
import {ChevronLeft, ChevronRight} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {spring, DURATION} from '@/lib/motion'
import {cn} from '@/lib/cn'

export interface CarouselProps {
    /** One node per slide. */
    slides: ReactNode[]
    /** `slide` (directional push, default) or `fade` (cross-fade in place). */
    mode?: 'slide' | 'fade'
    /** Auto-advance every N ms; pauses on hover, disabled under reduced motion. */
    autoPlay?: number
    showArrows?: boolean
    showDots?: boolean
    /** Tailwind aspect class for the stage. */
    aspect?: string
    /** Controlled index — pair with `onIndexChange` (e.g. a thumbnail strip). */
    index?: number
    onIndexChange?: (index: number) => void
    className?: string
}

/**
 * Sliding carousel with arrows, dots, optional autoplay, fade mode, controlled
 * index and drag-to-swipe. Slides animate in the swipe direction; reduced
 * motion swaps all movement for a plain cross-fade and disables autoplay/drag.
 */
export function Carousel({
    slides,
    mode = 'slide',
    autoPlay,
    showArrows = true,
    showDots = true,
    aspect = 'aspect-[16/7]',
    index,
    onIndexChange,
    className,
}: CarouselProps) {
    const {t} = useTranslation('common')
    const reduce = useReducedMotion()
    const [[internal, dir], setState] = useState<[number, number]>([0, 0])
    const [hovered, setHovered] = useState(false)
    const count = slides.length
    const current = index ?? internal

    const goTo = (next: number, d?: number) => {
        const target = (next + count) % count
        const direction = d ?? (target > current ? 1 : -1)
        setState([target, direction])
        onIndexChange?.(target)
    }
    const paginate = (d: number) => goTo(current + d, d)

    // Autoplay — paused while hovered, off under reduced motion.
    useEffect(() => {
        if (!autoPlay || reduce || hovered || count <= 1) return
        const id = setInterval(() => paginate(1), autoPlay)
        return () => clearInterval(id)
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [autoPlay, reduce, hovered, current, count])

    const slideMotion = reduce || mode === 'fade'
    const canDrag = !reduce && mode === 'slide' && count > 1

    return (
        <div
            onMouseEnter={() => setHovered(true)}
            onMouseLeave={() => setHovered(false)}
            className={cn(
                'relative overflow-hidden rounded-xl border border-border bg-surface-muted',
                className,
            )}
        >
            <div className={cn('relative', aspect)}>
                <AnimatePresence initial={false} custom={dir} mode="popLayout">
                    <motion.div
                        key={current}
                        custom={dir}
                        initial={slideMotion ? {opacity: 0} : {x: dir >= 0 ? '100%' : '-100%'}}
                        animate={slideMotion ? {opacity: 1} : {x: 0}}
                        exit={slideMotion ? {opacity: 0} : {x: dir >= 0 ? '-100%' : '100%'}}
                        transition={slideMotion ? {duration: DURATION.base} : spring}
                        drag={canDrag ? 'x' : false}
                        dragConstraints={{left: 0, right: 0}}
                        dragElastic={0.2}
                        onDragEnd={(_, info) => {
                            if (info.offset.x < -60) paginate(1)
                            else if (info.offset.x > 60) paginate(-1)
                        }}
                        className="absolute inset-0"
                    >
                        {slides[current]}
                    </motion.div>
                </AnimatePresence>
            </div>

            {showArrows && count > 1 && (
                <>
                    <button
                        type="button"
                        onClick={() => paginate(-1)}
                        aria-label={t('common:prevSlide')}
                        className="absolute left-3 top-1/2 grid h-9 w-9 -translate-y-1/2 place-items-center rounded-full bg-surface/80 text-foreground shadow-md backdrop-blur transition-colors hover:bg-surface"
                    >
                        <ChevronLeft className="h-5 w-5" />
                    </button>
                    <button
                        type="button"
                        onClick={() => paginate(1)}
                        aria-label={t('common:nextSlide')}
                        className="absolute right-3 top-1/2 grid h-9 w-9 -translate-y-1/2 place-items-center rounded-full bg-surface/80 text-foreground shadow-md backdrop-blur transition-colors hover:bg-surface"
                    >
                        <ChevronRight className="h-5 w-5" />
                    </button>
                </>
            )}

            {showDots && count > 1 && (
                <div className="absolute inset-x-0 bottom-3 flex justify-center gap-1.5">
                    {slides.map((_, i) => (
                        <button
                            key={i}
                            type="button"
                            onClick={() => goTo(i)}
                            aria-label={t('common:goToSlide', {page: i + 1})}
                            aria-current={i === current}
                            className={cn(
                                'h-1.5 rounded-full transition-all',
                                i === current ? 'w-5 bg-primary' : 'w-1.5 bg-surface/70 hover:bg-surface',
                            )}
                        />
                    ))}
                </div>
            )}
        </div>
    )
}
