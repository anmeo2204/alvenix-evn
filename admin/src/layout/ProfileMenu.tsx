import {useCallback, useState} from 'react'
import {AnimatePresence, motion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {Link} from 'react-router-dom'
import {Keyboard, LogOut, User, UserRound} from 'lucide-react'
import {useDismiss} from '@/hooks/useDismiss'
import {useAuth} from '@/features/identity/useAuth'
import {useSignOut} from '@/features/identity/useSignOut'
import {trackHeaderAction, track} from '@/lib/analytics'
import {EASE_OUT, popUp} from '@/lib/motion'

// Inner cascade — the panel pops via `popUp`, then its sections blur-fade + rise
// in sequence (delayChildren lets the panel settle first).
const menuList = {hidden: {}, visible: {transition: {delayChildren: 0.08, staggerChildren: 0.05}}}
const menuItem = {
    hidden: {opacity: 0, y: 8, filter: 'blur(6px)'},
    visible: {opacity: 1, y: 0, filter: 'blur(0px)', transition: {duration: 0.22, ease: EASE_OUT}},
}

/** Session identity, keyboard shortcuts and sign-out. */
export function ProfileMenu() {
    const {t} = useTranslation('header')
    const {user} = useAuth()
    const requestSignOut = useSignOut()
    const [open, setOpen] = useState(false)
    const close = useCallback(() => setOpen(false), [])
    const ref = useDismiss<HTMLDivElement>(open, close)

    function signOut() {
        track('sign_out', {location: 'profile_menu'})
        setOpen(false)
        void requestSignOut()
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
                <User aria-hidden="true" className="h-8 w-8 text-muted-foreground" />
                <span className="hidden max-w-[12rem] truncate text-sm font-medium text-foreground sm:block">
                    {user?.email}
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
                                <User
                                    aria-hidden="true"
                                    className="h-10 w-10 shrink-0 text-muted-foreground"
                                />
                                <div className="flex min-w-0 flex-1 flex-col leading-tight">
                                    <span
                                        className="truncate text-sm font-semibold text-foreground"
                                        title={user?.email}
                                    >
                                        {user?.email}
                                    </span>
                                </div>
                            </motion.div>

                            <motion.div variants={menuItem} className="my-1 border-t border-border" />

                            {/* Keyboard shortcuts */}
                            <motion.ul variants={menuItem} className="flex flex-col gap-0.5">
                                <li role="none">
                                    <Link
                                        to="/profile"
                                        role="menuitem"
                                        onClick={close}
                                        className="flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-left text-sm text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground"
                                    >
                                        <UserRound className="h-4 w-4 shrink-0" />
                                        <span className="flex-1">{t('header:profile')}</span>
                                    </Link>
                                </li>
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
