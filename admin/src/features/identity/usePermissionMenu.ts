import {menu, type MenuItem, type MenuSection} from '@/data/menu'
import {usePermission} from './PermissionGate'
import type {Permission} from './permissions'

export function filterMenu(sections: MenuSection[], can: (permission: Permission) => boolean): MenuSection[] {
    function items(nodes: MenuItem[]): MenuItem[] {
        return nodes.flatMap((item) => {
            if (item.requiredPermission && !can(item.requiredPermission)) return []
            if (!item.children) return [item]
            const children = items(item.children)
            return children.length ? [{...item, children}] : []
        })
    }
    return sections
        .map((section) => ({...section, items: items(section.items)}))
        .filter((section) => section.items.length > 0)
}
export function usePermissionMenu() {
    return filterMenu(menu, usePermission())
}
