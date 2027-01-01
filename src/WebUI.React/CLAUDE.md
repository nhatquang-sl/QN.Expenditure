# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

This is the React frontend of QN.Expenditure. The repo-wide rules (git workflow, React conventions, review checklist) live in the root `CLAUDE.md` and `.github/copilot-instructions.md`, and they apply here too. This file covers only what is specific to `src/WebUI.React`.

## Commands

Run these from `src/WebUI.React`:

```bash
npm run dev             # Vite dev server on http://localhost:5174
npm run build           # tsc type-check, then vite build (this is the type-check gate)
npm run lint            # eslint, --max-warnings 0, so any warning fails
npm run gen-api-client  # regenerate src/store/api-client.ts from the running WebAPI
npm run storybook       # Storybook on http://localhost:6006
npm run build-storybook # static Storybook build in storybook-static/ (git-ignored)
npm run test-storybook  # every story as a test in Chromium: render, play functions, accessibility (CI runs this)
npm run test-visual     # screenshot every story and compare with its committed baseline (local only)
npm run test-visual -- --update   # accept intended visual changes by rewriting the baselines
```

- Check your work with `npm run lint`, `npm run build` and `npm run test-storybook`, plus `npm run test-visual` for UI changes.
- The script is `gen-api-client`, not `generate-api-client` as the root docs say. It runs NSwag against `http://localhost:54321/swagger/v1/swagger.json`, so the WebAPI must be running first.

## Skills for frontend work

Three Vercel skills are installed in this project under `.agents/skills/`, pinned by `skills-lock.json`. Before you write, review or refactor frontend code, read the matching skill's `SKILL.md` and follow it. Open the files it points to (`rules/*.md`, `references/`) only for the rules that bear on the task. Don't load the whole folder. More than one skill can apply to the same task.

| Skill (`.agents/skills/...`) | Use it when |
| --- | --- |
| `vercel-react-best-practices/SKILL.md` | Writing, reviewing or refactoring any component or hook, and any work on data fetching, re-renders or bundle size. |
| `vercel-composition-patterns/SKILL.md` | Designing or refactoring a component's API: boolean props piling up, shared components in `src/components/` (table, form builder, chart), compound components, context providers. |
| `web-design-guidelines/SKILL.md` | Reviewing UI for accessibility, UX or interface-guideline compliance, and checking a finished screen before handing it back. It reads its rules from the bundled `references/command.md`. Don't fetch them from the network. |

How the skills fit with this repo:
- **If `.agents/` is missing:** git ignores it, so a fresh clone won't have it. Ask the developer to run `npx skills add vercel-labs/agent-skills` from `src/WebUI.React` and pick the three skills above. Don't guess at the rules in the meantime.
- **Use the project copies.** Some of these skills also exist at user level (`~/.claude/skills`). The project copies in `.agents/skills/` are the pinned versions, so use those.
- **Repo conventions win.** Where a skill conflicts with the root `CLAUDE.md` (for example inline handlers instead of `useCallback`, `toSorted()`, `toUpperCase()` normalisation), follow the root `CLAUDE.md`.
- **Skip what doesn't apply.** This is a Vite SPA on React 18 with MUI v5. Ignore Next.js, React Server Components, server actions and React 19 guidance (`use()`, removing `forwardRef`) in these skills.
- **Updating them:** re-run `npx skills add vercel-labs/agent-skills` from `src/WebUI.React`, then review the diff of `.agents/skills/` and `skills-lock.json`.

## Runtime topology

- **WebAPI (.NET)**: `VITE_API_ENDPOINT` (`.env.local` sets `http://localhost:54321`). The generated clients call this absolute URL directly with `withCredentials: true`, so auth is cookie-based. The dev proxy for `/api` exists, but the clients don't go through it.
- **trading_api (Go, `golang/trading_api`)**: reached only via the relative `/trading-api/*` prefix. In dev, Vite proxies it to `localhost:8080`. In production, nginx proxies it to `go-trading-api:8080`. Both strip the prefix, and nginx overwrites `X-Real-IP` and `X-Request-Id` and clears `Authorization`. trading_api has no host port, so never call it directly.
- **Docker**: the image builds with the placeholder `VITE_API_ENDPOINT=__VITE_API_ENDPOINT__`. `docker-entrypoint.sh` then uses `sed` to swap in the real value across the built JS when the container starts. Read the endpoint only through `import.meta.env.VITE_API_ENDPOINT` (exported as `API_ENDPOINT` from `store/constants.ts`), or the swap won't reach it. Build from the repo root: `docker build . -t qex.ui:1.0 -f src/WebUI.React/Dockerfile`.

## Architecture

### Imports
`tsconfig.json` maps `"*"` to `./src/*` (resolved by `vite-tsconfig-paths`), so imports are bare from `src`: `import { tradeClient } from 'store'`, `import TableData from 'components/table'`. Don't use deep relative paths across features.

