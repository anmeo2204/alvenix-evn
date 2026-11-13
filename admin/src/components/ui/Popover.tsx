import {cloneElement, useLayoutEffect, useRef, useState, type ReactElement, type ReactNode} from 'react'
import {createPortal} from 'react-dom'
import {AnimatePresence, motion} from 'motion/react'
import {popUp} from '@/lib/motion'
import {useDismiss} from '@/hooks/useDismiss'
import {cn} from '@/lib/cn'

export interface PopoverProps {
    /** The clickable trigger element (its onClick is preserved). */
    trigger: ReactElement<Record<string, unknown>>
    /** Panel content — a node, or a render fn receiving a `close` callback. */
    children: ReactNode | ((close: () => void) => ReactNode)
    /** Horizontal edge to anchor the panel to. */
    align?: 'start' | 'end'
    /** Vertical side the panel opens on — `'top'` drops up (e.g. a composer at the viewport bottom). */
    side?: 'top' | 'bottom'
    /**
     * Render the panel in a `document.body` portal (fixed-positioned) so it isn't clipped by a
     * scrollable/overflow ancestor (e.g. a kanban column). Repositions on scroll/resize to stay
     * anchored to the trigger.
     */
    portal?: boolean
    className?: string
}

/** Anchored floating panel. Click-outside + Esc dismiss via `useDismiss`. */
export function Popover({
    trigger,
    children,
    align = 'start',
    side = 'bottom',
    portal = false,
    className,
}: PopoverProps) {
    const [open, setOpen] = useState(false)
    const close = () => setOpen(false)
    const panelRef = useRef<HTMLDivElement>(null)
    const ref = useDismiss<HTMLDivElement>(open, close, portal ? [panelRef] : [])
    const [coords, setCoords] = useState<{top: number; left: number; side: 'top' | 'bottom'} | null>(null)

    // Position the portaled panel against the trigger, but VIEWPORT-AWARE: measure the panel and
    // flip above/below when the preferred side would overflow, then clamp horizontally on-screen.
    // Recomputes on scroll/resize so the panel stays anchored instead of detaching.
    useLayoutEffect(() => {
        if (!portal || !open) return
        const reposition = () => {
            if (!ref.current || !panelRef.current) return
            const gap = 8
            const r = ref.current.getBoundingClientRect()
            const panel = panelRef.current.getBoundingClientRect()
            const vw = document.documentElement.clientWidth
            const vh = document.documentElement.clientHeight
            const spaceBelow = vh - r.bottom
            const spaceAbove = r.top

            // Vertical: keep the requested side unless it doesn't fit and the other side has more room.
            let effSide = side
            if (side === 'bottom' && spaceBelow < panel.height + gap && spaceAbove > spaceBelow)
                effSide = 'top'
            if (side === 'top' && spaceAbove < panel.height + gap && spaceBelow > spaceAbove)
                effSide = 'bottom'

            // Horizontal: anchor to the start/end edge, then nudge back on-screen if it overflows.
            let left = align === 'end' ? r.right : r.left
            const panelLeft = align === 'end' ? left - panel.width : left
            if (panelLeft < gap) left += gap - panelLeft
            else if (panelLeft + panel.width > vw - gap) left -= panelLeft + panel.width - (vw - gap)

            setCoords({top: effSide === 'top' ? r.top - gap : r.bottom + gap, left, side: effSide})
        }
        reposition()
        window.addEventListener('scroll', reposition, true)
        window.addEventListener('resize', reposition)
        return () => {
            window.removeEventListener('scroll', reposition, true)
            window.removeEventListener('resize', reposition)
        }
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [portal, open, align, side])

    const triggerEl = cloneElement(trigger, {
        onClick: (e: React.MouseEvent) => {
            ;(trigger.props.onClick as ((e: React.MouseEvent) => void) | undefined)?.(e)
            setOpen((o) => !o)
        },
        'aria-haspopup': true,
        'aria-expanded': open,
    })

    const panelBase = 'z-50 min-w-[12rem] rounded-xl border border-border bg-surface p-1.5 shadow-xl'
    const content = typeof children === 'function' ? children(close) : children

    return (
        <div ref={ref} className="relative inline-flex">
            {triggerEl}
            {portal ? (
                open &&
                createPortal(
                    // A plain wrapper owns the fixed position + align/side shifts, so motion's
                    // animated `transform` (scale) can't clobber the positioning. Rendered while
                    // measuring (coords null) but hidden, so the flip decision has real dimensions.
                    <div
                        className="fixed z-50"
                        style={{
                            top: coords?.top ?? 0,
                            left: coords?.left ?? 0,
                            visibility: coords ? 'visible' : 'hidden',
                            transform:
                                align === 'end' || coords?.side === 'top'
                                    ? `translate(${align === 'end' ? '-100%' : '0'}, ${coords?.side === 'top' ? '-100%' : '0'})`
                                    : undefined,
                        }}
                    >
                        <motion.div
                            ref={panelRef}
                            variants={popUp}
                            initial="hidden"
                            animate="visible"
                            style={{
                                transformOrigin: `${coords?.side === 'top' ? 'bottom' : 'top'} ${align === 'end' ? 'right' : 'left'}`,
                            }}
                            className={cn(panelBase, className)}
                        >
                            {content}
                        </motion.div>
                    </div>,
                    document.body,
                )
            ) : (
                <AnimatePresence>
                    {open && (
                        <motion.div
                            ref={panelRef}
                            variants={popUp}
                            initial="hidden"
                            animate="visible"
                            exit="exit"
                            style={{
                                transformOrigin: `${side === 'top' ? 'bottom' : 'top'} ${align === 'end' ? 'right' : 'left'}`,
                            }}
                            className={cn(
                                panelBase,
                                'absolute',
                                side === 'top' ? 'bottom-full mb-2' : 'top-full mt-2',
                                align === 'end' ? 'right-0' : 'left-0',
                                className,
                            )}
                        >
                            {content}
                        </motion.div>
                    )}
                </AnimatePresence>
            )}
        </div>
    )
}
