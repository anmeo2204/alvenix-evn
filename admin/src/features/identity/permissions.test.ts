import {describe, expect, it} from 'vitest'
import {isPermission, permissionCatalog} from './permissions'

describe('user administration catalog parity', () => {
    it.each(['users.read', 'users.manage', 'users.credentials.manage'])(
        'recognizes %s without implying a role grant',
        (permission) => {
            expect(isPermission(permission)).toBe(true)
            expect(permissionCatalog.filter((entry) => entry === permission)).toHaveLength(1)
        },
    )
})
