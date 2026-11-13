import {useCallback, useState} from 'react'
import {AnimatePresence, motion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {Check, CreditCard, HelpCircle, Keyboard, LogOut, Settings, User} from 'lucide-react'
import {StatusDot, statusColor, type PresenceStatus} from '@/components/chat/StatusDot'
import {useDismiss} from '@/hooks/useDismiss'
import {usePresence} from '@/hooks/usePresence'
import {currentUser} from '@/data/user'
import {API_CONFIG} from '@/lib/api'
import {useToast} from '@/components/ui'
import {trackHeaderAction, trackNavigation, trackSettingsChange, track} from '@/lib/analytics'
import {EASE_OUT, popUp} from '@/lib/motion'
import {cn} from '@/lib/cn'

const PRESENCE: PresenceStatus[] = ['online', 'away', 'busy', 'offline']

const presenceLabel: Record<PresenceStatus, string> = {
    online: 'header:statusOnline',
    away: 'header:statusAway',
    busy: 'header:statusBusy',
    offline: 'header:statusOffline',
}

// Inner cascade — the panel pops via `popUp`, then its sections blur-fade + rise
// in sequence (delayChildren lets the panel settle first).
const menuList = {hidden: {}, visible: {transition: {delayChildren: 0.08, staggerChildren: 0.05}}}
const menuItem = {
    hidden: {opacity: 0, y: 8, filter: 'blur(6px)'},
    visible: {opacity: 1, y: 0, filter: 'blur(0px)', transition: {duration: 0.22, ease: EASE_OUT}},
}

/**
 * Header avatar dropdown — identity, account links, a presence switcher and
 * sign-out. The trigger (avatar + name) stays in the header; the panel pops
 * below it (origin-top-right `popUp`) and its sections cascade in. Account
 * links are stubbed; sign-out is real.
 */
export function ProfileMenu() {
    const {t} = useTranslation('header')
    const {toast} = useToast()
    const [open, setOpen] = useState(false)
    const {status, setPresence} = usePresence()
    const close = useCallback(() => setOpen(false), [])
    const ref = useDismiss<HTMLDivElement>(open, close)

    const items = [
        {key: 'profile', icon: User, label: t('header:profile')},
        {key: 'accountSettings', icon: Settings, label: t('header:accountSettings')},
        {key: 'billing', icon: CreditCard, label: t('header:billing')},
        {key: 'helpSupport', icon: HelpCircle, label: t('header:helpSupport')},
    ]

    function signOut() {
        track('sign_out', {location: 'profile_menu'})
        setOpen(false)
        localStorage.removeItem(API_CONFIG.tokenKey)
        toast({title: t('header:signedOut'), tone: 'neutral'})
        // No auth routes in the base app — stay on the current shell.
    }

    return (
        <div ref={ref} className="relative">
            <button
                onClick={() => {
                    if (!open) trackHeaderAction('open_profile')
                    setOpen((o) => !o)
                }}
                aria-label={t('header:myAccount')}
                aria-haspopup="menu"
                aria-expanded={open}
                className="ml-1 flex items-center gap-2 rounded-lg p-1 pr-2 transition-colors hover:bg-surface-muted"
            >
                <span className="relative">
                    <img
                        src={currentUser.avatar}
                        alt={t('header:userAvatar')}
                        className="h-8 w-8 rounded-full object-cover"
                    />
                    <StatusDot status={status} className="bottom-0 right-0 h-2.5 w-2.5" />
                </span>
                <span className="hidden max-w-[10rem] flex-col text-left leading-tight sm:flex">
                    <span className="truncate text-sm font-medium text-foreground">{currentUser.name}</span>
                    <span className="truncate text-xs text-muted-foreground">{t(currentUser.roleKey)}</span>
                </span>
            </button>

            <AnimatePresence>
                {open && (
                    <motion.div
                        variants={popUp}
                        initial="hidden"
                        animate="visible"
                        exit="exit"
                        role="menu"
                        className="absolute right-0 top-full z-50 mt-2 w-72 origin-top-right rounded-xl border border-border bg-surface p-2 shadow-2xl"
                    >
                        <motion.div variants={menuList} initial="hidden" animate="visible">
                            {/* Identity */}
                            <motion.div variants={menuItem} className="flex items-center gap-3 px-2 py-2">
                                <img
                                    src={currentUser.avatar}
                                    alt=""
                                    className="h-10 w-10 shrink-0 rounded-full object-cover"
                                />
                                <div className="flex min-w-0 flex-1 flex-col leading-tight">
                                    <span className="truncate text-sm font-semibold text-foreground">
                                        {currentUser.name}
                                    </span>
                                    <span className="truncate text-xs font-medium text-muted-foreground">
                                        {t(currentUser.roleKey)}
                                    </span>
                                    <span
                                        className="mt-0.5 truncate text-xs text-muted-foreground"
                                        title={currentUser.email}
                                    >
                                        {currentUser.email}
                                    </span>
                                </div>
                            </motion.div>

                            <motion.div variants={menuItem} className="my-1 border-t border-border" />

                            {/* Account links (stubbed) */}
                            <motion.ul variants={menuItem} className="flex flex-col gap-0.5">
                                {items.map(({key, icon: Icon, label}) => (
                                    <li key={key} role="none">
                                        <button
                                            role="menuitem"
                                            onClick={() => {
                                                trackNavigation('profile_menu', label, key)
                                                close()
                                            }}
                                            className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground"
                                        >
                                            <Icon className="h-4 w-4 shrink-0" />
                                            <span className="flex-1">{label}</span>
                                        </button>
                                    </li>
                                ))}
                                <li role="none">
                                    <button
                                        role="menuitem"
                                        onClick={() => {
                                            trackHeaderAction('open_shortcuts')
                                            close()
                                            window.dispatchEvent(new CustomEvent('open-shortcuts'))
                                        }}
                                        className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground"
                                    >
                                        <Keyboard className="h-4 w-4 shrink-0" />
                                        <span className="flex-1">{t('header:keyboardShortcuts')}</span>
                                        <kbd className="rounded border border-border bg-surface-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">
                                            ?
                                        </kbd>
                                    </button>
                                </li>
                            </motion.ul>

                            {/* Presence switcher */}
                            <motion.ul variants={menuItem} className="mt-0.5 flex flex-col gap-0.5">
                                {PRESENCE.map((s) => {
                                    const active = s === status
                                    return (
                                        <li key={s} role="none">
                                            <button
                                                role="menuitemradio"
                                                aria-checked={active}
                                                onClick={() => {
                                                    trackSettingsChange('presence', s)
                                                    setPresence(s)
                                                    close()
                                                }}
                                                className={cn(
                                                    'flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm transition-colors',
                                                    active
                                                        ? 'bg-primary/10 font-semibold text-foreground'
                                                        : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground',
                                                )}
                                            >
                                                <span
                                                    className={cn(
                                                        'h-2.5 w-2.5 shrink-0 rounded-full',
                                                        statusColor[s],
                                                    )}
                                                />
                                                <span className="flex-1">{t(presenceLabel[s])}</span>
                                                {active && (
                                                    <Check className="h-4 w-4 shrink-0 text-primary" />
                                                )}
                                            </button>
                                        </li>
                                    )
                                })}
                            </motion.ul>

                            <motion.div variants={menuItem} className="my-1 border-t border-border" />

                            {/* Sign out */}
                            <motion.button
                                variants={menuItem}
                                role="menuitem"
                                onClick={signOut}
                                className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm font-medium text-danger transition-colors hover:bg-danger/10"
                            >
                                <LogOut className="h-4 w-4 shrink-0" />
                                <span className="flex-1">{t('header:signOut')}</span>
                            </motion.button>
                        </motion.div>
                    </motion.div>
                )}
            </AnimatePresence>
        </div>
    )
}
