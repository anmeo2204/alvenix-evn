import {useTranslation} from 'react-i18next'
import {FileCode, LayoutGrid, Palette, Rocket, type LucideIcon} from 'lucide-react'
import {PageHeader} from '@/layout/PageHeader'
import {Card, CardBody} from '@/components/ui'
import {brand} from '@/config/brand'

const STEPS: {icon: LucideIcon; titleKey: string; descKey: string}[] = [
    {icon: FileCode, titleKey: 'starterHomeStep1Title', descKey: 'starterHomeStep1Desc'},
    {icon: Palette, titleKey: 'starterHomeStep2Title', descKey: 'starterHomeStep2Desc'},
    {icon: LayoutGrid, titleKey: 'starterHomeStep3Title', descKey: 'starterHomeStep3Desc'},
]

/**
 * Fresh starter home — the `/` index in a **generated** starter kit (gated by
 * `features.starterHome`; the demo keeps its dashboard). A clean welcome + getting-started page the
 * buyer replaces with their own dashboard.
 */
export function StarterHome() {
    const {t} = useTranslation('pages')

    return (
        <>
            <PageHeader title={t('starterHomeTitle')} />

            <div className="mx-auto max-w-4xl space-y-6">
                {/* Welcome hero */}
                <Card>
                    <CardBody className="px-6 py-12 text-center">
                        <span className="mx-auto mb-5 flex h-14 w-14 items-center justify-center rounded-2xl bg-primary/10 text-primary">
                            <Rocket className="h-7 w-7" />
                        </span>
                        <p className="text-xs font-semibold uppercase tracking-[0.2em] text-primary">
                            {t('starterHomeEyebrow')}
                        </p>
                        <h1 className="font-display mt-3 text-3xl font-bold tracking-tight text-foreground sm:text-4xl">
                            {t('starterHomeHeading', {brand: brand.name})}
                        </h1>
                        <p className="mx-auto mt-3 max-w-xl text-muted-foreground">
                            {t('starterHomeSubtitle')}
                        </p>
                    </CardBody>
                </Card>

                {/* Getting-started cards */}
                <div className="grid gap-5 sm:grid-cols-3">
                    {STEPS.map((s) => {
                        const Icon = s.icon
                        return (
                            <Card key={s.titleKey} hover>
                                <CardBody>
                                    <span className="flex h-10 w-10 items-center justify-center rounded-lg bg-primary/10 text-primary">
                                        <Icon className="h-5 w-5" />
                                    </span>
                                    <h3 className="font-display mt-4 text-base font-semibold text-foreground">
                                        {t(s.titleKey)}
                                    </h3>
                                    <p className="mt-1.5 text-sm text-muted-foreground">{t(s.descKey)}</p>
                                </CardBody>
                            </Card>
                        )
                    })}
                </div>
            </div>
        </>
    )
}
