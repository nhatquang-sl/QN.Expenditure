# Test results: ticket 02, Storybook tracer bullet

**Plan:** `TEST_PLAN.md`
**Run by:** Claude (agent), 1 January 2027, on `main` (uncommitted working tree)
**Result:** all 46 agent-run cases pass. The 4 maintainer cases are pending the first push.

## How it was built (TDD)

Work followed red, green cycles at the two agreed seams:

| Cycle | Seam | Red | Green |
| --- | --- | --- | --- |
| 1 | Statistics card stories | Stories written first: no `test-storybook` script, `@storybook/react-vite` unresolved | Storybook 11.1.2, Vitest add-on, accessibility add-on, shared theme and decorators. 4 stories pass |
| 2 | Statistics card stories (visual) | Visual test written first: no `visual` Vitest project | Visual project with committed baselines. 4 stories pass |
| 3 | Pre-push hook | Hook test written first: 9 of 10 cases fail, no hook | Hook written. The test caught a bug (`status` is read-only in zsh), fixed. 10 of 10 pass |

## Bugs found and fixed while testing

1. **A cold Vite cache made every Vitest run fail.** Vite discovered a dependency mid-run and reloaded the test, which ended with "no tests". CI always starts cold, so every CI run would have failed. Fixed by pre-declaring dependencies in `optimizeDeps.include`. Verified from a cold cache three times, and on Linux.
2. **Bare imports did not resolve in Vitest** (TC-01-08). Vitest reads `vitest.config.ts` instead of `vite.config.ts`, so `vite-tsconfig-paths` and the React plugin were missing. Most app components use bare imports, so later tickets would have failed. Fixed by merging `vite.config.ts` into `vitest.config.ts`.
3. **A reserved variable name in the hook.** Found by the hook's own test.
4. **`vitest-browser-react` broke Vitest's runner** (pre-bundled with its own copy of Vitest). Removed. Visual tests mount stories with React's `createRoot`.

## Step 0: before evidence

| ID | Result |
| --- | --- |
| PRE-01 | Trade history page (BTC-USDT) and both statistics cards captured with the test user |
| PRE-02 | Production bundle: 93 files, 1,774.8 KB |
| PRE-03 | Lint and build pass on the starting commit |

## Results

### 1. Storybook and stories

| ID | Result | Evidence |
| --- | --- | --- |
| TC-01-01 | Pass | `npm run storybook` starts on port 6006. No errors or warnings in its log |
| TC-01-02 | Pass | Stories Buy, Sell, Zero Values, Large Numbers. Each renders with no console errors, warnings or page errors |
| TC-01-03 | Pass | Stories match PRE-01: Roboto, green BUY and red SELL chips, right-aligned values. `CssBaseline` applied (body margin 0) |
| TC-01-04 | Pass | Large Numbers (`12345678901.23`, `0.00012345`) fits without overflow |
| TC-01-05 | Pass | Docs page shows the props table (`type`: BUY or SELL, `stats`: four strings) and all 4 stories |
| TC-01-06 | Pass | No requests outside Storybook on any story or the Docs page |
| TC-01-07 | Pass | No story, Storybook config or visual test imports the store |
| TC-01-08 | Pass (after fix 2) | A temporary story importing `features/...` and `store/constants` rendered in Storybook, passed `test-storybook` and type-checked. Probe removed |
| TC-01-09 | Pass | A temporary story with a `DateTimePicker` and a router `Link` rendered with no provider errors. Probe removed |

### 2. Story tests and accessibility

| ID | Result | Evidence |
| --- | --- | --- |
| TC-02-01 | Pass | `npm run test-storybook`: 4 passed, exit 0 |
| TC-02-02 | Pass | Runs without the Storybook dev server |
| TC-02-03 | Pass | An icon-only button fails with axe `button-name` ("Buttons must have discernible text"), exit 1 |
| TC-02-04 | Pass | The same story with `a11y: { test: 'off' }` and a reason comment passes. Probe removed |
| TC-02-05 | Pass (automated equivalent) | The axe check runs on every story with `test: 'error'` and all pass. The Storybook UI panel was not opened separately |
| TC-02-06 | Pass | A story that throws fails with the error. Reverted |

### 3. Lint and type-check

| ID | Result | Evidence |
| --- | --- | --- |
| TC-03-01 | Pass | `npm run lint` passes with zero warnings. 11 Storybook rules apply to story files, and `.storybook/` is linted |
| TC-03-02 | Pass | A redundant story `name` fails lint with `storybook/no-redundant-story-name`. Reverted |
| TC-03-03 | Pass | `type: 'HOLD'` fails `npm run build` with TS2322. Reverted |
| TC-03-04 | Pass | `npm run build` passes. Type-checking now also covers `.storybook/` and `visual-tests/`, and the Node config covers `vitest.config.ts` |

