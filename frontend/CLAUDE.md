# Frontend conventions

Scoped rules for `frontend/`. They append to the root `CLAUDE.md` and never override it.

## Frontend (TypeScript/React)

- **Routing:** TanStack Router, one route tree in `routeTree.tsx`. A page goes under `rootRoute`/`authRoute` (public) or `appRoute` (`beforeLoad: requireAuth`) — the choice decides whether it can be indexed, so read "Indexable surface" before adding one
- **Data fetching:** TanStack Query — define queries/mutations in `src/api/` modules (one per domain)
- **State:** Zustand stores in `src/store/` (auth persisted to localStorage, theme, toast)
- **Styling:** Tailwind CSS utility classes; dark mode via `ThemeToggle` and `theme` store
- **API client:** `src/api/client.ts` auto-injects Bearer token from auth store
- **Components:** Shared components in `src/components/`, page components in `src/pages/`
- **Icons:** Lucide React (`lucide-react`)
- **Charts:** Recharts (`recharts`)
- **Static data:** Pellet and rifle catalogs in `src/catalog/`, target presets in `src/config/`
