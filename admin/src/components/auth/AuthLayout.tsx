import type {ReactNode} from 'react'
import {Link} from 'react-router-dom'
import {BrandWordmark} from '@/components/BrandLogo'
import {AuthTopControls} from './AuthTopControls'

/**
 * Full-viewport scaffold for the standalone auth screens (rendered outside the app shell): a calm
 * concentric-ring backdrop, the brand lockup top-left, theme/language controls top-right and the
 * form card centered.
 */
export function AuthLayout({children}: {children: ReactNode}) {
    return (
        <div className="relative flex min-h-dvh items-center justify-center overflow-hidden bg-surface-muted/30 px-5 py-20">
            <div aria-hidden className="pointer-events-none absolute inset-0 overflow-hidden">
                <div className="absolute left-1/2 top-1/2 h-[70vmin] w-[70vmin] -translate-x-1/2 -translate-y-1/2 rounded-full bg-primary/5 blur-3xl" />
                <div className="absolute left-1/2 top-1/2 h-[42vmin] w-[42vmin] -translate-x-1/2 -translate-y-1/2 rounded-full border border-primary/10" />
                <div className="absolute left-1/2 top-1/2 h-[66vmin] w-[66vmin] -translate-x-1/2 -translate-y-1/2 rounded-full border border-primary/[0.06]" />
                <div className="absolute left-1/2 top-1/2 h-[92vmin] w-[92vmin] -translate-x-1/2 -translate-y-1/2 rounded-full border border-primary/[0.04]" />
            </div>
            <Link to="/" className="absolute left-5 top-5 z-20 sm:left-6 sm:top-6">
                <BrandWordmark />
            </Link>
            <div className="absolute right-4 top-4 z-20 sm:right-6 sm:top-6">
                <AuthTopControls />
            </div>
            <div className="relative z-10 flex w-full justify-center">{children}</div>
        </div>
    )
}
