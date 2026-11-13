import {useEffect, useState} from 'react'
import {AnimatePresence, motion} from 'motion/react'
import {useTranslation} from 'react-i18next'
import {Check, RotateCcw, X} from 'lucide-react'
import {SKINS, useLayout} from '@/context/LayoutContext'
import {
    cap,
    PAGE_LOADER_OPTS,
    PAGE_TRANSITION_OPTS,
    PANEL_HEADER_OPTS,
    SPLASH_FREQ_OPTS,
    TOAST_POSITIONS,
} from '@/lib/customizerOptions'
import {useTheme} from '@/hooks/useTheme'
import {useLanguage} from '@/hooks/useLanguage'
import {Button, OptionPills, Switch} from '@/components/ui'
import {ResetConfirmModal} from '@/components/settings/ResetConfirmModal'
import {fade, slideInRight, DURATION, EASE_OUT} from '@/lib/motion'
import {trackLayoutPatch, trackSettingsChange} from '@/lib/analytics'
import {cn} from '@/lib/cn'

interface LayoutCustomizerProps {
    open: boolean
    onClose: () => void
}

// Each section animates in with a per-index delay so they cascade as the panel
// opens (the base delay lets the slide-in start first). Explicit initial/animate
// rather than variants — variant propagation through the sliding AnimatePresence
// aside flipped them straight to "visible" with no stagger.
function Section({title, index, children}: {title: string; index: number; children: React.ReactNode}) {
    return (
        <motion.div
            initial={{opacity: 0, y: 12}}
            animate={{opacity: 1, y: 0}}
            transition={{duration: DURATION.base, ease: EASE_OUT, delay: 0.12 + index * 0.06}}
            className="space-y-3 border-b border-border px-5 py-4 last:border-0"
        >
            <p className="text-xs font-semibold uppercase tracking-wider text-muted-foreground/70">{title}</p>
            <div className="space-y-3">{children}</div>
        </motion.div>
    )
}

