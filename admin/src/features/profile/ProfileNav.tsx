import {NavLink} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {UserRound} from 'lucide-react'
import {cn} from '@/lib/cn'

/** Settings-hub tab row from the template; Profile is the only tab until more account pages exist. */
export function ProfileNav() {
    const {t} = useTranslation()
    return (
        <div className="flex gap-1.5 overflow-x-auto py-2">
            <NavLink
                to="/profile"
                className={({isActive}) =>
                    cn(
                        'inline-flex shrink-0 items-center gap-2 rounded-lg px-3.5 py-2 text-sm font-medium transition-colors',
                        isActive
                            ? 'bg-primary text-primary-foreground shadow-sm'
                            : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground',
                    )
                }
            >
                <UserRound className="h-4 w-4 shrink-0" />
                {t('nav:profile')}
            </NavLink>
        </div>
    )
}
