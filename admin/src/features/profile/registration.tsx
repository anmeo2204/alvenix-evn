import type {AppRoute} from '@/routes'
import {ProfilePage} from './ProfilePage'

/** No permission: every signed-in user owns their profile. */
export const profileRoutes: AppRoute[] = [{path: '/profile', element: <ProfilePage />}]
