import {useRef, useState} from 'react'
import {cn} from '@/lib/cn'

interface ImageRevealSliderProps {
    before: string
    after: string
    beforeAlt?: string
    afterAlt?: string
    className?: string
}

/**
 * Before/after image comparison slider. Free implementation of the
 * `react-image-reveal-slider` example — a draggable handle clips the top image
 * via `clip-path`. Works with pointer drag and keyboard (arrow keys).
 */
export function ImageRevealSlider({
    before,
    after,
    beforeAlt = '',
    afterAlt = '',
    className,
}: ImageRevealSliderProps) {
    const ref = useRef<HTMLDivElement>(null)
    const [pos, setPos] = useState(50)
    const dragging = useRef(false)

    const setFromClientX = (clientX: number) => {
        const r = ref.current?.getBoundingClientRect()
        if (!r) return
        setPos(Math.max(0, Math.min(100, ((clientX - r.left) / r.width) * 100)))
    }

    return (
        <div
            ref={ref}
            className={cn(
                'relative aspect-video w-full select-none overflow-hidden rounded-xl border border-border',
                className,
            )}
            onPointerDown={(e) => {
                dragging.current = true
                e.currentTarget.setPointerCapture(e.pointerId)
                setFromClientX(e.clientX)
            }}
            onPointerMove={(e) => dragging.current && setFromClientX(e.clientX)}
            onPointerUp={() => (dragging.current = false)}
        >
            <img
                src={after}
                alt={afterAlt}
                loading="lazy"
                decoding="async"
                className="absolute inset-0 h-full w-full object-cover"
                draggable={false}
            />
            <img
                src={before}
                alt={beforeAlt}
                loading="lazy"
                decoding="async"
                className="absolute inset-0 h-full w-full object-cover"
                draggable={false}
                style={{clipPath: `inset(0 ${100 - pos}% 0 0)`}}
            />
            <div
                className="absolute inset-y-0 w-0.5 bg-white/80 shadow"
                style={{left: `${pos}%`}}
                aria-hidden
            />
            <button
                type="button"
                role="slider"
                aria-valuenow={Math.round(pos)}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-label="Reveal"
                onKeyDown={(e) => {
                    if (e.key === 'ArrowLeft') setPos((p) => Math.max(0, p - 5))
                    if (e.key === 'ArrowRight') setPos((p) => Math.min(100, p + 5))
                }}
                className="absolute top-1/2 flex h-9 w-9 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full border border-border bg-surface text-foreground shadow-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                style={{left: `${pos}%`}}
            >
                <span className="text-xs">⇄</span>
            </button>
        </div>
    )
}
