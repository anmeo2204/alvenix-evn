import {useTranslation} from 'react-i18next'
import {Avatar} from '@/components/ui'
import {useAuth} from '@/features/identity/useAuth'

/** Identity banner from the template's settings header, fed by the session (no cover/photo upload yet). */
export function ProfileHeader() {
    const {t} = useTranslation('settings')
    const {user, isDeveloper} = useAuth()
    const email = user?.email ?? ''
    const name = user?.display_name || email

    return (
        <div className="overflow-hidden rounded-2xl border border-border bg-surface">
            <div className="relative overflow-hidden bg-gradient-to-br from-primary to-info">
                <div aria-hidden className="absolute inset-0 bg-gradient-to-t from-black/50 to-transparent" />
                <div className="relative z-10 px-5 pb-5 pt-32 text-white sm:px-6 sm:pt-40">
                    <div className="flex items-end gap-4">
                        <Avatar name={name} size="xl" status="online" className="ring-4 ring-white/50" />
                        <div className="min-w-0 pb-1">
                            <div className="flex flex-wrap items-center gap-2">
                                <p className="truncate text-xl font-bold tracking-tight text-white drop-shadow">
                                    {name}
                                </p>
                                {isDeveloper && (
                                    <span className="rounded-full bg-white/15 px-2.5 py-0.5 text-xs font-medium text-white ring-1 ring-white/25 backdrop-blur">
                                        Developer
                                    </span>
                                )}
                            </div>
                            <p className="mt-1 text-xs text-white/85">{t('statusOnline')}</p>
                        </div>
                    </div>
                </div>
            </div>
        </div>
    )
}
