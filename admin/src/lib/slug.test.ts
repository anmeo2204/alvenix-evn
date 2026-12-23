import {describe, expect, it} from 'vitest'
import {slugify} from './slug'

describe('slugify', () => {
    it.each([
        ['Hello World', 'hello-world'],
        ['Bài viết đầu tiên', 'bai-viet-dau-tien'],
        ['ĐƯỜNG Đi', 'duong-di'],
        ['a  ,.! b', 'a-b'],
        ['--a--', 'a'],
        ['😀', ''],
        ['日本語', ''],
    ])('%s -> %s', (input, expected) => expect(slugify(input)).toBe(expected))

    it('caps at 255 without trailing dash', () => {
        const out = slugify(`${'a'.repeat(254)} b`)
        expect(out).toBe('a'.repeat(254))
        expect(slugify('a '.repeat(300)).length).toBeLessThanOrEqual(255)
        expect(slugify('a '.repeat(300))).toMatch(/^[a-z0-9-]+$/)
    })
})
