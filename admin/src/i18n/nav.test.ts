import {readFileSync} from 'node:fs'
import {join} from 'node:path'
import {describe, expect, it} from 'vitest'
import {menu, type MenuItem} from '@/data/menu'

const nav = (lng: string): Record<string, string> =>
    JSON.parse(readFileSync(join(__dirname, '..', 'locales', lng, 'nav.json'), 'utf8'))
const keys = (items: MenuItem[]): string[] => items.flatMap((i) => [i.key, ...keys(i.children ?? [])])

describe('menu labels', () => {
    it.each(['vi', 'en'])('has a %s label for every menu key', (lng) => {
        const dict = nav(lng)
        for (const key of ['groupAccess', 'groupContent', ...menu.flatMap((s) => keys(s.items))]) {
            expect(dict[key], `${lng}:${key}`).toBeTruthy()
        }
    })
})
