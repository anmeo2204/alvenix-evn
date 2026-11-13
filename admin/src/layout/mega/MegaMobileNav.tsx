import {useState} from 'react'
import {motion} from 'motion/react'
import {Link} from 'react-router-dom'
import {ChevronDown} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {Collapse} from '@/components/motion'
import {spring} from '@/lib/motion'
import {cn} from '@/lib/cn'
import {type MegaLink, megaTabs, quickAccess, resourcesMenu} from '@/data/megaMenu'

/**
 * Mobile fallback for the desktop header mega-nav. The hover mega panels don't
 * fit a phone, so the three showcase menus (Quick Access / Resources / Mega Menu)
 * collapse into vertical accordions, rendered inside the sidebar drawer. The
 * Multilevel menu is omitted — it mirrors the sidebar, already in the drawer.
 */
function LinkRow({item, onNavigate}: {item: MegaLink; onNavigate?: () => void}) {
    const {t} = useTranslation('nav')
    return (
        <Link
            to={item.to}
            onClick={onNavigate}
            className="flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm text-muted-foreground transition-colors hover:bg-surface-muted hover:text-foreground"
        >
            {item.icon && <item.icon className="h-4 w-4 shrink-0" />}
            <span className="truncate">{t(`nav:${item.labelKey}`)}</span>
        </Link>
    )
}

function GroupHeading({labelKey}: {labelKey: string}) {
    const {t} = useTranslation('nav')
    return (
        <p className="px-3 pb-1 pt-2 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground/60">
            {t(`nav:${labelKey}`)}
        </p>
    )
}

function MobileAccordion({labelKey, children}: {labelKey: string; children: React.ReactNode}) {
    const {t} = useTranslation('nav')
    const [open, setOpen] = useState(false)
    return (
        <div>
            <button
                type="button"
                onClick={() => setOpen((o) => !o)}
                aria-expanded={open}
                className={cn(
                    'flex w-full items-center justify-between gap-3 rounded-lg px-3 py-2.5 text-sm font-medium transition-colors',
                    open
                        ? 'bg-surface-muted text-foreground'
                        : 'text-muted-foreground hover:bg-surface-muted hover:text-foreground',
                )}
            >
                <span>{t(`nav:${labelKey}`)}</span>
                <motion.span animate={{rotate: open ? 180 : 0}} transition={spring} className="flex">
                    <ChevronDown className="h-4 w-4" />
                </motion.span>
            </button>
            <Collapse open={open}>
                <div className="space-y-0.5 pl-3 pt-1">{children}</div>
            </Collapse>
        </div>
    )
}

export function MegaMobileNav({onNavigate}: {onNavigate?: () => void}) {
    const {t} = useTranslation('nav')
    return (
        <div className="mt-2 border-t border-border pt-3">
            <p className="px-3 pb-2 text-xs font-semibold uppercase tracking-wider text-muted-foreground/70">
                {t('nav:mmExplore')}
            </p>
            <div className="space-y-1">
                <MobileAccordion labelKey="mmQuickAccess">
                    {quickAccess.map((item) => (
                        <LinkRow key={item.key} item={item} onNavigate={onNavigate} />
                    ))}
                </MobileAccordion>

                <MobileAccordion labelKey="mmResources">
                    {resourcesMenu.map((cat) => (
                        <div key={cat.key}>
                            <GroupHeading labelKey={cat.labelKey} />
                            {cat.items.map((item) => (
                                <LinkRow key={item.key} item={item} onNavigate={onNavigate} />
                            ))}
                        </div>
                    ))}
                </MobileAccordion>

                <MobileAccordion labelKey="mmMegaMenu">
                    {megaTabs.map((tab) => (
                        <div key={tab.key}>
                            <GroupHeading labelKey={tab.labelKey} />
                            {tab.items.map((item) => (
                                <LinkRow key={item.key} item={item} onNavigate={onNavigate} />
                            ))}
                        </div>
                    ))}
                </MobileAccordion>
            </div>
        </div>
    )
}
