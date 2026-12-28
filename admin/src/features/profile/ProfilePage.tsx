import {useTranslation} from 'react-i18next'
import {PageHeader} from '@/layout/PageHeader'
import {ProfileHeader} from './ProfileHeader'
import {PersonalPanel} from './PersonalPanel'
import {PasswordPanel} from './PasswordPanel'

/** Account page: the template's profile layout with the fields the API supports. */
export function ProfilePage() {
    const {t} = useTranslation('settings')

    return (
        <>
            <PageHeader title={t('nav:profile')} />
            <div className="space-y-6">
                <ProfileHeader />
                <PersonalPanel />
                <PasswordPanel />
            </div>
        </>
    )
}
