import {useNavigate} from 'react-router-dom'
import {motion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {LogOut, Settings} from 'lucide-react'
import {springSnappy} from '@/lib/motion'
import {StatusDot} from '@/components/chat/StatusDot'
import {usePresence} from '@/hooks/usePresence'
import {currentUser} from '@/data/user'
import {useAuth} from '@/features/identity/useAuth'
import {useSignOut} from '@/features/identity/useSignOut'

/**
 * Sidebar footer card — avatar + identity + presence, with quick Settings and
 * Sign-out actions. Pinned to the bottom of the sidebar (the nav above is
 * `flex-1`). In the minified rail only the avatar shows (text/actions carry
 * `nav-label`, which the rail hides until hover-expand).
 */
export function SidebarUserCard() {
    const {t} = useTranslation(['header'])
    const navigate = useNavigate()
    const {status} = usePresence()
    const {user} = useAuth()
    const signOut = useSignOut()

    return (
        <div className="sidebar-user shrink-0 border-t border-border p-3">
            <div className="flex items-center gap-3">
                <span className="relative shrink-0">
                    <motion.img
                        whileHover={{scale: 1.08}}
                        transition={springSnappy}
                        src={currentUser.avatar}
                        alt=""
                        className="h-9 w-9 rounded-full object-cover"
                    />
                    <StatusDot status={status} className="bottom-0 right-0 h-2.5 w-2.5" />
                </span>
                <div className="nav-label min-w-0 flex-1 leading-tight">
                    <p className="truncate text-sm font-semibold text-foreground" title={user?.email}>
                        {user?.email}
                    </p>
                </div>
                <div className="nav-label flex shrink-0 items-center gap-0.5">
                    <button
                        onClick={() => navigate('/')}
                        aria-label={t('header:accountSettings')}
                        className="rounded-lg p-1.5 text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground"
                    >
                        <Settings className="h-4 w-4" />
                    </button>
                    <button
                        onClick={() => void signOut()}
                        aria-label={t('header:signOut')}
                        className="rounded-lg p-1.5 text-muted-foreground transition-colors hover:bg-danger/10 hover:text-danger"
                    >
                        <LogOut className="h-4 w-4" />
                    </button>
                </div>
            </div>
        </div>
    )
}
