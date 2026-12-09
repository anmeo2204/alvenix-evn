import {FileText} from 'lucide-react'
import {mediaFileUrl, type Media} from './api'

/** Square preview: the file for ready images, an icon for everything else. */
export function MediaThumb({media: m}: {media: Media}) {
    return (
        <div className="aspect-square overflow-hidden rounded-lg border border-border bg-surface-muted">
            {m.kind === 'image' && m.status === 'ready' ? (
                <img src={mediaFileUrl(m.id)} alt={m.name} className="h-full w-full object-cover" />
            ) : (
                <div className="flex h-full w-full items-center justify-center text-muted-foreground">
                    <FileText aria-hidden className="h-8 w-8" />
                </div>
            )}
        </div>
    )
}
