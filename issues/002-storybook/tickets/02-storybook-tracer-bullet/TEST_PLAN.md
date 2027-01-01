# Test plan: ticket 02, Storybook tracer bullet

**Ticket:** `TICKET.md`
**Results go in:** `TEST_RESULTS.md` in this folder

## Purpose

Ticket 02 adds Storybook and proves every layer on one component, the trade history statistics card:
- shared theme and decorators;
- stories;
- accessibility and story tests through Vitest;
- Storybook lint rules;
- local visual tests with committed baselines;
- the pre-push hook;
- the frontend CI workflow.

This plan defines every check, so the ticket can be verified straight after it is built.

## How to read this plan

- **Type:** `Auto` means a command gives a pass or fail. `Manual` means a person or the agent inspects the result, for example in Chrome DevTools.
- **Negative** cases deliberately break something to prove a check catches it. Every deliberate break is reverted before the ticket is finished.
- **Run by:** `Agent` can run it locally. `Maintainer` needs a real push or a GitHub view.
- **AC** refers to the acceptance criteria in `TICKET.md`, numbered in order:

| AC | Criterion |
| --- | --- |
| 1 | Storybook shows the statistics card stories, styled as in the app |
| 2 | Bare imports resolve in stories |
| 3 | `npm run test-storybook` runs every story in Chromium and passes |
| 4 | An accessibility violation fails the story test |
| 5 | Stories are linted and type-checked |
| 6 | The app uses the shared theme and looks unchanged |
| 7 | A push to `main` that changes the frontend runs CI, and other pushes do not |
| 8 | Visual baselines are created and committed |
| 9 | A visual change fails the test with diff images, and the update option accepts it |
| 10 | After `npm install` at the root, Git uses the committed hooks folder |
| 11 | A frontend push runs the visual tests, and a failure cancels it |
| 12 | A push with no frontend changes skips the visual tests |
| 13 | The production bundle and Docker image contain no Storybook code |
| 14 | The frontend CLAUDE.md documents the commands and conventions |

## Environment

- Node 24 (`nvm use` in `src/WebUI.React`), dependencies installed with `npm ci`.
- Chrome, for Storybook at `http://localhost:6006` and for the DevTools checks.
- For TC-06-02 only (the app regression check), the local test stack from ticket 01: WebAPI and test database, logged in as the test user.
- Story and visual tests need no backend.

## Step 0: capture "before" evidence (run before any code changes)

These give later checks something to compare against.

| ID | What to capture | How |
| --- | --- | --- |
| PRE-01 | Screenshot of the trade history page (BTC-USDT) showing the buy and sell statistics cards | Chrome DevTools, against the test stack |
| PRE-02 | Production bundle file list and total size | `npm run build`, then list `dist/assets` with sizes |
| PRE-03 | Lint and build pass on the starting commit | `npm run lint && npm run build` |

## Test cases

### 1. Storybook runs and shows the stories (AC 1, 2)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-01-01 | Auto | `npm run storybook` | Storybook starts on port 6006 with no errors in the terminal |
| TC-01-02 | Manual | Open Storybook in Chrome and find the statistics card | Stories exist for **Buy**, **Sell**, **Zero values** and **Large numbers**. Each renders without errors, and the browser console shows no errors or warnings |
| TC-01-03 | Manual | Compare the Buy and Sell stories with PRE-01 | Same font (Roboto), spacing, chip colours (green for BUY, red for SELL), label colour and right-aligned values as in the app |
| TC-01-04 | Manual | Open the Large numbers story, for example a total funds value of `12345678901.23` and a total size of `0.00012345` | Values stay on one line or wrap cleanly. Nothing overflows the card |
| TC-01-05 | Manual | Open each story's Docs page | The props table lists `type` and `stats`, and the Docs page renders |
| TC-01-06 | Manual | In DevTools, open the Network panel and reload a story | No requests go to the WebAPI or Binance. Only Storybook's own files load |
| TC-01-07 | Auto | Search story and preview files for imports of the store module | No story or Storybook config imports `store` (the index). Types from the generated API client are allowed |
| TC-01-08 | Manual | Inspect the story's imports and the rendered page | Bare imports from the source folder (for example `features/...`) resolve. Storybook shows no module-not-found error |
| TC-01-09 | Manual | Check that global decorators apply: MUI theme and baseline styles, date picker localisation and the in-memory router | The story body has the MUI baseline styles. A temporary story using a date picker and a router link renders without provider errors. Remove the temporary story afterwards |

