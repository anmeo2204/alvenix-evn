import {useTranslation} from 'react-i18next'
import {PageHeader} from '@/layout/PageHeader'
import {ProfileHeader} from './ProfileHeader'
import {ProfileAside} from './ProfileAside'
import {PersonalPanel} from './PersonalPanel'
import {PasswordPanel} from './PasswordPanel'

/** Account page in the template's settings layout: header, then main column plus a right rail. */
export function ProfilePage() {
    const {t} = useTranslation('settings')

    return (
        <>
            <PageHeader title={t('nav:profile')} />
            <div className="space-y-4">
                <ProfileHeader />
                <div className="grid items-start gap-6 lg:grid-cols-[1fr_20rem]">
                    <div className="min-w-0 space-y-6">
                        <PersonalPanel />
                        <PasswordPanel />
                    </div>
                    <aside className="space-y-4 lg:sticky lg:top-32 lg:self-start">
                        <ProfileAside />
                    </aside>
                </div>
            </div>
        </>
    )
}
