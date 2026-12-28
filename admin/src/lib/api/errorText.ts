import type {TFunction} from 'i18next'
import {ApiError} from './errors'

/**
 * The API's core messages are fixed English strings (see docs/http.md); module messages may already be
 * Vietnamese. Known English messages map to `common:api_*` keys; anything else is shown as sent.
 */
const KNOWN: Record<string, string> = {
    'Request validation failed': 'validation',
    'Invalid JSON request': 'invalidJson',
    Unauthorized: 'unauthorized',
    Forbidden: 'forbidden',
    'CSRF validation failed': 'csrf',
    'Origin not allowed': 'origin',
    'Resource not found': 'notFound',
    'Too many requests': 'rateLimited',
    'Resource conflict': 'conflict',
    'Internal server error': 'internal',
    'Method not allowed': 'internal',
    'Month is not draft': 'monthNotDraft',
    'Invalid calendar month transition': 'monthTransition',
    'Invalid year': 'invalidYear',
    'Staff employee not found': 'staffNotFound',
    'Staff employee identifier already exists': 'staffExists',
}

/** User-facing text for a failed request, in the current language. */
export function errorText(e: unknown, t: TFunction): string {
    if (e instanceof ApiError && e.code === 'NETWORK_ERROR') return t('common:api_network')
    if (!(e instanceof Error) || !e.message) return t('common:requestFailed')
    const key = KNOWN[e.message]
    return key ? t(`common:api_${key}`) : e.message
}

/** Field problems as "field: code" lines, with known codes translated. */
export function errorDetails(e: unknown, t: TFunction): string | undefined {
    if (!(e instanceof ApiError) || !e.details?.length) return undefined
    return e.details
        .map((d) => `${d.field}: ${t(`common:api_field_${d.code}`, {defaultValue: d.code})}`)
        .join(', ')
}
