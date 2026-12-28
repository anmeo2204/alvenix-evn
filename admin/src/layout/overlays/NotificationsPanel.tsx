import {useEffect, useMemo, useState} from 'react'
import {AnimatePresence, motion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {
    AlertTriangle,
    AtSign,
    BellOff,
    Check,
    CheckCheck,
    MessageSquare,
    Settings,
    ShoppingBag,
    UserPlus,
    X,
    type LucideIcon,
} from 'lucide-react'
import type {AppNotification, NotificationStatus, NotificationType} from '@/data/notifications'
import {Button} from '@/components/ui'
import {SwipeRow} from '@/components/motion'
import {fade, slideInRight, staggerContainer, staggerItem} from '@/lib/motion'
import {cn} from '@/lib/cn'

interface NotificationsPanelProps {
    open: boolean
    onClose: () => void
    notifications: AppNotification[]
    unreadCount: number
    markRead: (id: string) => void
    markAllRead: () => void
    resolve: (id: string, status: NotificationStatus) => void
}

type Filter = 'all' | 'unread' | 'mentions'

/**
 * Per type: the lucide icon, a soft tint for the standalone icon circle (no
 * avatar), and a solid `badge` color for the small corner badge over an avatar.
 */
const typeMeta: Record<NotificationType, {icon: LucideIcon; className: string; badge: string}> = {
    order: {
        icon: ShoppingBag,
        className: 'bg-primary/10 text-primary',
        badge: 'bg-primary text-primary-foreground',
    },
    mention: {icon: AtSign, className: 'bg-info/10 text-info', badge: 'bg-info text-white'},
    message: {icon: MessageSquare, className: 'bg-info/10 text-info', badge: 'bg-info text-white'},
    request: {icon: UserPlus, className: 'bg-warning/10 text-warning', badge: 'bg-warning text-white'},
    system: {
        icon: Settings,
        className: 'bg-surface-muted text-muted-foreground',
        badge: 'bg-surface-muted text-foreground',
    },
    alert: {icon: AlertTriangle, className: 'bg-warning/10 text-warning', badge: 'bg-warning text-white'},
}

function NotificationRow({
    n,
    onRead,
    onResolve,
}: {
    n: AppNotification
    onRead: () => void
    onResolve: (status: NotificationStatus) => void
}) {
    const {t} = useTranslation('notifications')
    const meta = typeMeta[n.type]
    const Icon = meta.icon
    const showActions = n.type === 'request' && !n.status

    return (
        <motion.li variants={staggerItem}>
            <SwipeRow onSwipe={onRead} actionLabel={t('notifications:markRead')}>
                <div
                    onClick={onRead}
                    className={cn(
                        'group relative flex w-full cursor-pointer items-start gap-3 overflow-hidden rounded-xl bg-surface px-3 py-3 text-left transition-colors hover:bg-surface-muted',
                        !n.read && 'bg-primary/[0.06]',
                    )}
                >
                    {n.avatar ? (
                        <span className="relative shrink-0">
                            <img src={n.avatar} alt="" className="h-10 w-10 rounded-full object-cover" />
                            <span
                                className={cn(
                                    'absolute -bottom-1 -right-1 flex h-5 w-5 items-center justify-center rounded-full ring-2 ring-surface',
                                    meta.badge,
                                )}
                            >
                                <Icon className="h-3 w-3" />
                            </span>
                        </span>
                    ) : (
                        <span
                            className={cn(
                                'flex h-10 w-10 shrink-0 items-center justify-center rounded-full',
                                meta.className,
                            )}
                        >
                            <Icon className="h-5 w-5" />
                        </span>
                    )}

                    <span className="min-w-0 flex-1">
                        <span className="flex items-baseline justify-between gap-2">
                            <span className="truncate text-sm font-semibold text-foreground">
                                {t(`notifications:${n.titleKey}`)}
                            </span>
                            <span className="shrink-0 text-xs text-muted-foreground">{n.time}</span>
                        </span>
                        <span className="mt-0.5 line-clamp-2 block text-xs text-muted-foreground">
                            {t(`notifications:${n.bodyKey}`)}
                        </span>

                        {/* Approve / reject for pending requests */}
                        {showActions && (
                            <span
                                className="mt-2 flex items-center gap-2"
                                onClick={(e) => e.stopPropagation()}
                            >
                                <Button size="sm" onClick={() => onResolve('approved')}>
                                    <Check className="h-3.5 w-3.5" />
                                    {t('notifications:approve')}
                                </Button>
                                <Button size="sm" variant="outline" onClick={() => onResolve('rejected')}>
                                    {t('notifications:reject')}
                                </Button>
                            </span>
                        )}

                        {/* Resolved state */}
                        {n.status && (
                            <span
                                className={cn(
                                    'mt-2 inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-semibold',
                                    n.status === 'approved'
                                        ? 'bg-success/10 text-success'
                                        : 'bg-danger/10 text-danger',
                                )}
                            >
                                {n.status === 'approved' && <Check className="h-3 w-3" />}
                                {t(`notifications:${n.status}`)}
                            </span>
                        )}
                    </span>

                    {!n.read && (
                        <span className="mt-1.5 h-2 w-2 shrink-0 rounded-full bg-primary" aria-hidden />
                    )}
                </div>
            </SwipeRow>
        </motion.li>
    )
}

export function NotificationsPanel({
    open,
    onClose,
    notifications,
    unreadCount,
    markRead,
    markAllRead,
    resolve,
}: NotificationsPanelProps) {
    const {t} = useTranslation(['notifications', 'common'])
    const [filter, setFilter] = useState<Filter>('all')

    // Close on Escape (mirrors the LanguageMenu keydown pattern).
    useEffect(() => {
        if (!open) return
        const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
        document.addEventListener('keydown', onKey)
        return () => document.removeEventListener('keydown', onKey)
    }, [open, onClose])

    const filtered = useMemo(() => {
        if (filter === 'unread') return notifications.filter((n) => !n.read)
        if (filter === 'mentions')
            return notifications.filter((n) => n.type === 'mention' || n.type === 'message')
        return notifications
    }, [notifications, filter])

    const tabs: Filter[] = ['all', 'unread', 'mentions']

    const handleMarkAll = () => {
        markAllRead()
        onClose()
    }

    return (
        <AnimatePresence>
            {open && (
                <div className="relative z-50">
                    <motion.div
                        variants={fade}
                        initial="hidden"
                        animate="visible"
                        exit="exit"
                        onClick={onClose}
                        className="fixed inset-0 bg-black/40"
                        aria-hidden
                    />
                    <motion.aside
                        variants={slideInRight}
                        initial="hidden"
                        animate="visible"
                        exit="exit"
                        className="fixed inset-y-0 right-0 flex w-[26rem] max-w-[90vw] flex-col bg-surface shadow-xl"
                        role="dialog"
                        aria-label={t('notifications:title')}
                    >
                        <div className="flex items-center justify-between border-b border-border px-5 py-4">
                            <div className="flex items-center gap-2">
                                <h2 className="text-sm font-semibold text-foreground">
                                    {t('notifications:title')}
                                </h2>
                                {unreadCount > 0 && (
                                    <span className="flex h-5 min-w-5 items-center justify-center rounded-full bg-primary px-1.5 text-[11px] font-bold text-primary-foreground">
                                        {unreadCount}
                                    </span>
                                )}
                            </div>
                            <button
                                onClick={onClose}
                                className="rounded-lg p-1.5 text-muted-foreground hover:bg-surface-muted"
                                aria-label={t('common:close')}
                            >
                                <X className="h-5 w-5" />
                            </button>
                        </div>

                        <div className="flex gap-1 border-b border-border px-3 py-2">
                            {tabs.map((tab) => (
                                <button
                                    key={tab}
                                    onClick={() => setFilter(tab)}
                                    aria-pressed={filter === tab}
                                    className={cn(
                                        'rounded-lg px-3 py-1.5 text-xs font-medium transition-colors',
                                        filter === tab
                                            ? 'bg-primary/10 text-primary'
                                            : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground',
                                    )}
                                >
                                    {t(`notifications:tab_${tab}`)}
                                </button>
                            ))}
                        </div>

                        <div className="customizer-scroll flex-1 p-2">
                            {filtered.length > 0 ? (
                                <motion.ul
                                    variants={staggerContainer}
                                    initial="hidden"
                                    animate="visible"
                                    className="space-y-1"
                                >
                                    {filtered.map((n) => (
                                        <NotificationRow
                                            key={n.id}
                                            n={n}
                                            onRead={() => markRead(n.id)}
                                            onResolve={(status) => resolve(n.id, status)}
                                        />
                                    ))}
                                </motion.ul>
                            ) : (
                                <div className="flex h-full flex-col items-center justify-center gap-3 px-6 py-10 text-center">
                                    <span className="flex h-12 w-12 items-center justify-center rounded-full bg-surface-muted text-muted-foreground">
                                        <BellOff className="h-6 w-6" />
                                    </span>
                                    <p className="text-sm text-muted-foreground">
                                        {t('notifications:empty')}
                                    </p>
                                </div>
                            )}
                        </div>

                        <div className="border-t border-border p-4">
                            <Button
                                variant="outline"
                                className="w-full"
                                onClick={handleMarkAll}
                                disabled={unreadCount === 0}
                            >
                                <CheckCheck className="h-4 w-4" />
                                {t('notifications:markAllRead')}
                            </Button>
                        </div>
                    </motion.aside>
                </div>
            )}
        </AnimatePresence>
    )
}
