import {useId, type ReactNode} from 'react'
import {X} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {SheetModal} from '@/components/motion'
import {cn} from '@/lib/cn'

/** Dialog width on ≥sm screens; `full` fills the viewport (minus padding). */
export type ModalSize = 'sm' | 'md' | 'lg' | 'xl' | 'full'

const sizeClass: Record<ModalSize, string> = {
    sm: 'sm:max-w-sm',
    md: 'sm:max-w-lg',
    lg: 'sm:max-w-2xl',
    xl: 'sm:max-w-4xl',
    full: 'sm:h-full sm:max-h-full sm:max-w-full',
}

export interface ModalProps {
    open: boolean
    onClose: () => void
    title?: ReactNode
    description?: ReactNode
    children?: ReactNode
    /** Right-aligned footer slot (e.g. action Buttons). */
    footer?: ReactNode
    size?: ModalSize
    className?: string
}

/**
 * Titled dialog built on the responsive `SheetModal` (centered on desktop,
 * drag-to-dismiss bottom sheet on mobile). Backdrop click + Esc close it.
 */
export function Modal({
    open,
    onClose,
    title,
    description,
    children,
    footer,
    size = 'md',
    className,
}: ModalProps) {
    const {t} = useTranslation('common')
    const titleId = useId()
    return (
        <SheetModal
            open={open}
            onClose={onClose}
            labelledBy={title ? titleId : undefined}
            // Always a flex column: header/footer keep their natural height and the BODY becomes the
            // scroll region, so a tall modal can never push the footer past SheetModal's
            // max-h + overflow-hidden. Short modals still hug their content (max-height container).
            className={cn('flex flex-col', sizeClass[size], className)}
        >
            {(title || description) && (
                <div className="flex shrink-0 items-start justify-between gap-4 border-b border-border px-5 py-4">
                    <div className="min-w-0">
                        {title && (
                            <h2 id={titleId} className="text-base font-semibold text-foreground">
                                {title}
                            </h2>
                        )}
                        {description && <p className="mt-0.5 text-sm text-muted-foreground">{description}</p>}
                    </div>
                    <button
                        type="button"
                        onClick={onClose}
                        aria-label={t('common:close')}
                        className="-mr-1 shrink-0 rounded-lg p-1.5 text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground"
                    >
                        <X className="h-4 w-4" />
                    </button>
                </div>
            )}
            <div className="min-h-0 flex-1 overflow-y-auto px-5 py-4">{children}</div>
            {footer && (
                <div className="flex shrink-0 flex-wrap justify-end gap-2 border-t border-border px-5 py-4">
                    {footer}
                </div>
            )}
        </SheetModal>
    )
}
