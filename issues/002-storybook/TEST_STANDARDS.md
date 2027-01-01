# Test standards: spec 002, Storybook

Checks that every ticket from 03 onwards runs, so each ticket's `TEST_PLAN.md` only lists what is specific to it. A ticket plan says "Standard checks: all" or lists exceptions.

These standards come from ticket 02, including the problems it found: a cold Vite cache failing every run, bare imports not resolving in Vitest, and a missing baseline failing silently rather than being created.

## Environment

- Node 24: run `nvm use` in `src/WebUI.React`.
- Storybook and the story tests need no backend.
- App checks that need the WebAPI use the local test environment (`scripts/test-env/README.md`). Run `scripts/test-env/up.zsh`, then the dev server on port 5174 against `http://localhost:54321`, and log in as `tester@qex.test`. Agents may change any data there.
- Browser checks use Chrome DevTools, or headless Chrome if the DevTools connection is unavailable.

## Step 0: before evidence (every ticket, before any code changes)

| ID | What | How |
| --- | --- | --- |
| STD-PRE-1 | Screenshots of every app page the ticket touches, in the states listed in the ticket plan | Against the test environment, logged in as the test user |
| STD-PRE-2 | Lint, build, story tests and visual tests pass on the starting commit | `npm run lint && npm run build && npm run test-storybook && npm run test-visual` |
| STD-PRE-3 | Production bundle file list and total size | `npm run build`, then list `dist/assets` |

## Standard checks

| ID | Check | Expected |
| --- | --- | --- |
| STD-01 | `npm run lint` | Passes with zero warnings, including story files and Storybook rules |
| STD-02 | `npm run build` | Passes. The type-check covers `src`, `.storybook` and `visual-tests` |
| STD-03 | `npm run test-storybook` from a cold cache (delete `node_modules/.vite` and `node_modules/.vitest` first) | Every story passes, including the accessibility check. No "new dependencies optimized" reload and no "no tests" result. If a reload appears, add the dependency to `optimizeDeps.include` in `vitest.config.ts` |
| STD-04 | `npm run test-visual` | Passes. New stories have baselines created deliberately with `--update`, and their images have been looked at |
| STD-05 | Baseline review | Every added or changed PNG under `visual-tests/__screenshots__/` is opened and checked, and changed ones are explained in the test results (intended or not). Baselines for renamed or deleted stories are removed |
| STD-06 | Story hygiene | No story imports the store (`store` or `store/index`) or calls the network, and Storybook's Network panel shows no requests to the WebAPI or Binance. Callbacks use `fn()`. Any accessibility opt-out has a written reason |
| STD-07 | Bare imports | Stories and components using bare imports (`features/...`, `components/...`) pass in `test-storybook` and `test-visual`, not only in Storybook |
| STD-08 | Console | Storybook shows no console errors or warnings for the new stories |
| STD-09 | App regression | Every app page the ticket touches is compared with the STD-PRE-1 screenshots (pixel diff where the layout should be unchanged) and used in the test environment with real flows. No page errors |
| STD-10 | Production output | No Storybook code in `dist`. The bundle file count and size change only as the ticket explains |
| STD-11 | Negative proof | For each new interaction test, temporarily break the behaviour it covers and confirm the test fails, then revert. `git status` shows only intended changes afterwards |
| STD-12 | Pre-push hook | `.githooks/pre-push.test.zsh` still passes 10 of 10 if the hook or visual test setup changed |

## Skill review (tickets that refactor or harden components)

| ID | Check | Expected |
| --- | --- | --- |
| STD-SK-1 | Read the relevant `SKILL.md` files in `.agents/skills/` (React best practices, composition patterns, web interface guidelines) and apply only the rules that bear on the component | Findings are listed in the test results, each fixed or left with a reason |
| STD-SK-2 | Repo conventions win over skill advice | Inline handlers rather than `useCallback`, `toSorted()`, consistent upper-case comparisons. No Next.js, React Server Components or React 19 patterns |

## Maintainer checks (after the push)

| ID | Check | Expected |
| --- | --- | --- |
| STD-M-1 | The push with frontend changes | The pre-push hook runs the visual tests, and the push succeeds |
| STD-M-2 | GitHub Actions "UI checks" on that push | Passes |

## Recording results

- Each ticket records results in its own `TEST_RESULTS.md`, with standard checks by ID (for example "STD-03: pass, 12 tests").
- Failures include the test case ID, the steps taken and what happened.
- Bugs found and fixed while testing are listed in their own section, as in ticket 02.
