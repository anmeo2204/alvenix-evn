import type {ReactNode} from 'react'
import {useState} from 'react'
import {useNavigate} from 'react-router-dom'
import {useTranslation} from 'react-i18next'
import {motion, useReducedMotion} from 'motion/react'
import {ArrowLeft, ChevronRight, Home, LayoutDashboard, LifeBuoy, Search} from 'lucide-react'
import {Button, Input} from '@/components/ui'
import {HeroCanvas, Stagger, StaggerItem} from '@/components/motion'
import {EASE_OUT} from '@/lib/motion'
import {useDocumentTitle} from '@/hooks/useDocumentTitle'
import {useFixedFooterHeight} from '@/hooks/useFixedFooterHeight'
import {cn} from '@/lib/cn'

export type ErrorTone = 'primary' | 'danger' | 'warning' | 'info'
type CanvasTone = 'primary' | 'info' | 'success' | 'warning' | 'danger'

/** Per-tone: canvas colours, the shimmer gradient (with a repeated stop for a seamless loop), link. */
const TONE: Record<ErrorTone, {canvas: CanvasTone[]; gradient: string; link: string}> = {
    primary: {
        canvas: ['primary', 'info'],
        gradient: 'from-primary via-info to-primary',
        link: 'text-primary',
    },
    danger: {
        canvas: ['danger', 'warning'],
        gradient: 'from-danger via-warning to-danger',
        link: 'text-danger',
    },
    warning: {
        canvas: ['warning', 'primary'],
        gradient: 'from-warning via-primary to-warning',
        link: 'text-warning',
    },
    info: {canvas: ['info', 'primary'], gradient: 'from-info via-primary to-info', link: 'text-info'},
}

/** Popular destinations for the side panel — labels reuse the `nav` namespace. */
const POPULAR = [{to: '/', icon: LayoutDashboard, navKey: 'home'}]

/** The oversized error code in JetBrains Mono with a slow gradient shimmer sweep. */
function ShimmerNumber({code, gradient, reduce}: {code: string; gradient: string; reduce: boolean}) {
    return (
        <motion.span
            className={cn(
                'font-numeral inline-block bg-gradient-to-r bg-clip-text text-[5.5rem] font-bold leading-none tracking-tight text-transparent [background-size:200%_auto] sm:text-[8rem] lg:text-[9rem]',
                gradient,
            )}
            animate={reduce ? undefined : {backgroundPositionX: ['0%', '-200%']}}
            transition={{duration: 6, repeat: Infinity, ease: 'linear'}}
        >
            {code}
        </motion.span>
    )
}

/** Right-side panel: filterable search over a list of popular destinations. */
function SidePanel() {
    const {t} = useTranslation('errors')
    const {t: tn} = useTranslation('nav')
    const navigate = useNavigate()
    const [q, setQ] = useState('')
    const query = q.trim().toLowerCase()
    const items = POPULAR.filter((p) => tn(p.navKey).toLowerCase().includes(query))

    return (
        <motion.div
            className="mx-auto w-full max-w-sm rounded-2xl border border-border bg-surface/70 p-5 text-left shadow-sm backdrop-blur-sm lg:mx-0"
            initial={{opacity: 0, y: 12}}
            animate={{opacity: 1, y: 0}}
            transition={{duration: 0.5, delay: 0.25, ease: EASE_OUT}}
        >
            <div className="relative">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                    value={q}
                    onChange={(e) => setQ(e.target.value)}
                    placeholder={t('searchPlaceholder')}
                    className="pl-9"
                />
            </div>
            <p className="mt-4 text-xs font-medium uppercase tracking-wide text-muted-foreground">
                {t('popularTitle')}
            </p>
            <ul className="mt-2 space-y-1">
                {items.length ? (
                    items.map(({to, icon: Icon, navKey}) => (
                        <li key={to}>
                            <button
                                type="button"
                                onClick={() => navigate(to)}
                                className="flex w-full items-center gap-3 rounded-lg px-2.5 py-2 text-sm text-foreground transition-colors hover:bg-surface-muted"
                            >
                                <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-surface-muted text-muted-foreground">
                                    <Icon className="h-4 w-4" />
                                </span>
                                <span className="flex-1 text-left">{tn(navKey)}</span>
                                <ChevronRight className="h-4 w-4 text-muted-foreground" />
                            </button>
                        </li>
                    ))
                ) : (
                    <li className="px-2.5 py-6 text-center text-sm text-muted-foreground">
                        {t('noResults')}
                    </li>
                )}
            </ul>
        </motion.div>
    )
}