### 4. Shared theme

| ID | Result | Evidence |
| --- | --- | --- |
| TC-04-01 | Pass | The app theme is created only in `src/theme.ts`, imported by `App.tsx` and `.storybook/preview.tsx`. The login page's own light and dark themes are unchanged |
| TC-04-02 | Pass | Trade history page and both cards: **0 differing pixels** compared with PRE-01 |
| TC-04-03 | Pass | Signals, exchange settings, sync settings, BNB sync settings, spot grid list, create and update, candle analytics and login history all load with the sidebar. No page errors |

### 5. Visual tests

| ID | Result | Evidence |
| --- | --- | --- |
| TC-05-01 | Pass | The first run writes 4 baselines to `visual-tests/__screenshots__/stories.visual.test.tsx/` and fails (a missing baseline is never accepted silently). The update run passes |
| TC-05-02 | Pass | A re-run passes with no baseline changes |
| TC-05-03 | Pass | Changing the BUY chip colour fails only Buy and Zero Values ("678 pixels differ"). Actual and diff images saved in `.vitest/attachments/visual-tests/` |
| TC-05-04 | Pass | The diff image highlights only the chip |
| TC-05-05 | Pass | `--update` accepts the change. After reverting the card, the changed baselines fail as expected, and `--update` restores them |
| TC-05-06 | Pass | Three runs in a row give the same result and identical images |
| TC-05-07 | Pass | Baselines are ordinary files ready to commit. `.vitest/` is git-ignored |

### 6. Pre-push hook

| ID | Result | Evidence |
| --- | --- | --- |
| TC-06-01 | Pass | `npm install` at the root sets `core.hooksPath` to `.githooks`. There were no custom hooks in `.git/hooks`, and the `credentials` submodule is unaffected |
| TC-06-02 | Pass | `.githooks/pre-push` is executable |
| TC-06-03 | Pass | Real run over the ticket 01 merge range (33 frontend files): visual tests run, 4 pass, exit 0 |
| TC-06-04 | Pass | Real run with the card title changed: 4 fail, the push is cancelled (exit 1), and the message gives the diff location, the update command and `--no-verify` |
| TC-06-05 | Pass | Real run over the test environment commit (no frontend files): skipped, exit 0 |
| TC-06-06 | Pass | Hook test: a new branch with and without frontend commits |
| TC-06-07 | Pass | Hook test: branch deletion |
| TC-06-08 | Pass | Hook test: run from a subfolder |
| TC-06-09 | Pending (maintainer) | A real push to `main` |
| TC-06-10 | Pending (maintainer) | `git push --no-verify` |

The hook's automated test (`.githooks/pre-push.test.zsh`) passes 10 of 10.

### 7. CI workflow

| ID | Result | Evidence |
| --- | --- | --- |
| TC-07-01 | Pass | The YAML parses (`actionlint` is not installed) |
| TC-07-02 | Pass | Push to `main` only, filtered to the frontend folder and the workflow file. Node from `.nvmrc`. Steps: install, lint, build, Chromium, `test-storybook`. No visual tests and no secrets. The same steps pass on Linux in `mcr.microsoft.com/playwright:v1.66.1-noble` from a clean `npm ci` |
| TC-07-03 | Pass | `pipeline.yml` is unchanged |
| TC-07-04 | Pending (maintainer) | First frontend push to `main` |
| TC-07-05 | Pending (maintainer) | A push with no frontend changes |

### 8. Production output

| ID | Result | Evidence |
| --- | --- | --- |
| TC-08-01 | Pass | No Storybook code in `dist` |
| TC-08-02 | Pass | 93 files, 1,775.0 KB (+0.2 KB, the theme module). Same chunks |
| TC-08-03 | Pass | The Docker image builds, with no Storybook files, stories or baseline images in it |
| TC-08-04 | Pass | `storybook-static`, `.vitest` and `*.tsbuildinfo` are git-ignored |

### 9. Documentation

| ID | Result | Evidence |
| --- | --- | --- |
| TC-09-01 | Pass | The frontend CLAUDE.md lists the commands and a "Storybook and tests" section: story conventions, accessibility opt-out, visual test workflow, the `optimizeDeps` note, the pre-push hook and CI |
| TC-09-02 | Pass | Every documented command was run during this test |

## Decisions recorded

Added to the spec's Change Log:
- The pre-push hook gets its own automated test, a second seam.
- Visual tests are a separate Vitest project with baselines in `visual-tests/__screenshots__/`.

TC-05-01 and TC-04-01 in `TEST_PLAN.md` were corrected to match.

## For the maintainer after the first push

- Run TC-06-09 and TC-06-10 (hook on a real push, and `--no-verify`).
- Check TC-07-04 and TC-07-05 in GitHub Actions.
- Record the results here.
