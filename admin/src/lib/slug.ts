import {useState} from 'react'

export function slugify(text: string): string {
    return text
        .replace(/[đĐ]/g, 'd')
        .normalize('NFD')
        .replace(/[\u0300-\u036f]/g, '')
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, '-')
        .replace(/^-+/, '')
        .slice(0, 255)
        .replace(/-+$/, '')
}

// Slug follows the name only on create, until the user types in the slug field; clearing it resumes following.
export function useSlug(initial: string | undefined) {
    const creating = initial === undefined
    const [slug, setSlug] = useState(initial ?? '')
    const [manual, setManual] = useState(false)
    return {
        slug,
        onName: (name: string) => {
            if (creating && !manual) setSlug(slugify(name))
        },
        onSlug: (value: string) => {
            setSlug(value)
            setManual(value !== '')
        },
    }
}