interface ErrorLayoutProps {
    docTitle: string
    tone: ErrorTone
    code: string
    title: string
    description: string
    /** Animated themed watermark rendered (centred) behind the number. */
    decoration?: ReactNode
    /** Optional block between the actions and the support line (e.g. the 503 status pill). */
    extra?: ReactNode
}

/**
 * Immersive, full-bleed scaffold for the error pages: {@link HeroCanvas} glow + a masked dot grid,
 * a two-column split — a giant shimmering error code (JetBrains Mono) over an animated themed
 * watermark plus copy/CTAs on the left, and a search + popular-pages panel on the right. Stacks on
 * mobile. All motion is `useReducedMotion`-gated.
 */
export function ErrorLayout({docTitle, tone, code, title, description, decoration, extra}: ErrorLayoutProps) {
    useDocumentTitle(docTitle)
    const {t} = useTranslation('errors')
    const navigate = useNavigate()
    const reduce = !!useReducedMotion()
    const c = TONE[tone]
    // Fill the content area exactly — viewport minus the header AND the (measured) footer, which the
    // page renders below this section. Subtracting only the header left the footer's height as scroll.
    const footerH = useFixedFooterHeight()

    return (
        <section
            className="relative flex flex-col items-center justify-center overflow-hidden px-6 py-16"
            style={{minHeight: `calc(100dvh - var(--app-header-height) - ${footerH}px)`}}
        >
            <HeroCanvas variant="glow" tones={c.canvas} className="opacity-80" />
            <div
                aria-hidden
                className="pointer-events-none absolute inset-0 opacity-40 [background-image:radial-gradient(var(--border)_1px,transparent_1px)] [background-size:26px_26px] [mask-image:radial-gradient(ellipse_at_center,#000_18%,transparent_68%)]"
            />

            <div className="relative z-10 mx-auto grid w-full max-w-5xl items-center gap-10 lg:grid-cols-[1.35fr_1fr] lg:gap-14">
                {/* Left — number + copy */}
                <div className="flex flex-col items-center text-center lg:items-start lg:text-left">
                    <motion.div
                        className="relative flex items-center justify-center"
                        initial={{opacity: 0, y: 16, scale: 0.94}}
                        animate={{opacity: 1, y: 0, scale: 1}}
                        transition={{duration: 0.6, ease: EASE_OUT}}
                    >
                        {decoration && (
                            <div
                                aria-hidden
                                className="pointer-events-none absolute inset-0 flex items-center justify-center"
                            >
                                {decoration}
                            </div>
                        )}
                        <span className="relative z-10">
                            <ShimmerNumber code={code} gradient={c.gradient} reduce={reduce} />
                        </span>
                    </motion.div>

                    <Stagger className="mt-6 flex flex-col items-center gap-4 lg:items-start">
                        <StaggerItem>
                            <h1 className="font-sans text-3xl font-bold tracking-tight text-foreground sm:text-4xl">
                                {title}
                            </h1>
                        </StaggerItem>
                        <StaggerItem>
                            <p className="max-w-lg text-base text-muted-foreground">{description}</p>
                        </StaggerItem>
                        <StaggerItem>
                            <div className="mt-2 flex flex-wrap items-center justify-center gap-3 lg:justify-start">
                                <Button variant="gradient" size="lg" pill onClick={() => navigate('/')}>
                                    <Home className="h-4 w-4" />
                                    {t('backHome')}
                                </Button>
                                <Button variant="outline" size="lg" pill onClick={() => navigate(-1)}>
                                    <ArrowLeft className="h-4 w-4" />
                                    {t('goBack')}
                                </Button>
                            </div>
                        </StaggerItem>
                        {extra && <StaggerItem>{extra}</StaggerItem>}
                        <StaggerItem>
                            <p className="mt-2 inline-flex flex-wrap items-center justify-center gap-1.5 text-xs text-muted-foreground lg:justify-start">
                                <span>{t('needHelp')}</span>
                                <button
                                    type="button"
                                    onClick={() => navigate('/apps/chat')}
                                    className={cn(
                                        'inline-flex items-center gap-1 font-medium hover:underline',
                                        c.link,
                                    )}
                                >
                                    <LifeBuoy className="h-3.5 w-3.5" />
                                    {t('contactSupport')}
                                </button>
                            </p>
                        </StaggerItem>
                    </Stagger>
                </div>

                {/* Right — search + popular pages */}
                <SidePanel />
            </div>
        </section>
    )
}
