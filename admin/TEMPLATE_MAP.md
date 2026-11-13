# Template map (Lumi → this app)

This repo is the app. The template is the single shared checkout named in `AGENTS.md` (read-only, not copied per project). Demo paths below are inside that checkout.

## In this app

| Area | Path |
|------|------|
| Entry | `src/main.tsx`, `src/App.tsx` |
| Routes | `src/routes.tsx` |
| Home | `src/pages/HomeRoute.tsx`, `src/pages/StarterHome.tsx` |
| Layout shell | `src/layout/` (`AppLayout`, `Header`, `Sidebar`, `Footer`, `PageHeader`, overlays) |
| Theme / layout state | `src/context/LayoutContext.tsx`, `src/config/layoutDefaults.ts`, `src/hooks/useTheme.ts` |
| Feature flags | `src/config/features.ts` |
| Brand | `src/config/brand.ts` |
| UI kit | `src/components/ui/` |
| Motion | `src/components/motion/` |
| Loaders / splash | `src/components/loading/` |
| Styles / tokens | `src/styles/index.css`, `src/styles/main.scss` |
| Nav menu | `src/data/menu.ts` |
| i18n | `src/i18n/`, `src/locales/` |
| Agent rule | `AGENTS.md` |

## In the shared template (reference demos)

| Demo group | Path |
|------------|------|
| Dashboards | `src/pages/dashboards/` |
| UI showcase pages | `src/pages/ui/` |
| Forms / tables / charts | `src/pages/forms/`, `tables/`, `charts/` |
| Apps (chat, calendar, scrumboard, contacts…) | `src/pages/apps/` + `src/components/{chat,calendar,scrumboard,contacts}/` |
| Auth screens | `src/pages/auth/` + `src/components/auth/` |
| Settings hub | `src/pages/settings/` + `src/components/settings/` |
| Full demo menu / routes | `src/data/menu.ts`, `src/routes.tsx` |
| Sample / seed data | `src/data/` |
| Demo media | `public/{photos,illustrations,avatars}/` |
