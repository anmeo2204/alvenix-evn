import {useCallback, useEffect, useState} from 'react'
import {createPortal} from 'react-dom'
import {AnimatePresence, motion} from 'motion/react'
import {ChevronLeft, ChevronRight, X} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {cn} from '@/lib/cn'

export interface LightboxImage {
    src: string
    alt?: string
}

/** Trigger layout: uniform `grid`, span-mixed `masonry`, or a single `hero`
 *  cover with a "+N" overflow badge. */
export type LightboxVariant = 'grid' | 'masonry' | 'hero'

export interface LightboxProps {
    images: LightboxImage[]
    variant?: LightboxVariant
    /** Grid columns at desktop (grid/masonry variants). */
    columns?: 2 | 3 | 4
    /** Show each image's alt as a caption bar in the viewer. */
    captions?: boolean
    className?: string
}

const colClass: Record<2 | 3 | 4, string> = {
    2: 'grid-cols-2',
    3: 'grid-cols-2 sm:grid-cols-3',
    4: 'grid-cols-2 sm:grid-cols-3 lg:grid-cols-4',
}

/** Thumbnail grid that opens a full-screen viewer with prev/next + keyboard nav. */
export function Lightbox({
    images,
    variant = 'grid',
    columns = 4,
    captions = false,
    className,
}: LightboxProps) {
    const {t} = useTranslation('common')
    const [index, setIndex] = useState<number | null>(null)
    const open = index !== null

    const close = useCallback(() => setIndex(null), [])
    const step = useCallback(
        (d: number) => setIndex((i) => (i === null ? i : (i + d + images.length) % images.length)),
        [images.length],
    )

    useEffect(() => {
        if (!open) return
        const onKey = (e: KeyboardEvent) => {
            if (e.key === 'Escape') close()
            else if (e.key === 'ArrowRight') step(1)
            else if (e.key === 'ArrowLeft') step(-1)
        }
        document.addEventListener('keydown', onKey)
        return () => document.removeEventListener('keydown', onKey)
    }, [open, close, step])

    const thumb = (img: LightboxImage, i: number, extra?: string) => (
        <button
            key={i}
            type="button"
            onClick={() => setIndex(i)}
            className={cn('group relative overflow-hidden rounded-xl border border-border', extra)}
        >
            <img
                src={img.src}
                alt={img.alt ?? ''}
                loading="lazy"
                decoding="async"
                className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-105"
            />
        </button>
    )

    return (
        <>
            {variant === 'hero' ? (
                <button
                    type="button"
                    onClick={() => setIndex(0)}
                    className={cn(
                        'group relative block aspect-[16/9] w-full overflow-hidden rounded-xl border border-border',
                        className,
                    )}
                >
                    <img
                        src={images[0]?.src}
                        alt={images[0]?.alt ?? ''}
                        loading="lazy"
                        decoding="async"
                        className="h-full w-full object-cover transition-transform duration-300 group-hover:scale-[1.03]"
                    />
                    {images.length > 1 && (
                        <span className="absolute bottom-3 right-3 rounded-full bg-foreground/70 px-3 py-1 text-sm font-medium text-background backdrop-blur">
                            {t('common:morePhotos', {n: images.length - 1})}
                        </span>
                    )}
                </button>
            ) : variant === 'masonry' ? (
                <div
                    className={cn(
                        'grid auto-rows-[7rem] grid-flow-dense gap-3',
                        colClass[columns],
                        className,
                    )}
                >
                    {images.map((img, i) => thumb(img, i, i % 5 === 0 ? 'col-span-2 row-span-2' : 'h-full'))}
                </div>
            ) : (
                <div className={cn('grid gap-3', colClass[columns], className)}>
                    {images.map((img, i) => thumb(img, i, 'aspect-square'))}
                </div>
            )}

            {createPortal(
                <AnimatePresence>
                    {open && index !== null && (
                        <motion.div
                            initial={{opacity: 0}}
                            animate={{opacity: 1}}
                            exit={{opacity: 0}}
                            className="fixed inset-0 z-[70] flex items-center justify-center bg-black/80 p-4 backdrop-blur-sm"
                            onClick={close}
                        >
                            <button
                                type="button"
                                aria-label={t('common:close')}
                                onClick={close}
                                className="absolute right-4 top-4 grid h-10 w-10 place-items-center rounded-full bg-white/10 text-white hover:bg-white/20"
                            >
                                <X className="h-5 w-5" />
                            </button>
                            <button
                                type="button"
                                aria-label={t('common:previous')}
                                onClick={(e) => {
                                    e.stopPropagation()
                                    step(-1)
                                }}
                                className="absolute left-4 grid h-11 w-11 place-items-center rounded-full bg-white/10 text-white hover:bg-white/20"
                            >
                                <ChevronLeft className="h-6 w-6" />
                            </button>
                            <figure
                                onClick={(e) => e.stopPropagation()}
                                className="flex max-h-[85vh] max-w-[90vw] flex-col items-center"
                            >
                                <motion.img
                                    key={index}
                                    initial={{opacity: 0, scale: 0.96}}
                                    animate={{opacity: 1, scale: 1}}
                                    src={images[index].src}
                                    alt={images[index].alt ?? ''}
                                    className="min-h-0 rounded-lg object-contain shadow-2xl"
                                />
                                {captions && images[index].alt && (
                                    <figcaption className="mt-3 rounded-full bg-white/10 px-4 py-1.5 text-sm text-white">
                                        {images[index].alt}
                                    </figcaption>
                                )}
                            </figure>
                            <button
                                type="button"
                                aria-label={t('common:next')}
                                onClick={(e) => {
                                    e.stopPropagation()
                                    step(1)
                                }}
                                className="absolute right-4 grid h-11 w-11 place-items-center rounded-full bg-white/10 text-white hover:bg-white/20"
                            >
                                <ChevronRight className="h-6 w-6" />
                            </button>
                            <span className="absolute bottom-4 left-1/2 -translate-x-1/2 rounded-full bg-white/10 px-3 py-1 text-sm text-white">
                                {index + 1} / {images.length}
                            </span>
                        </motion.div>
                    )}
                </AnimatePresence>,
                document.body,
            )}
        </>
    )
}
