import {useState} from 'react'
import {File, FileText, Image as ImageIcon} from 'lucide-react'
import {useTranslation} from 'react-i18next'
import {Badge, Skeleton} from '@/components/ui'
import {cn} from '@/lib/cn'
import {mediaFileUrl, type Media} from './api'

const statusTone = {processing: 'warning', failed: 'danger', uploading: 'neutral'} as const
const icons = {image: ImageIcon, pdf: FileText, document: File}

/** Square preview: the file for ready images, a kind icon for everything else; unfinished states show as a label. */
export function MediaThumb({media: m, className}: {media: Media; className?: string}) {
    const {t} = useTranslation('media')
    const Icon = icons[m.kind]
    const [loaded, setLoaded] = useState(false)
    return (
        <div
            className={cn(
                'relative aspect-[4/3] overflow-hidden rounded-lg border border-border bg-surface-muted',
                className,
            )}
        >
            {m.kind === 'image' && m.status === 'ready' ? (
                <>
                    {/* Shimmer frame until the browser has the image. */}
                    {!loaded && <Skeleton className="absolute inset-0 rounded-none" />}
                    <img
                        src={mediaFileUrl(m.id)}
                        alt={m.name}
                        onLoad={() => setLoaded(true)}
                        onError={() => setLoaded(true)}
                        className={cn(
                            'relative h-full w-full object-cover transition-opacity',
                            loaded ? 'opacity-100' : 'opacity-0',
                        )}
                    />
                </>
            ) : (
                <div className="flex h-full w-full flex-col items-center justify-center gap-1 text-muted-foreground">
                    <Icon aria-hidden className="h-8 w-8" />
                    {m.kind === 'pdf' && <span className="text-xs font-semibold">PDF</span>}
                </div>
            )}
            <span className="absolute bottom-1 left-1 flex flex-wrap gap-1">
                {m.status !== 'ready' && (
                    <Badge tone={statusTone[m.status]} size="sm">
                        {t(m.status)}
                    </Badge>
                )}
                <Badge tone={m.visibility === 'public' ? 'info' : 'neutral'} size="sm">
                    {t(m.visibility)}
                </Badge>
            </span>
        </div>
    )
}
