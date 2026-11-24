import {useEffect, useRef, useState} from 'react'
import {useTranslation} from 'react-i18next'
import {Alert, Button, Field, Input} from '@/components/ui'
import {ApiError, classifyForbidden, isAbortError} from '@/lib/api'
import {useAuth} from '@/features/identity/useAuth'
import {AuthCard} from './AuthCard'
import {PasswordField} from './PasswordField'
import {validateLogin, type AuthErrors, type LoginValues} from './validators'

const empty: LoginValues = {email: '', password: ''}

/** Email + password sign-in card. On success the auth state changes and the route redirects. */
export function LoginView() {
    const {t} = useTranslation('auth')
    const {login, transitioning} = useAuth()
    const [values, setValues] = useState<LoginValues>(empty)
    const [errors, setErrors] = useState<AuthErrors>({})
    const [touched, setTouched] = useState<Record<string, boolean>>({})
    const [pending, setPending] = useState(false)
    const [formError, setFormError] = useState<string | null>(null)
    const [shake, setShake] = useState(0)
    const controller = useRef<AbortController | null>(null)

    useEffect(() => () => controller.current?.abort(), [])

    const err = (k: keyof LoginValues) => (errors[k] ? t(errors[k]) : undefined)

    function set<K extends keyof LoginValues>(key: K, value: LoginValues[K]) {
        const next = {...values, [key]: value}
        setValues(next)
        if (touched[key]) setErrors(validateLogin(next))
    }
    function blur(key: keyof LoginValues) {
        setTouched((p) => ({...p, [key]: true}))
        setErrors(validateLogin(values))
    }

    function messageFor(error: unknown): string {
        if (error instanceof ApiError) {
            if (classifyForbidden(error) === 'origin') return t('originRejected')
            if (classifyForbidden(error) === 'csrf') return t('csrfRejected')
            if (error.status === 429) {
                return error.retryAfter !== undefined
                    ? t('loginRateLimitedRetry', {seconds: error.retryAfter})
                    : t('loginRateLimited')
            }
            if (error.status === 400 || error.status === 401) return t('loginInvalid')
        }
        return t('loginFailed')
    }

    async function submit(e: React.FormEvent) {
        e.preventDefault()
        if (pending || transitioning) return
        const found = validateLogin(values)
        setErrors(found)
        setTouched({email: true, password: true})
        if (Object.keys(found).length) {
            setShake((n) => n + 1)
            return
        }
        setFormError(null)
        setPending(true)
        controller.current = new AbortController()
        try {
            await login(values.email.trim(), values.password, controller.current.signal)
            // Success: the route now redirects and unmounts this form.
        } catch (error) {
            if (isAbortError(error)) return
            setFormError(messageFor(error))
            setShake((n) => n + 1)
            setPending(false)
        }
    }

    return (
        <AuthCard shakeNonce={shake} title={t('loginTitle')} subtitle={t('loginSubtitle')}>
            <form onSubmit={submit} noValidate className="space-y-4">
                {formError && (
                    <Alert tone="danger" variant="soft">
                        {formError}
                    </Alert>
                )}

                <Field label={t('email')} htmlFor="login-email" error={err('email')}>
                    <Input
                        id="login-email"
                        type="email"
                        autoComplete="username"
                        placeholder={t('emailPlaceholder')}
                        value={values.email}
                        invalid={!!errors.email}
                        onChange={(e) => set('email', e.target.value)}
                        onBlur={() => blur('email')}
                    />
                </Field>

                <PasswordField
                    id="login-password"
                    label={t('password')}
                    autoComplete="current-password"
                    placeholder={t('passwordPlaceholder')}
                    value={values.password}
                    invalid={!!errors.password}
                    error={err('password')}
                    onChange={(v) => set('password', v)}
                    onBlur={() => blur('password')}
                />

                <Button
                    type="submit"
                    variant="gradient"
                    className="w-full"
                    loading={pending || transitioning}
                >
                    {t('signInBtn')}
                </Button>
            </form>
        </AuthCard>
    )
}
