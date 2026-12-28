import {useRef, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Camera, Trash2} from 'lucide-react'
import {Avatar} from '@/components/ui'
import {ApiErrorAlert} from '@/components/ApiErrorAlert'
import {avatarUrl, deleteAvatar, uploadAvatar} from '@/features/identity/api'
import {useAuth} from '@/features/identity/useAuth'

const TYPES = ['image/jpeg', 'image/png', 'image/webp']
const MAX_BYTES = 1 << 20

/** Identity banner from the template's settings header, fed by the session. */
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
                    <div
                        aria-hidden
                        className="absolute inset-0 bg-gradient-to-t from-black/50 to-transparent"
                    />
                    <div className="relative z-10 px-5 pb-5 pt-32 text-white sm:px-6 sm:pt-40">
                        <div className="flex items-end gap-4">
                            <div className="relative shrink-0">
                                <Avatar
                                    key={src}
                                    src={src}
                                    name={name}
                                    size="xl"
                                    status="online"
                                    className="ring-4 ring-white/50"
                                />
                                <button
                                    type="button"
                                    disabled={pending}
                                    onClick={() => input.current?.click()}
                                    aria-label={t('changePhoto')}
                                    title={t('avatarHint')}
                                    className="absolute -bottom-1 -left-1 flex h-8 w-8 items-center justify-center rounded-full bg-white/20 text-white ring-1 ring-white/40 backdrop-blur transition-colors hover:bg-white/30 disabled:opacity-50"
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
                                            Developer
                                        </span>
                                    )}
                                </div>
                                <p className="mt-1 text-xs text-white/85">{t('statusOnline')}</p>
                                {src && (
                                    <button
                                        type="button"
                                        disabled={pending}
                                        onClick={() => void run(deleteAvatar)}
                                        className="mt-2 inline-flex items-center gap-1 text-xs text-white/85 underline-offset-2 hover:underline disabled:opacity-50"
                                    >
                                        <Trash2 aria-hidden className="h-3 w-3" />
                                        {t('removePhoto')}
                                    </button>
                                )}
                            </div>
                        </div>
                    </div>
                </div>
            </div>
            <ApiErrorAlert error={error} />
        </div>
    )
}