### API layer (`src/store/`)
- `api-client.ts` is generated by NSwag (Axios template, one `{Controller}Client` class per controller, DTOs exported as classes). Never edit it by hand.
- `store/index.ts` creates the single shared axios `instance` and the client singletons (`authClient`, `tradeClient`, ...). When the backend gets a new controller, add its client here and export it. Don't construct clients inside features.
- The same file has the 401 interceptor. It queues requests that fail while a refresh is in flight, calls `POST /api/auth/refresh` once, then replays them. If the refresh fails, it dispatches `logout()` and calls the session-expired handler, which `App.tsx` registers as a client-side `router.navigate('/login')`.

### State: React Query versus Redux
- **Server state uses React Query.** Each feature has hooks in `hooks/use-*.ts` that wrap a client call. Mutations invalidate the matching query keys in `onSuccess`. The global `QueryClient` in `App.tsx` turns off `retry` and `refetchOnWindowFocus`.
- **Redux Toolkit is for client and UI state only**: `auth` (current user, set by `useInitAuth`), `layout` (sidebar), `snackbar` (global notifications through `showSnackbar`), and the older `spotGrid*` slices. `counter` is leftover template code. Don't add server data to Redux. New features should use React Query.

### Routing and boot
- `App.tsx` defines every route with `createBrowserRouter`. Each page is lazy loaded through the `lazyPage(() => import('features/...'))` helper, so every page module must `export default` its component. Nested routes (create and update under a list page) render through an `<Outlet />` in the parent `index.tsx`.
- `AuthInitializer` blocks rendering until `useInitAuth` (`authClient.check()`) resolves.
- Sidebar navigation entries live in `features/layout/listItems.tsx` and must be added alongside new routes.

### Shared components (`src/components/`)
- `table`: `TableData` gives server-side pagination and sorting driven by a `Column[]` definition. Use it for list pages instead of hand-rolled MUI tables.
- `form`: a config-driven form builder (`Block`, `InputElement`, `ActionElement` classes in `form/types.ts`). Newer forms use `react-hook-form` with a `zodResolver` and a Zod schema in the feature's `types.ts`, with types from `z.infer`.
- `chart`: `lightweight-charts` wrappers (candlesticks, volume, Bollinger bands). `features/bnb/spot-grids` still has an older duplicate copy of these handlers.
- `snackbar` and `backdrop-loading`: global feedback driven through Redux.

### Styling
Material UI v5 (`sx` props, default theme) is the primary system. Tailwind is configured too but used sparingly. Dates use `dayjs`, with MUI date pickers through `AdapterDayjs`.

## Storybook and tests

Storybook (React + Vite) is the component workbench, and stories double as the frontend's tests. Config is in `.storybook/`, Vitest config in `vitest.config.ts`.

**Writing stories**
- Put `Foo.stories.tsx` next to `Foo.tsx`. Use CSF with `satisfies Meta<typeof Foo>` and `tags: ['autodocs']`. The title comes from the folder.
- Cover the states that matter: default, loading, empty, error, and edge values (long symbols, large or negative numbers).
- Stories render components that only take props. Never import the app store (`store`, which creates the API clients and interceptors on import) or call the network from a story. Types from `store/api-client` are fine.
- Record callbacks with `fn()` from `storybook/test`. Put interaction tests in `play` functions only for interactive components.
- The global decorators in `.storybook/preview.tsx` provide the shared MUI theme (`src/theme.ts`) with `CssBaseline`, date pickers with dayjs, and a `MemoryRouter`. They do not provide Redux or React Query.

**Accessibility:** `parameters.a11y.test` is `'error'`, so any axe violation fails `test-storybook`. A story may set `a11y: { test: 'off' }` only with a comment giving the reason.

**Visual tests** (`visual-tests/`)
- `stories.visual.test.tsx` renders every story and compares a screenshot with its baseline in `visual-tests/__screenshots__/`. New stories are picked up automatically.
- Baselines are made on macOS, so visual tests run locally only. CI does not run them.
- A missing baseline fails the run. Create or accept baselines deliberately with `npm run test-visual -- --update`, look at the images, and commit them with the change that caused them.
- On failure, the expected, actual and diff images are in `.vitest/attachments/visual-tests/` (git-ignored).
- Dependencies the stories need are pre-declared in `optimizeDeps.include` in `vitest.config.ts`. If a run logs "new dependencies optimized" and finds no tests, add that dependency there.

**Pre-push hook:** `.githooks/pre-push` (enabled by `npm install` at the repo root, which sets `core.hooksPath`) runs `test-visual` whenever the pushed commits change `src/WebUI.React/`, and cancels the push if it fails. `git push --no-verify` skips it, for deliberate use only. The hook's own tests are in `.githooks/pre-push.test.zsh`.

**CI:** `.github/workflows/ui-checks.yml` runs lint, build and `test-storybook` on pushes to `main` that change the frontend.
