import {brand} from '@/config/brand'
import {asset} from '@/lib/asset'
import {cn} from '@/lib/cn'

const mark = asset('/brand/mark.svg')
const logo = asset('/brand/logo.svg')
const logoOnDark = asset('/brand/logo-white.svg')

/** A mark — favicon-sized lockup for the collapsed rail. */
export function BrandMark({className}: {className?: string}) {
    return <img src={mark} alt={brand.name} className={cn('h-8 w-8 shrink-0 object-contain', className)} />
}

/**
 * Full wordmark. `logo.svg` is for light surfaces; `logo-white.svg` for `.dark`
 * (app dark mode, or a dark sidebar).
 */
export function BrandWordmark({className}: {className?: string}) {
    return (
        <span className={cn('inline-flex items-center', className)}>
            <img src={logo} alt={brand.name} className="h-6 w-auto dark:hidden" />
            <img src={logoOnDark} alt={brand.name} className="hidden h-6 w-auto dark:block" />
        </span>
    )
}

/**
 * Sidebar lockup. The wordmark hides with `.sidebar-brand-text` when the rail
 * is minified; `.brand-mark` shows in that collapsed state only.
 */
export function BrandLockup() {
    return (
        <span className="flex min-w-0 items-center gap-2.5">
            <img src={mark} alt="" className="brand-mark h-8 w-8 shrink-0 object-contain" />
            <BrandWordmark className="sidebar-brand-text" />
        </span>
    )
}
