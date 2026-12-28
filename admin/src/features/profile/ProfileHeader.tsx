import {useRef, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Camera, Mail, Trash2} from 'lucide-react'
import {ApiErrorAlert} from '@/components/ApiErrorAlert'
import {avatarUrl, deleteAvatar, uploadAvatar} from '@/features/identity/api'
import {useAuth} from '@/features/identity/useAuth'
import {asset} from '@/lib/asset'
import {ProfileNav} from './ProfileNav'

const TYPES = ['image/jpeg', 'image/png', 'image/webp']
const MAX_BYTES = 1 << 20
const SIZE = 'h-24 w-24 rounded-2xl'

const initials = (name: string) =>
    name
        .split(/[\s@.]+/)
        .map((p) => p[0])
        .filter(Boolean)
        .slice(0, 2)
        .join('')
        .toUpperCase()

function Picture({src, name}: {src?: string; name: string}) {
    const [failed, setFailed] = useState(false)
    if (src && !failed) {
        return (
            <img
                src={src}
                alt={name}
                onError={() => setFailed(true)}
                className={`${SIZE} bg-surface object-cover shadow-lg ring-4 ring-white/50`}
            />
        )
    }
    return (
        <span
            aria-label={name}
            className={`${SIZE} inline-flex items-center justify-center bg-surface text-3xl font-semibold text-primary shadow-lg ring-4 ring-white/50`}
        >
            {initials(name)}
        </span>
    )
}

/**
 * Account header from the template's settings hub: a tall cover hero carrying the identity in white
 * (square avatar with upload, name, role chip, meta chips) and the tab row on the surface strip below.
 * The cover is a static brand image over a token gradient; there is no cover upload.
 */
export function ProfileHeader() {
    const {t} = useTranslation('settings')
    const {user, isDeveloper, refresh} = useAuth()
    const input = useRef<HTMLInputElement>(null)
    const [pending, setPending] = useState(false)
    const [error, setError] = useState<unknown>(null)
    const email = user?.email ?? ''
    const name = user?.display_name || email
    const src = user ? avatarUrl(user) : undefined

    async function run(action: () => Promise<unknown>) {
        setPending(true)
        setError(null)
        try {
            await action()
            await refresh()
        } catch (err) {
            setError(err)
        } finally {
            setPending(false)
        }
    }

    function pick(file: File | undefined) {
        if (input.current) input.current.value = ''
        if (!file) return
        if (!TYPES.includes(file.type) || file.size > MAX_BYTES) {
            setError(new Error(t('avatarHint')))
            return
        }
        void run(() => uploadAvatar(file))
    }

    return (
        <div className="space-y-3">
            <div className="overflow-hidden rounded-2xl border border-border bg-surface">
                <div className="relative overflow-hidden bg-gradient-to-br from-primary to-info">
                    <img
                        src={asset('/brand/profile-cover.svg')}
                        alt=""
                        aria-hidden
                        className="absolute inset-0 h-full w-full object-cover"
                    />
                    <div
                        aria-hidden
                        className="absolute inset-0 bg-gradient-to-t from-black/75 via-black/40 to-black/25"
                    />
                    <div className="relative z-10 px-5 pb-5 pt-40 text-white sm:px-6 sm:pt-48">
                        <div className="flex items-end gap-4">
                            <div className="relative shrink-0">
                                <Picture key={src} src={src} name={name} />
                                <span
                                    aria-label={t('statusOnline')}
                                    className="absolute -right-1 -top-1 h-4 w-4 rounded-full bg-success ring-2 ring-white"
                                />
                                <button
                                    type="button"
                                    disabled={pending}
                                    onClick={() => input.current?.click()}
                                    aria-label={t('changePhoto')}
                                    title={t('avatarHint')}
                                    className="absolute -bottom-1 -right-1 flex h-8 w-8 items-center justify-center rounded-full bg-white/20 text-white ring-1 ring-white/40 backdrop-blur transition-colors hover:bg-white/30 disabled:opacity-50"
                                >
                                    <Camera aria-hidden className="h-4 w-4" />
                                </button>
                                <input
                                    ref={input}
                                    type="file"
                                    accept={TYPES.join(',')}
                                    className="hidden"
                                    onChange={(e) => pick(e.target.files?.[0])}
                                />
                            </div>
                            <div className="min-w-0 pb-1">
                                <div className="flex flex-wrap items-center gap-2">
                                    <p className="truncate text-xl font-bold tracking-tight text-white drop-shadow">
                                        {name}
                                    </p>
                                    {isDeveloper && (
                                        <span className="rounded-full bg-white/15 px-2.5 py-0.5 text-xs font-medium text-white ring-1 ring-white/25 backdrop-blur">
                                            {t('roleDeveloper')}
                                        </span>
                                    )}
                                </div>
                                <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-white/85">
                                    <span className="inline-flex items-center gap-1">
                                        <Mail className="h-3.5 w-3.5" />
                                        {email}
                                    </span>
                                    {src && (
                                        <button
                                            type="button"
                                            disabled={pending}
                                            onClick={() => void run(deleteAvatar)}
                                            className="inline-flex items-center gap-1 underline-offset-2 hover:underline disabled:opacity-50"
                                        >
                                            <Trash2 aria-hidden className="h-3.5 w-3.5" />
                                            {t('removePhoto')}
                                        </button>
                                    )}
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
                <div className="border-t border-border px-3">
                    <ProfileNav />
                </div>
            </div>
            <ApiErrorAlert error={error} />
        </div>
    )
}
