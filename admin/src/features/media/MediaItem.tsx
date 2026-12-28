import type {Media} from './api'
import {MediaCard} from './MediaParts'
import type {MediaView} from './mediaView'

/** Library card: the name always opens the detail modal; a frame click opens it, or toggles selection while selecting. */
export function MediaItem({
    media,
    view,
    checked,
    anySelected,
    onSelect,
    onOpen,
    onFrameClick,
}: {
    media: Media
    view: MediaView
    checked: boolean
    anySelected: boolean
    onSelect: (checked: boolean) => void
    onOpen: () => void
    onFrameClick: () => void
}) {
    return (
        <MediaCard
            media={media}
            view={view}
            selected={checked}
            onOpen={onOpen}
            onFrameClick={onFrameClick}
            select={{checked, onChange: onSelect, always: anySelected}}
        />
    )
}
