import {useTranslation} from 'react-i18next'

const actionOf = (p: string) => (p.includes('.') ? p.slice(p.indexOf('.') + 1) : p)

/** "Content · Read" for a known resource, the raw name otherwise (e.g. an orphan permission). */
export function usePermissionLabel() {
    const {t} = useTranslation('roles')
    return (p: string) => {
        const resource = t(`resource.${p.split('.')[0]}`, {defaultValue: ''})
        return resource ? `${resource} · ${t(`action.${actionOf(p)}`, {defaultValue: actionOf(p)})}` : p
    }
}