export function LayoutCustomizer({open, onClose}: LayoutCustomizerProps) {
    const {config, update: rawUpdate, applyPreset, reset, skin, setSkin, oledDark, setOledDark} = useLayout()
    // Wrap update so every customizer toggle reports one settings_change — one edit
    // covers all ~20 switches/pills.
    const update: typeof rawUpdate = (patch) => {
        trackLayoutPatch(patch)
        rawUpdate(patch)
    }
    const {theme, setTheme, mode, setMode} = useTheme()
    const {t} = useTranslation('customizer')
    const {code, languages, setLanguage} = useLanguage()
    const [confirmOpen, setConfirmOpen] = useState(false)

    // Close on Escape (mirrors the notifications panel).
    useEffect(() => {
        if (!open) return
        const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose()
        document.addEventListener('keydown', onKey)
        return () => document.removeEventListener('keydown', onKey)
    }, [open, onClose])

    return (
        <AnimatePresence>
            {open && (
                <div className="relative z-50">
                    <motion.div
                        variants={fade}
                        initial="hidden"
                        animate="visible"
                        exit="exit"
                        onClick={onClose}
                        className="fixed inset-0 bg-black/40"
                        aria-hidden
                    />
                    <motion.aside
                        variants={slideInRight}
                        initial="hidden"
                        animate="visible"
                        exit="exit"
                        className="fixed inset-y-0 right-0 flex w-[26rem] max-w-[90vw] flex-col border-l border-border bg-surface shadow-xl"
                        role="dialog"
                        aria-label={t('customizer:title')}
                    >
                        <div className="flex items-center justify-between border-b border-border px-5 py-4">
                            <div>
                                <h2 className="text-sm font-semibold text-foreground">
                                    {t('customizer:title')}
                                </h2>
                                <p className="mt-0.5 text-xs text-muted-foreground">
                                    {t('customizer:subtitle')}
                                </p>
                            </div>
                            <button
                                onClick={onClose}
                                className="rounded-lg p-1.5 text-muted-foreground hover:bg-surface-muted"
                                aria-label={t('common:close')}
                            >
                                <X className="h-5 w-5" />
                            </button>
                        </div>

                        <div className="customizer-scroll flex-1">
                            <Section index={0} title={t('customizer:sectionDesign')}>
                                <div className="grid grid-cols-2 gap-2">
                                    {SKINS.map((id) => {
                                        const active = skin === id
                                        return (
                                            <button
                                                key={id}
                                                onClick={() => {
                                                    trackSettingsChange('skin', id)
                                                    setSkin(id)
                                                }}
                                                aria-pressed={active}
                                                className={`rounded-lg border px-3 py-2 text-left transition-colors ${
                                                    active
                                                        ? 'border-primary bg-primary/10'
                                                        : 'border-border hover:bg-surface-muted'
                                                }`}
                                            >
                                                <span
                                                    className={`block text-sm font-semibold ${active ? 'text-primary' : 'text-foreground'}`}
                                                >
                                                    {t(`customizer:skin${cap(id)}Label`)}
                                                </span>
                                                <span className="block text-xs text-muted-foreground">
                                                    {t(`customizer:skin${cap(id)}Hint`)}
                                                </span>
                                            </button>
                                        )
                                    })}
                                </div>
                            </Section>

                            <Section index={1} title={t('customizer:sectionPreset')}>
                                <div className="flex flex-wrap gap-2">
                                    {(['default', 'minimal', 'contentFocus'] as const).map((name) => (
                                        <button
                                            key={name}
                                            onClick={() => {
                                                trackSettingsChange('preset', name)
                                                applyPreset(name)
                                            }}
                                            className="rounded-lg border border-border px-3 py-1.5 text-xs font-medium text-foreground transition-colors hover:bg-surface-muted"
                                        >
                                            {t(`customizer:preset${cap(name)}`)}
                                        </button>
                                    ))}
                                </div>
                            </Section>

                            <Section index={2} title={t('customizer:sectionNavigation')}>
                                <Switch
                                    id="showPrimaryNav"
                                    label={t('customizer:showNav')}
                                    description={t('customizer:showNavDesc')}
                                    checked={config.showPrimaryNav}
                                    onChange={(v) => update({showPrimaryNav: v})}
                                />
                                <Switch
                                    id="fixedNav"
                                    label={t('customizer:fixedNav')}
                                    description={t('customizer:fixedNavDesc')}
                                    checked={config.fixedNav}
                                    onChange={(v) => update({fixedNav: v})}
                                />
                                {/* Auto-hide + sticky page header are mutually exclusive — a hidden
                    header would leave a gap above the stuck page header. */}
                                <Switch
                                    id="autoHideNav"
                                    label={t('customizer:autoHideNav')}
                                    description={t('customizer:autoHideNavDesc')}
                                    checked={config.autoHideNav}
                                    onChange={(v) =>
                                        update(
                                            v
                                                ? {autoHideNav: true, stickyPageHeader: false}
                                                : {autoHideNav: false},
                                        )
                                    }
                                />
                            </Section>

                            <Section index={3} title={t('customizer:sectionContent')}>
                                <Switch
                                    id="stickyPageHeader"
                                    label={t('customizer:stickyHeader')}
                                    description={t('customizer:stickyHeaderDesc')}
                                    checked={config.stickyPageHeader}
                                    onChange={(v) =>
                                        update(
                                            v
                                                ? {stickyPageHeader: true, autoHideNav: false}
                                                : {stickyPageHeader: false},
                                        )
                                    }
                                />
                            </Section>

                            <Section index={4} title={t('customizer:sectionSidebar')}>
                                {/* Sidebar modes are mutually exclusive — enabling one clears the others. */}
                                <Switch
                                    id="minSidebar"
                                    label={t('customizer:minSidebar')}
                                    description={t('customizer:minSidebarDesc')}
                                    checked={config.minSidebar}
                                    onChange={(v) =>
                                        update({minSidebar: v, dualSidebar: false, headerOnly: false})
                                    }
                                />
                                <Switch
                                    id="dualSidebar"
                                    label={t('customizer:dualSidebar')}
                                    description={t('customizer:dualSidebarDesc')}
                                    checked={config.dualSidebar}
                                    onChange={(v) =>
                                        update({dualSidebar: v, minSidebar: false, headerOnly: false})
                                    }
                                />
                                <Switch
                                    id="headerOnly"
                                    label={t('customizer:headerOnly')}
                                    description={t('customizer:headerOnlyDesc')}
                                    checked={config.headerOnly}
                                    onChange={(v) =>
                                        update({headerOnly: v, minSidebar: false, dualSidebar: false})
                                    }
                                />
                                <Switch
                                    id="accordionMenu"
                                    label={t('customizer:accordionMenu')}
                                    description={t('customizer:accordionMenuDesc')}
                                    checked={config.accordionMenu}
                                    onChange={(v) => update({accordionMenu: v})}
                                />
                            </Section>

                            <Section index={5} title={t('customizer:sectionFooter')}>
                                <Switch
                                    id="fixedFooter"
                                    label={t('customizer:fixedFooter')}
                                    description={t('customizer:fixedFooterDesc')}
                                    checked={config.fixedFooter}
                                    onChange={(v) => update({fixedFooter: v})}
                                />
                            </Section>

                            <Section index={6} title={t('customizer:sectionWidgets')}>
                                {/* Chat bubble and rail are mutually exclusive — enabling one turns off the other. */}
                                <Switch
                                    id="chatBubble"
                                    label={t('customizer:chatBubble')}
                                    description={t('customizer:chatBubbleDesc')}
                                    checked={config.chatBubble}
                                    onChange={(v) =>
                                        update(v ? {chatBubble: true, chatRail: false} : {chatBubble: false})
                                    }
                                />
                                <Switch
                                    id="chatRail"
                                    label={t('customizer:chatRail')}
                                    description={t('customizer:chatRailDesc')}
                                    checked={config.chatRail}
                                    onChange={(v) =>
                                        update(v ? {chatRail: true, chatBubble: false} : {chatRail: false})
                                    }
                                />
                                <Switch
                                    id="cursorGlow"
                                    label={t('customizer:cursorGlow')}
                                    description={t('customizer:cursorGlowDesc')}
                                    checked={config.cursorGlow}
                                    onChange={(v) => update({cursorGlow: v})}
                                />
                                <OptionPills
                                    label={t('customizer:toastPosition')}
                                    options={TOAST_POSITIONS}
                                    value={config.toastPosition}
                                    onChange={(id) => update({toastPosition: id})}
                                    className="space-y-1.5 pt-1"
                                    groupClassName="grid grid-cols-2"
                                    pillClassName="px-2.5"
                                />
                                <OptionPills
                                    label={t('customizer:pageTransition')}
                                    options={PAGE_TRANSITION_OPTS}
                                    value={config.pageTransition}
                                    onChange={(id) => update({pageTransition: id})}
                                    className="space-y-1.5 pt-1"
                                    groupClassName="grid grid-cols-2"
                                    pillClassName="px-2.5"
                                />
                                <OptionPills
                                    label={t('customizer:pageLoader')}
                                    options={PAGE_LOADER_OPTS}
                                    value={config.pageLoader}
                                    onChange={(id) => update({pageLoader: id})}
                                    className="space-y-1.5 pt-1"
                                    groupClassName="grid grid-cols-3"
                                    pillClassName="px-2.5"
                                />
                                <OptionPills
                                    label={t('customizer:loaderFrequency')}
                                    options={SPLASH_FREQ_OPTS}
                                    value={config.splashFrequency}
                                    onChange={(id) => update({splashFrequency: id})}
                                    className="space-y-1.5"
                                    groupClassName="grid grid-cols-2"
                                    pillClassName="px-2.5"
                                />
                                <Switch
                                    label={t('customizer:routeLoader')}
                                    description={t('customizer:routeLoaderDesc')}
                                    checked={config.routeLoader}
                                    onChange={(v) => update({routeLoader: v})}
                                />
                            </Section>

                            <Section index={7} title={t('customizer:sectionPanels')}>
                                <OptionPills
                                    label={t('customizer:panelHeader')}
                                    options={PANEL_HEADER_OPTS}
                                    value={config.panelHeaderVariant}
                                    onChange={(id) => update({panelHeaderVariant: id})}
                                    className="space-y-1.5"
                                    groupClassName="grid grid-cols-2"
                                    pillClassName="px-2.5"
                                />
                                <Switch
                                    label={t('customizer:panelEqualHeight')}
                                    description={t('customizer:panelEqualHeightDesc')}
                                    checked={config.panelEqualHeight}
                                    onChange={(v) => update({panelEqualHeight: v})}
                                />
                            </Section>

                            <Section index={8} title={t('customizer:sectionLanguage')}>
                                <div className="grid grid-cols-2 gap-2">
                                    {languages.map((l) => {
                                        const active = l.code === code
                                        return (
                                            <button
                                                key={l.code}
                                                onClick={() => {
                                                    trackSettingsChange('language', l.code)
                                                    setLanguage(l.code)
                                                }}
                                                aria-pressed={active}
                                                className={cn(
                                                    'flex items-center gap-2 rounded-lg border px-3 py-2 text-left text-sm transition-colors',
                                                    active
                                                        ? 'border-primary bg-primary/10 font-semibold text-primary'
                                                        : 'border-border text-foreground hover:bg-surface-muted',
                                                )}
                                            >
                                                <img
                                                    src={l.flag}
                                                    alt=""
                                                    className="h-4 w-5 shrink-0 rounded-sm object-cover ring-1 ring-border"
                                                />
                                                <span className="min-w-0 flex-1 truncate">{l.native}</span>
                                                {active && <Check className="h-4 w-4 shrink-0" />}
                                            </button>
                                        )
                                    })}
                                </div>
                            </Section>

                            <Section index={9} title={t('customizer:sectionAppearance')}>
                                <div className="space-y-1.5">
                                    <p className="text-sm font-medium text-foreground">
                                        {t('customizer:themeMode')}
                                    </p>
                                    <div className="grid grid-cols-3 gap-1.5">
                                        {(['light', 'dark', 'system'] as const).map((m) => (
                                            <button
                                                key={m}
                                                onClick={() => {
                                                    trackSettingsChange('themeMode', m)
                                                    setMode(m)
                                                }}
                                                aria-pressed={mode === m}
                                                className={cn(
                                                    'rounded-lg border px-2.5 py-1.5 text-xs font-medium transition-colors',
                                                    mode === m
                                                        ? 'border-primary bg-primary/10 text-primary'
                                                        : 'border-border text-foreground hover:bg-surface-muted',
                                                )}
                                            >
                                                {t(`customizer:mode${cap(m)}`)}
                                            </button>
                                        ))}
                                    </div>
                                </div>
                                <Switch
                                    id="oledDark"
                                    label={t('customizer:trueBlack')}
                                    description={t('customizer:trueBlackDesc')}
                                    checked={oledDark}
                                    onChange={(v) => {
                                        setOledDark(v)
                                        if (v && theme !== 'dark') setTheme('dark')
                                    }}
                                />
                                <Switch
                                    id="darkSidebar"
                                    label={t('customizer:darkSidebar')}
                                    description={t('customizer:darkSidebarDesc')}
                                    checked={config.darkSidebar}
                                    onChange={(v) =>
                                        update({darkSidebar: v, oledSidebar: v ? config.oledSidebar : false})
                                    }
                                />
                                <Switch
                                    id="oledSidebar"
                                    label={t('customizer:oledSidebar')}
                                    description={t('customizer:oledSidebarDesc')}
                                    checked={config.oledSidebar}
                                    onChange={(v) =>
                                        update({oledSidebar: v, darkSidebar: v ? true : config.darkSidebar})
                                    }
                                />
                            </Section>
                        </div>

                        <div className="border-t border-border p-4">
                            <Button
                                variant="outline"
                                size="md"
                                onClick={() => setConfirmOpen(true)}
                                className="w-full"
                            >
                                <RotateCcw className="h-4 w-4" />
                                {t('common:resetDefaults')}
                            </Button>
                        </div>
                    </motion.aside>

                    <ResetConfirmModal
                        open={confirmOpen}
                        onClose={() => setConfirmOpen(false)}
                        onConfirm={reset}
                    />
                </div>
            )}
        </AnimatePresence>
    )
}