### 2. Story tests and accessibility (AC 3, 4)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-02-01 | Auto | `npm run test-storybook` (single run, not watch mode) | Every statistics card story runs in Chromium and passes. Exit code 0 |
| TC-02-02 | Auto | Run the same command with Storybook stopped | It still passes. Story tests do not need the Storybook dev server |
| TC-02-03 | Auto, Negative | Add a temporary story with an accessibility violation, for example an icon-only button with no accessible name, or low-contrast text. Run the story tests | The test fails, and the axe violation names the rule and the element. Exit code is not 0 |
| TC-02-04 | Auto, Negative | Give that temporary story a parameter that turns the accessibility check off, with a reason comment. Run again | The story passes. This proves the documented opt-out works. Remove the temporary story afterwards |
| TC-02-05 | Manual | In Storybook, open the Accessibility panel on each real story | No violations. Passes are listed |
| TC-02-06 | Auto, Negative | Temporarily make a story throw during render. Run the story tests | The test fails with the error. Revert |

### 3. Lint and type-check cover stories (AC 5)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-03-01 | Auto | `npm run lint` | Passes with zero warnings, with story files and Storybook config included |
| TC-03-02 | Auto, Negative | Add a Storybook lint violation to the story file, for example a story whose name repeats the default title, or a story export Storybook does not expect. Run lint | Lint fails, reporting a Storybook plugin rule. Revert |
| TC-03-03 | Auto, Negative | Give a story's `args` a wrong type (for example `type: 'HOLD'`). Run `npm run build` | The type check fails on the story file. Revert |
| TC-03-04 | Auto | `npm run build` | Passes |

### 4. Shared theme; the app is unchanged (AC 6)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-04-01 | Auto | Search the source for `createTheme(` | The app-wide theme is created only in the shared theme module, and the app root and Storybook preview both import it. (The login page has its own light and dark themes, which are separate and unchanged) |
| TC-04-02 | Manual | With the test stack running, open the trade history page (BTC-USDT) and screenshot it. Compare with PRE-01 | No visible difference in the statistics cards, the table or the layout |
| TC-04-03 | Manual | Click through login, signals, spot grids and settings | Pages look and behave as before. No new console errors |

### 5. Visual tests (AC 8, 9)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-05-01 | Auto | With no baselines present, run the visual test command, then run it with the update option | The first run writes a baseline for each statistics card story in `visual-tests/__screenshots__/` and fails, because a missing baseline is never accepted silently. The update run passes |
| TC-05-02 | Auto | Run the visual test command again with no changes | Passes. No baseline changes (`git status` shows nothing new under the baseline folder) |
| TC-05-03 | Auto, Negative | Temporarily change the card's appearance, for example the chip colour or label text. Run the visual tests | The affected stories fail. Expected, actual and diff images are saved where the docs say, and the terminal names the failing stories |
| TC-05-04 | Manual | Open the diff image from TC-05-03 | The diff highlights the changed area. It does not show noise everywhere |
| TC-05-05 | Auto | With the temporary change still in place, re-run with the update option | The baselines are rewritten, and the next run passes. Then revert the change, re-run with the update option, and confirm the baselines match the originals in git again |
| TC-05-06 | Auto | Run the visual tests three times in a row | The same result every time. No flaky differences from fonts, animation or timing |
| TC-05-07 | Auto | Check git | Baseline images are tracked and committed. Expected, actual and diff output from failures is ignored by git |

### 6. Pre-push hook (AC 10, 11, 12)

