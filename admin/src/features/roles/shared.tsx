import {Button} from '@/components/ui'
import {ApiError} from '@/lib/api'

export function RoleError({error}: {error: unknown}) {
    if (!error) return null
    return (
        <div role="alert">
            <p>
                {error instanceof ApiError && error.status === 409
                    ? 'Conflict: the role is assigned or the name already exists.'
                    : error instanceof Error
                      ? error.message
                      : 'Request failed.'}
            </p>
            {error instanceof ApiError && error.status === 403 && (
                <p>
                    Permission denied. Your draft is retained. Held, system and developer roles cannot have
                    their permissions changed.
                </p>
            )}
            {error instanceof ApiError &&
                error.details?.map((d) => (
                    <p key={`${d.field}:${d.code}`}>
                        {d.field}: {d.code}
                    </p>
                ))}
        </div>
    )
}
export function LoadState({loading, error, reload}: {loading: boolean; error?: unknown; reload: () => void}) {
    return (
        <>
            {loading && <p role="status">Loading…</p>}
            <RoleError error={error} />
            {!!error && <Button onClick={reload}>Retry</Button>}
        </>
    )
}
