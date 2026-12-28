import type {ReactNode} from 'react'
import {useTranslation} from 'react-i18next'
import {ChevronRight, Keyboard, LifeBuoy, ShieldCheck} from 'lucide-react'
import {Badge} from '@/components/ui'
import {useAuth} from '@/features/identity/useAuth'

function HelpRow({icon, label, onClick}: {icon: ReactNode; label: string; onClick: () => void}) {
    return (
        <button
            type="button"
            onClick={onClick}
            className="flex w-full items-center gap-3 rounded-lg px-3 py-2 text-sm text-foreground transition-colors hover:bg-surface-muted"
        >
            <span className="text-muted-foreground [&>svg]:h-4 [&>svg]:w-4">{icon}</span>
            <span className="flex-1 text-left">{label}</span>
            <ChevronRight className="h-4 w-4 text-muted-foreground" />
        </button>
    )
}

/** Right rail from the template: an account summary card and a help card. */
export function ProfileAside() {
    const {t} = useTranslation('settings')
    const {user, isDeveloper} = useAuth()
    return (
        <>
            <div className="overflow-hidden rounded-2xl border border-border bg-surface">
                <div className="flex items-center gap-2.5 border-b border-border bg-gradient-to-br from-primary/10 to-info/5 px-5 py-4">
                    <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-primary text-primary-foreground">
                        <ShieldCheck className="h-4 w-4" />
                    </span>
                    <p className="font-display text-base font-bold text-foreground">{t('asideAccount')}</p>
                </div>
                <dl className="space-y-3 p-5 text-sm">
                    <div className="flex items-center justify-between gap-3">
                        <dt className="text-muted-foreground">{t('email')}</dt>
                        <dd className="truncate font-medium text-foreground" title={user?.email}>
                            {user?.email}
                        </dd>
                    </div>
                    <div className="flex items-center justify-between gap-3">
                        <dt className="text-muted-foreground">{t('asideRole')}</dt>
                        <dd>
                            <Badge tone="primary">{t(isDeveloper ? 'roleDeveloper' : 'roleMember')}</Badge>
                        </dd>
                    </div>
                    <div className="flex items-center justify-between gap-3">
                        <dt className="text-muted-foreground">{t('asideStatus')}</dt>
                        <dd>
                            <Badge tone="success" variant="dot">
                                {t('users:active')}
                            </Badge>
                        </dd>
                    </div>
                </dl>
            </div>

            <div className="overflow-hidden rounded-2xl border border-border bg-surface">
                <div className="relative overflow-hidden bg-gradient-to-br from-primary to-info px-5 py-4 text-white">
                    <div
                        aria-hidden
                        className="absolute -right-6 -top-8 h-24 w-24 rounded-full bg-white/15 blur-2xl"
                    />
                    <span className="relative flex h-9 w-9 items-center justify-center rounded-lg bg-white/20 ring-1 ring-white/30">
                        <LifeBuoy className="h-5 w-5" />
                    </span>
                    <p className="relative mt-2.5 text-sm font-semibold">{t('asideHelpTitle')}</p>
                    <p className="relative mt-0.5 text-xs text-white/85">{t('asideHelpBody')}</p>
                </div>
                <div className="p-2">
                    <HelpRow
                        icon={<Keyboard />}
                        label={t('asideShortcuts')}
                        onClick={() => window.dispatchEvent(new CustomEvent('open-shortcuts'))}
                    />
                </div>
            </div>
        </>
    )
}