The agent never pushes, so the hook is tested by running it directly with the input Git passes on a push: the remote name and URL as arguments, and lines of `<local ref> <local sha> <remote ref> <remote sha>` on standard input. The maintainer confirms the real behaviour with a real push in TC-06-09.

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-06-01 | Auto | From the repo root, run `npm install` | `git config core.hooksPath` prints the committed hooks folder (`.githooks`) |
| TC-06-02 | Auto | Check the hook file | `.githooks/pre-push` is committed and executable |
| TC-06-03 | Auto | Run the hook with input describing a push whose commits change a frontend file | The visual tests run. Exit code 0 when they pass |
| TC-06-04 | Auto, Negative | Make a visual test fail (as in TC-05-03), then repeat TC-06-03 | Exit code is not 0. The message names the failing stories, where the diff images are, and the command to accept an intended change. Revert |
| TC-06-05 | Auto | Run the hook with input describing a push whose commits change only non-frontend files (for example a Go file or a document) | Prints that visual tests are skipped. Exit code 0. Visual tests do not run |
| TC-06-06 | Auto | Run the hook with input for a new branch, where the remote sha is all zeros | It works out the changed files without error, and runs or skips correctly |
| TC-06-07 | Auto | Run the hook with input for a branch deletion, where the local sha is all zeros | Nothing to test. Exit code 0 |
| TC-06-08 | Auto | Run the hook from a subfolder of the repo, with Node 24 and npm on the PATH | It finds the frontend folder and runs correctly from anywhere in the repo |
| TC-06-09 | Manual (Maintainer) | Make a real push to `main` that changes the frontend, then one that changes nothing in the frontend | The first runs the visual tests before the push goes through. The second pushes straight away |
| TC-06-10 | Manual (Maintainer) | `git push --no-verify` with a frontend change | The hook does not run. This is standard Git behaviour, documented for deliberate use only |

### 7. CI workflow (AC 7)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-07-01 | Auto | Validate the workflow file, with `actionlint` if available or a YAML parse | Valid syntax. No unknown keys or expressions |
| TC-07-02 | Manual | Read the workflow | Triggers only on push to `main`, with a path filter for the frontend folder. It uses Node 24. Steps run in order: install, lint, build (type-check), story tests in Chromium. There is no visual test step and no secrets |
| TC-07-03 | Manual | Check the existing Docker pipeline | `pipeline.yml` is unchanged |
| TC-07-04 | Manual (Maintainer) | After the first push to `main` that changes the frontend, open GitHub Actions | The frontend workflow runs and passes every step |
| TC-07-05 | Manual (Maintainer) | Push a commit that changes nothing in the frontend | The frontend workflow does not run |

### 8. Production output has no Storybook code (AC 13)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-08-01 | Auto | `npm run build`, then search `dist` for `storybook` and for story file names | No matches |
| TC-08-02 | Auto | Compare the `dist/assets` file list and total size with PRE-02 | Only differences explained by the theme move, with no new large chunks |
| TC-08-03 | Auto | `docker build . -f src/WebUI.React/Dockerfile` | Builds. The image contains no Storybook files and no baseline images |
| TC-08-04 | Auto | Check that `storybook-static/` and test output folders are ignored by git | `git status` is clean after building Storybook and running the tests |

### 9. Documentation (AC 14)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-09-01 | Manual | Read the frontend CLAUDE.md | It documents the commands (`storybook`, `build-storybook`, `test-storybook`, the visual test command and its update option) and the conventions: colocated stories, typed fixtures, `fn()` for callbacks, no store imports, accessibility opt-outs only with a reason, and the pre-push hook with `--no-verify` for deliberate use |
| TC-09-02 | Manual | Check every command in the CLAUDE.md by running it | Each command works as described |

## Sign-off

- Every `Agent` case is run and recorded in `TEST_RESULTS.md` before the ticket is handed over, with negative cases confirmed reverted (`git status` shows only intended changes).
- The maintainer cases (TC-06-09, TC-06-10, TC-07-04, TC-07-05) are run after the first push to `main` and added to the same results file.
- Any failure is recorded with its test case ID, the steps taken and what happened.
