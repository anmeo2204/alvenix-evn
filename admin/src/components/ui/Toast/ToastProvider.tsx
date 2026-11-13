import {createContext, useCallback, useContext, useMemo, useRef, useState, type ReactNode} from 'react'

export type ToastTone = 'neutral' | 'success' | 'warning' | 'danger' | 'info'
/** Card style: surface `default`, tone-filled `solid`, or left accent-bar `accent`. */
export type ToastVariant = 'default' | 'solid' | 'accent'

export interface ToastAction {
    label: string
    onClick: () => void
}

export interface ToastOptions {
    title: string
    description?: string
    tone?: ToastTone
    variant?: ToastVariant
    /** Auto-dismiss after N ms; pass 0 to keep it until dismissed. Default 4000. */
    duration?: number
    /** Inline action button (e.g. Undo) — clicking it also dismisses the toast. */
    action?: ToastAction
    /** Replace the tone icon — e.g. an <Avatar/> for message-style toasts. */
    icon?: ReactNode
    /** Show a countdown bar that drains over `duration` (hidden when sticky / reduced motion). */
    progress?: boolean
}

export interface Toast {
    id: number
    title: string
    description?: string
    tone: ToastTone
    variant: ToastVariant
    duration: number
    action?: ToastAction
    icon?: ReactNode
    progress?: boolean
}

interface ToastContextValue {
    toasts: Toast[]
    toast: (opts: ToastOptions) => number
    dismiss: (id: number) => void
}

const ToastContext = createContext<ToastContextValue | null>(null)

/** Cap the number of live toasts so the stack never grows unbounded. */
const MAX_TOASTS = 5
let counter = 0

export function ToastProvider({children}: {children: ReactNode}) {
    const [toasts, setToasts] = useState<Toast[]>([])
    const timers = useRef<Map<number, ReturnType<typeof setTimeout>>>(new Map())

    const dismiss = useCallback((id: number) => {
        setToasts((list) => list.filter((t) => t.id !== id))
        const timer = timers.current.get(id)
        if (timer) {
            clearTimeout(timer)
            timers.current.delete(id)
        }
    }, [])

    const toast = useCallback(
        (opts: ToastOptions) => {
            const id = ++counter
            const item: Toast = {
                id,
                title: opts.title,
                description: opts.description,
                tone: opts.tone ?? 'neutral',
                variant: opts.variant ?? 'default',
                duration: opts.duration ?? 4000,
                action: opts.action,
                icon: opts.icon,
                progress: opts.progress,
            }
            setToasts((list) => {
                const next = [...list, item]
                // Clear timers of toasts evicted by the cap so no orphan setTimeout lingers.
                if (next.length > MAX_TOASTS) {
                    for (const dropped of next.slice(0, next.length - MAX_TOASTS)) {
                        const timer = timers.current.get(dropped.id)
                        if (timer) {
                            clearTimeout(timer)
                            timers.current.delete(dropped.id)
                        }
                    }
                }
                return next.slice(-MAX_TOASTS)
            })
            if (item.duration > 0) {
                timers.current.set(
                    id,
                    setTimeout(() => dismiss(id), item.duration),
                )
            }
            return id
        },
        [dismiss],
    )

    const value = useMemo(() => ({toasts, toast, dismiss}), [toasts, toast, dismiss])

    return <ToastContext.Provider value={value}>{children}</ToastContext.Provider>
}

/** Fire toasts from anywhere: `const { toast } = useToast()`. */
export function useToast() {
    const ctx = useContext(ToastContext)
    if (!ctx) throw new Error('useToast must be used within <ToastProvider>')
    return {toast: ctx.toast, dismiss: ctx.dismiss}
}

/** Internal — the Toaster reads the live list. */
export function useToastList() {
    const ctx = useContext(ToastContext)
    if (!ctx) throw new Error('useToastList must be used within <ToastProvider>')
    return ctx
}
