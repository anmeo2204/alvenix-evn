import {BrandWordmark} from '@/components/BrandLogo'
import {brand} from '@/config/brand'
import {cn} from '@/lib/cn'

/** Shared brand lockup for loaders — matches the Sidebar/Header logo. */
export function SplashMark({tagline = false, className}: {tagline?: boolean; className?: string}) {
    return (
        <div className={cn('flex flex-col items-center gap-3 text-center', className)}>
            <BrandWordmark className="[&_img]:h-8" />
            {tagline && <p className="text-xs text-muted-foreground">{brand.tagline}</p>}
        </div>
    )
}
