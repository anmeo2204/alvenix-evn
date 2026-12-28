import type {ReactNode} from 'react'
import {Link} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {Check} from 'lucide-react'
import {BrandWordmark} from '@/components/BrandLogo'
import {HeroCanvas, RotatingWord} from '@/components/motion'
import {brand} from '@/config/brand'
import {AuthTopControls} from './AuthTopControls'

const FEATURES = ['showcaseFeat1', 'showcaseFeat2', 'showcaseFeat3']

/** Branded left panel (Login V1); stacks above the form on narrow screens. */
function Showcase() {
    const {t} = useTranslation('auth')
    return (
        <div className="relative flex flex-col justify-between gap-10 overflow-hidden bg-surface-muted/40 p-8 sm:p-10 xl:p-14">
            <HeroCanvas
                variant="lines"
                tones={['primary', 'info']}
                lineCount={26}
                parallax={false}
                className="opacity-70"
            />
            <Link to="/" className="relative z-10 inline-flex self-start">
                <BrandWordmark />
            </Link>
            <div className="relative z-10 max-w-md">
                <h2 className="text-3xl font-bold leading-tight tracking-tight text-foreground xl:text-4xl">
                    {t('showcaseTitle')}{' '}
                    <RotatingWord
                        className="text-primary"
                        words={[t('showcaseWord1'), t('showcaseWord2'), t('showcaseWord3')]}
                    />
                </h2>
                <p className="mt-4 text-base text-muted-foreground">{t('showcaseSubtitle')}</p>
                <ul className="mt-8 space-y-3">
                    {FEATURES.map((f) => (
                        <li key={f} className="flex items-center gap-3 text-sm text-foreground">
                            <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-primary/10 text-primary">
                                <Check className="h-3.5 w-3.5" strokeWidth={3} aria-hidden />
                            </span>
                            {t(f)}
                        </li>
                    ))}
                </ul>
            </div>
            <p className="relative z-10 text-xs text-muted-foreground">
                © {brand.name}. {t('showcaseFootnote')}
            </p>
        </div>
    )
}

/**
 * Standalone split scaffold for the login screen (outside the app shell): brand panel left, form
 * right on `lg+`; stacked on narrow screens. Theme/language controls pinned top-right.
 */
export function AuthLayout({children}: {children: ReactNode}) {
    return (
        <div className="relative grid min-h-dvh lg:grid-cols-[1fr_34rem] xl:grid-cols-[1fr_38rem]">
            <div className="absolute right-4 top-4 z-20 sm:right-6 sm:top-6">
                <AuthTopControls />
            </div>
            <Showcase />
            <div className="flex items-center justify-center bg-surface px-5 py-10 sm:px-8 lg:min-h-dvh">
                {children}
            </div>
        </div>
    )
}
