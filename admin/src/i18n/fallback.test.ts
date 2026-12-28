import {readdirSync, readFileSync} from 'node:fs'
import {join} from 'node:path'
import {describe, expect, it, vi} from 'vitest'
import i18n from '@/i18n'

const root = join(__dirname, '..', 'locales')
const load = (lng: string, ns: string): Record<string, string> =>
    JSON.parse(readFileSync(join(root, lng, `${ns}.json`), 'utf8'))
const placeholders = (s: string) => (s.match(/{{\s*\w+\s*}}|<\/?b>/g) ?? []).sort()

describe('i18n fallback to en', () => {
    it('uses vi where translated and en for missing keys and namespaces', async () => {
        await i18n.changeLanguage('vi')
        await i18n.loadNamespaces(['users', 'forms'])
        expect(i18n.t('users:title')).toBe('Người dùng')
        // `forms` has no vi file: loader must not reject and en must be used.
        const forms = load('en', 'forms')
        const key = Object.keys(forms)[0]
        expect(i18n.t(`forms:${key}`)).toBe(forms[key])
        // Key absent from the vi bundle falls back to en, never the raw key.
        i18n.addResource('en', 'users', 'onlyInEn', 'English only')
        expect(i18n.t('users:onlyInEn')).toBe('English only')
        await i18n.changeLanguage('en')
    })

    it('treats unsupported languages as en', async () => {
        await i18n.changeLanguage('fr')
        expect(i18n.resolvedLanguage).toBe('en')
        expect(document.documentElement.lang).toBe('en')
        expect(i18n.t('users:title')).toBe('Users')
        await i18n.changeLanguage('en')
    })

    it('has no orphan vi keys and keeps placeholders', () => {
        for (const file of readdirSync(join(root, 'vi'))) {
            const ns = file.replace('.json', '')
            const en = load('en', ns)
            for (const [k, v] of Object.entries(load('vi', ns))) {
                expect(en, `${ns}:${k}`).toHaveProperty([k])
                expect(placeholders(v), `${ns}:${k}`).toEqual(placeholders(en[k]))
            }
        }
    })

    it('starts in vi on first visit even when the browser is English', async () => {
        vi.resetModules()
        localStorage.clear()
        vi.spyOn(window.navigator, 'language', 'get').mockReturnValue('en-US')
        vi.spyOn(window.navigator, 'languages', 'get').mockReturnValue(['en-US', 'en'])
        const {default: fresh} = await import('@/i18n')
        expect(fresh.resolvedLanguage).toBe('vi')
        expect(fresh.t('users:title')).toBe('Người dùng')
        // vi has no `forms` file: shows English, not the raw key.
        const forms = load('en', 'forms')
        const key = Object.keys(forms)[0]
        expect(fresh.t(`forms:${key}`)).toBe(forms[key])
    })

    it('ignores the legacy auto-cached `language` key', async () => {
        vi.resetModules()
        localStorage.setItem('language', 'en')
        const {default: fresh} = await import('@/i18n')
        expect(fresh.resolvedLanguage).toBe('vi')
    })

    it('keeps an explicit English choice across reloads', async () => {
        vi.resetModules()
        localStorage.setItem('ui-language', 'en')
        const {default: fresh} = await import('@/i18n')
        expect(fresh.resolvedLanguage).toBe('en')
        // Init alone must not write the key; only the picker does.
        localStorage.clear()
        await fresh.changeLanguage('vi')
        expect(localStorage.getItem('ui-language')).toBeNull()
    })
})
