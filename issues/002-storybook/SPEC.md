# Storybook for the React frontend

**Status:** ready-for-agent

## Problem Statement

Today, the only way to see a frontend component is to run the whole app: the .NET WebAPI, a logged-in session, synced exchange data, and often a live Binance feed. Checking how a statistics card handles a negative PnL, how the trade table looks when empty, or whether a form shows the right validation message means getting real data into that exact state first. That is slow, and some states (loading, errors, extreme numbers) are hard to reach at all.

Components are also hard to look at in isolation because they are tangled with app context. Some read the Redux store directly, the candlestick chart fetches from Binance and opens a WebSocket inside the component, and four create and update screens are built with an old class-based form builder that differs from the react-hook-form and Zod pattern the newer screens use. The same chart helpers also exist twice, with one copy no longer used.

Nothing checks the frontend automatically. There are no frontend tests, CI only builds the Docker image after code reaches `main`, and visual or accessibility regressions are found by chance, if at all.

## Solution

Add Storybook to the React frontend as a workbench that runs alongside the app in development. Every reusable component can be opened on its own, in each state that matters, with fixed sample data and no backend, login or live market feed.

To make that possible, components are refactored first, guided by the installed agent skills (React best practices, composition patterns, web interface guidelines). Components that read the store or the network are split into a part that only takes props and a thin wrapper that supplies the data. The old form builder is replaced by shared form fields built on react-hook-form and Zod, and the unused chart copies are deleted.

Stories double as the frontend's test suite. Each one runs in a real browser with accessibility checks that fail on violations. Interactive components also get interaction tests. Visual tests screenshot every story in a local browser and compare it with a baseline image committed to the repo, so a visual change is only accepted by updating and committing its baseline. A new CI workflow runs lint, build and the story tests on every push to `main` that changes the frontend. Before each component is refactored, a story captures its current look, so the refactor itself runs against a visual baseline.

The work ships as a series of small slices committed straight to `main`, each leaving the app and Storybook working.

## User Stories

1. As a frontend developer, I want to run Storybook alongside the app in development, so that I can build a component without starting the WebAPI or logging in.
2. As a frontend developer, I want every reusable component to have stories, so that I can find and open any component on its own.
3. As a frontend developer, I want stories for loading, empty, error and normal states, so that I can check every state without reproducing it with real data.
4. As a frontend developer, I want stories with edge values such as very large numbers, negative PnL and long symbol names, so that I can see layout breakage before users do.
5. As a frontend developer, I want stories to use the same MUI theme, fonts and date handling as the app, so that what I see in Storybook matches production.
6. As a frontend developer, I want stories to use typed sample data based on the generated API types, so that sample data breaks at compile time when the API changes.
7. As a frontend developer, I want stories to never call the WebAPI or Binance, so that they are fast, work offline and always look the same.
8. As a frontend developer, I want callbacks in stories to be recorded, so that I can see which handler fired and with what values.
9. As a frontend developer, I want bare imports from the source folder to work in stories as they do in the app, so that I don't write different imports for stories.
10. As a frontend developer, I want stories to sit next to their components, so that I update both together.
11. As a frontend developer, I want components that read the Redux store split into a props-driven part and a thin wrapper, so that I can show them in Storybook without a mock store.
12. As a frontend developer, I want the snackbar's display to take its message and open state as props, so that I can see each severity and message length in isolation.
13. As a frontend developer, I want the current price and total profit displays to take their values as props, so that I can see positive, negative and missing values.
14. As a frontend developer, I want the candlestick chart to take candles, grid lines and an optional live candle as props, so that I can render it with fixed data.
15. As a frontend developer, I want fetching candles and the live Binance feed handled by a hook, so that the spot grid and signal screens share one data path.
16. As a frontend developer, I want the unused chart helper copies removed, so that there is only one chart implementation to maintain.
17. As a frontend developer, I want shared text, number, select and date-time fields built on react-hook-form, so that every form uses the same building blocks.
18. As a frontend developer, I want the exchange setting form moved to react-hook-form and Zod, so that it follows the same pattern as the newer forms.
19. As a frontend developer, I want the sync setting form moved to react-hook-form and Zod, so that its validation rules are in a schema.
20. As a frontend developer, I want the spot grid create and update forms moved to react-hook-form and Zod, so that the old form builder can be deleted.
21. As a frontend developer, I want the class-based form builder deleted once nothing uses it, so that there is one way to build forms.
22. As a frontend developer, I want each form to have stories showing validation errors and a successful submit, so that I can check form behaviour without the backend.
23. As a frontend developer, I want accessibility checks to run on every story and fail on violations, so that accessibility problems are caught while I build.
24. As a frontend developer, I want a story to be able to turn the accessibility check off only with a written reason, so that exceptions are deliberate and visible.
25. As a frontend developer, I want interaction tests on the trade table's paging and sorting, so that I know the right handlers fire with the right values.
26. As a frontend developer, I want interaction tests on the signal search bar, so that I know filters and search submit correctly.
27. As a frontend developer, I want interaction tests on the month calendar's navigation, so that moving between months keeps working.
28. As a frontend developer, I want interaction tests on the signal chart dialog opening and closing, so that the dialog behaves correctly.
29. As a frontend developer, I want interaction tests on form fields and forms, so that validation messages and submitted values are checked.
30. As a frontend developer, I want to run all story tests with one command, so that I can check everything before I push.
31. As a frontend developer, I want story tests to run in a real browser, so that charts, dialogs and layout behave as they do for users.
32. As a frontend developer, I want story files linted with the same zero-warning rule as the rest of the code, so that stories don't become a lower-quality corner.
33. As a frontend developer, I want story files type-checked by the normal build, so that a broken story fails the build.
34. As a frontend developer, I want the project on a supported Node version, so that current Storybook and its tooling install and run.
35. As a frontend developer, I want TypeScript and the TypeScript lint plugins upgraded together, so that Storybook's minimum TypeScript version is met without lint breaking.
36. As a frontend developer, I want the required Node version recorded in the project, so that my machine, Docker and CI all use the same version.
37. As the project maintainer, I want lint, build and story tests to run on every push that changes the frontend, so that a broken change on `main` is reported straight away.
38. As the project maintainer, I want the visual differences a change introduces saved as images, so that I can review UI changes as images, not just code.
39. As the project maintainer, I want changed screenshot baselines committed with the change that caused them, so that every visual change is deliberate and visible in the commit.
40. As the project maintainer, I want the baselines on `main` to match what is live, so that each change is compared with the current UI.
41. As the project maintainer, I want each component's current look captured before it is refactored, so that the refactor is checked against a baseline.
42. As the project maintainer, I want frontend checks kept separate from the Docker build and deploy pipeline, so that a failing story test cannot block a backend deploy.
43. As the project maintainer, I want each slice committed on its own, so that I can review it properly and revert it on its own.
44. As the project maintainer, I want Storybook to run only in development and CI, so that the production bundle and Docker image behave as before.
45. As the project maintainer, I want visual testing to run locally without an external service, so that the UI of a personal trading tool never leaves my machine.
46. As the project maintainer, I want the frontend CLAUDE.md to describe Storybook's commands and story conventions, so that future agent sessions write stories the same way.
47. As the project maintainer, I want the build to stop printing all environment variables to the browser console, so that configuration is not exposed in production.
48. As an AI agent working on the frontend, I want the installed skills applied while refactoring components, so that the refactors follow agreed React, composition and interface guidelines.
49. As an AI agent working on the frontend, I want a clear rule that props-driven components never import the app store or call the network, so that I keep new components story-ready.
50. As an end user of the app, I want spot grid, signal, trade history and settings screens to behave exactly as before, so that the refactor does not disrupt my trading workflow.
51. As an end user of the app, I want accessibility fixes from the review applied, so that labels, focus and contrast work better with assistive technology.
52. As an end user of the app, I want charts to keep showing live candles, so that moving the data fetching into a hook changes nothing for me.

## Implementation Decisions

**Scope**
- Storybook follows the "simple component" and "composite component" stages of the Intro to Storybook approach. Every story renders a component driven only by props. No stories need the Redux store or a mocked API, and whole pages are not storied.
- Current Storybook documentation is the source of truth. The tutorial is flagged as out of date and is used for its approach only.

**Prerequisites**
- Node moves to the current LTS line (24) for local development, the Docker build stage and CI, and the required version is recorded in the project.
- TypeScript is upgraded to the minimum Storybook supports (5.9 or later), and the TypeScript lint plugins are upgraded with it.
- The build stops logging all environment variables to the console.

**Storybook setup**
- Storybook uses the React and Vite framework and reuses the app's Vite config, so bare imports from the source folder resolve the same way.
- Add-ons: accessibility, Vitest (browser mode with Chromium) and themes for MUI. Stories are linted with the Storybook lint plugin.
- Global decorators provide the MUI theme and baseline styles, date picker localisation with dayjs, and an in-memory router. They do not provide the Redux store or React Query, because no story needs them.
- The MUI theme moves out of the app root into its own module, shared by the app and Storybook.
- The accessibility check is set to fail on violations for all stories. A story may opt out only with a comment giving the reason.
- Stories are colocated with their components and titled automatically from their folder. Sample data is typed from the generated API client's types and kept beside the story.
- Stories never import the app's store module, because it creates the API clients and the token refresh interceptor when imported.

**Component refactors**
- Redux readers (current price, total profit, snackbar) are split into a presentational component that takes props and a thin container that keeps the store access. Existing callers use the container and do not change.
- The chart is split into a presentational candlestick chart (inputs: candles, grid lines, optional live candle) and a hook that fetches candles for a pair, interval and optional time range and keeps the live candle up to date from the Binance feed. The spot grid and signal chart screens use the hook and pass the data in.
- The unused duplicate chart helpers in the spot grid feature are deleted. The number-formatting helpers that spot grid screens still use stay.
- The class-based form builder is replaced. Shared react-hook-form fields (text, number, select, date-time) are built first. Then each consumer moves to react-hook-form with a Zod schema in its feature types, in order: exchange setting, sync setting, spot grid create and update. The builder is deleted with the last move. Pages keep their existing React Query mutation hooks.
- Remaining components (trade table, statistics card, signal statistics panel, month calendar, signal search bar, signal chart dialog, backdrop loading, error page) get the fixes that the skills find.
- Where a skill conflicts with the repo's own conventions (inline handlers rather than `useCallback`, `toSorted()`, consistent upper-case comparisons), the repo conventions win. Next.js, Server Components and React 19 guidance is ignored, because this is a Vite single-page app on React 18.

**CI and visual testing**
- A new frontend checks workflow runs on pushes to `main`, only when the frontend changes. It reports problems after a push rather than blocking them, because work is committed straight to `main`. In order, it runs lint, type-check and build, then the story tests (rendering, accessibility, interactions) in a Playwright container. It does not run visual tests.
- The existing Docker build and deploy pipeline is unchanged.
- Visual tests run locally only, with their own command. Each story is screenshotted in Chromium and compared with a baseline image committed next to the story. A difference beyond a small threshold fails the test and saves the expected, actual and diff images.
- Baselines are created on the maintainer's Mac. They are local-only because font rendering differs between macOS and CI's Linux runners, so Mac baselines would always fail in CI.
- An intended visual change is accepted by re-running the visual tests with the update option and committing the new baselines. The commit shows the image change for review. A Git pre-push hook runs the visual tests whenever the commits being pushed change the frontend, and cancels the push if they fail. The hook is committed in a `.githooks/` folder and enabled through Git's `core.hooksPath` setting, set by a `prepare` script in the root `package.json`, so no hook manager is needed. `git push --no-verify` skips it when that is deliberate.
- No external visual testing service is used, so no account or token is needed.

**Delivery**
- The work ships as the vertical slices listed in "Vertical Slices" below, each committed straight to `main` and each leaving the app working. There are no pull requests or feature branches.
- Before a component is refactored, a story captures its current look as a committed baseline. The refactor is then reviewed against that baseline, and the final stories target the new interface.
- The agent implements each slice, verifies it and stages it. The maintainer commits and pushes to `main`.

## Testing Decisions

**What makes a good test here**
- A test checks behaviour a user or calling component can observe: what renders for given props, which callback fires with which values, what the user sees after an interaction, and whether the result is accessible. It does not check internal state, hook internals or markup structure that a user can't see.
- A refactor that keeps behaviour and appearance must pass every existing test without editing them.

**One test seam: the story**
- Every presentational component is tested through its stories, with props as input and callbacks captured as output. Stories run in real Chromium through the Vitest add-on, locally with one command and in CI.
- Each story checks three things:
  - **Rendering and accessibility:** it renders without errors and passes the axe check, which fails on violations.
  - **Behaviour:** interaction tests (play functions) cover the trade table's paging and sorting, the signal search bar, month calendar navigation, the signal chart dialog opening and closing, shared form fields, and each migrated form (invalid input shows its message, valid input submits the parsed values).
  - **Appearance:** a local visual test screenshots every story and compares it with its committed baseline.
- Display-only components get rendering, accessibility and visual checks, without interaction tests.

**Deliberately not separate seams**
- Zod schemas are tested through the form stories' interaction tests, not with separate unit tests.
- Thin containers, the candle data hook, Redux selectors and React Query hooks are plumbing at the edges of the app. They are checked by a manual test of each affected page per slice, not by automated tests. Automating them would need a second seam with network and WebSocket mocks.

**Modules tested**
- Shared components: trade table, backdrop loading, error page, snackbar display, candlestick chart, shared form fields.
- Feature components: statistics card, signal statistics panel, signal search bar, signal chart dialog, month calendar, spot grid status and summary tabs, current price, total profit.
- Forms: exchange setting, sync setting, spot grid create and update.

**Prior art**
- The frontend has no tests yet, so these are the first.
- The closest example in the repo is the backend's xUnit suites, which test behaviour through command and query handlers rather than internals. The stories apply the same idea at the component level.

**Per slice verification**
- Lint, build and story tests pass locally.
- New stories render in Storybook without accessibility violations.
- The app is run against the WebAPI and every page the slice touches is checked by hand.
- From the CI slice on, the frontend checks workflow passes. The visual tests pass locally, and any updated baselines are committed and reviewed in the commit diff.
- For dependency changes, the Docker image still builds.

## Vertical Slices

Each slice is a thin path that cuts end to end: the component change, its stories, tests (rendering, accessibility, and interactions where relevant), lint and build, CI, and committed visual baselines. A finished slice can be demonstrated in Storybook, and the app pages it affects still work.

- **HITL** slices need the maintainer, for example to review new visual baselines.
- **AFK** slices can be implemented and verified by the agent alone.

The first Storybook slice (S2) is the tracer bullet. It takes a single component through every layer, including the CI workflow and local visual tests, before more components are added. This differs from an earlier draft that added CI and visual testing after setup. Merging them means the gates are proven on the first story, rather than bolted on later.

| # | Title | Type | Blocked by | User stories |
| --- | --- | --- | --- | --- |
| S1 | Runtime upgrade: Node 24, TypeScript 5.9, lint plugins, stop logging env | AFK | None | 34, 35, 36, 47 |
| S2 | Tracer bullet: Storybook, shared theme, decorators, accessibility, Vitest, lint plugin, CI workflow, pre-push hook and local visual tests, proven on the statistics card | AFK | S1 | 1, 5, 6, 7, 8, 9, 10, 23, 24, 30, 31, 32, 33, 37, 38, 39, 40, 42, 44, 45, 46, 49 |
| S3 | Characterisation stories for components that already take props: trade table, backdrop loading, error page, signal statistics panel, signal search bar, month calendar, spot grid tabs | HITL (approve baselines) | S2 | 2, 3, 4, 41 |
| S4 | Snackbar split into display and container, with stories | AFK | S2 | 11, 12 |
| S5 | Current price and total profit split into display and container, with stories | AFK | S2 | 11, 13 |
| S6 | Chart split into a presentational chart and a candle data hook, dead chart copies removed, stories with fixed candles | AFK | S2 | 14, 15, 16, 52 |
| S7 | Trade table: skill fixes, paging and sorting interaction tests | AFK | S3 | 25, 48, 51 |
| S8 | Signal search bar and chart dialog: skill fixes, interaction tests | AFK | S3, S6 | 26, 28, 48, 51 |
| S9 | Month calendar, statistics card, signal statistics panel, backdrop loading, error page: skill fixes, calendar interaction tests | AFK | S3 | 27, 48, 51 |
| S10 | Shared react-hook-form fields (text, number, select, date-time) with stories and validation interaction tests | AFK | S2 | 17, 29 |
| S11 | Exchange setting form moved to react-hook-form and Zod, with stories | AFK | S10 | 18, 22, 29, 50 |
| S12 | Sync setting form moved to react-hook-form and Zod, with stories | AFK | S10 | 19, 22, 29, 50 |
| S13 | Spot grid create and update forms moved, class-based form builder deleted | AFK | S10 | 20, 21, 22, 29, 50 |

**Done when**

- **S1:** the app runs, and build, lint and the Docker image build all pass on Node 24. The browser console no longer shows the environment variables.
- **S2:**
  - The statistics card stories show in Storybook, and the story test command passes.
  - A deliberate accessibility violation fails the test.
  - The CI workflow runs lint, build and story tests on a push to `main`. The visual tests pass locally, and the first baselines are committed.
  - The frontend CLAUDE.md lists the Storybook commands and story conventions.
- **S3:** a baseline exists for every listed component before S7 to S9 change it.
- **S4 to S6:**
  - Callers keep using the container, and the app pages behave as before, including the live chart feed.
  - These components have no baseline from before the refactor, because they can't render without the store or the network. Checking the affected pages by hand is the guard instead.
- **S7 to S9:** visual test differences show only intended changes, and the updated baselines are committed. Accessibility checks pass, with no opt-outs unless a reason is given.
- **S10 to S13:** each form shows its validation messages and submits parsed values in stories, and its create and update flows work against the WebAPI. After S13, nothing imports the old form builder.

**Order and coverage**

- After S2, slices S3, S4, S5, S6 and S10 do not depend on each other. The agreed way of working is still one slice at a time.
- User story 43 (one commit per slice) is met by the slicing itself. Every other user story maps to at least one slice.

## Out of Scope

- Stories for whole pages or for components connected to the Redux store or React Query, and API mocking with MSW. This is a possible follow-up once the store module's import-time side effects are removed.
- A design system, theming work or dark mode. Storybook shows the existing default MUI theme.
- Upgrading React to 19, and the React view transitions skill that depends on it.
- The taste-skill design and copywriting skills.
- Automated tests for containers, hooks, Redux slices or the generated API client.
- Changes to the WebAPI, the trading API or the Docker build and deploy pipeline, apart from the Node version in the frontend Dockerfile.
- Moving server data out of the remaining Redux slices into React Query.
- Running visual tests in CI. A possible follow-up is to generate baselines inside a fixed Playwright Docker image, so macOS and CI render the same and CI can enforce them.

## Further Notes

- Storybook's current requirements are Node 22.12 or later and TypeScript 5.9 or later. The project is on Node 20 and TypeScript 5.2 today, which is why the upgrades come first. Node 24 was chosen over 22 because 22 reaches end of life in April 2027.
- The Storybook docs do not cover `vite-tsconfig-paths` directly. Setup must confirm that bare imports resolve, and add an alias in Storybook's Vite config if they do not.
- The MUI recipe in the Storybook docs predates the current version. The theme decorator's setup must be checked against the current themes add-on.
- The live Binance feed means a chart story must never mount the data hook. Only the presentational chart is storied, with fixed sample candles, so visual baselines stay stable.
- Work is committed straight to `main`, so the pre-push hook is the only check that runs before code reaches `main`. CI reports lint, build and story test failures after the push.
- Each ticket has its own folder under `tickets/`, holding its `TICKET.md`, and its `TEST_PLAN.md` and `TEST_RESULTS.md` once it has been worked. Documents that cover the whole spec stay next to this file.

## Change Log

| Date | Change | Decided by | Reason |
| --- | --- | --- | --- |
| 1 January 2027 | Node 24 replaces Node 22 as the target runtime. | Maintainer | Node 22 reaches end of life in April 2027. Storybook needs 22.12 or later, which 24 meets. |
| 1 January 2027 | The pre-push hook gets its own automated test (`.githooks/pre-push.test.zsh`), a second test seam beside the stories. | Maintainer | The hook decides from Git's push input whether the frontend changed, with edge cases (new branch, deletion, running from a subfolder). A test keeps them protected when the hook is edited. |
| 1 January 2027 | Visual tests run as their own Vitest project: one test file renders every story through Storybook's portable stories and compares a screenshot with a baseline in `visual-tests/__screenshots__/`, rather than a baseline next to each story. | Agent, during ticket 02 | Storybook documents no per-story screenshot recipe. Portable stories use only documented pieces, pick up new stories automatically, and keep visual tests separate from the story tests CI runs. |
| 1 January 2027 | Slices are committed straight to `main`, with no pull requests or feature branches. The frontend CI workflow runs on push to `main` only. | Maintainer | A single-maintainer project gains little from pull requests now that visual tests run locally through the pre-push hook. Trade-off accepted: CI reports after the push instead of gating a merge, and baseline image changes are reviewed in the commit diff. |
| 1 January 2027 | A committed Git pre-push hook runs the visual tests when the frontend changes, using `core.hooksPath` rather than a hook manager. | Maintainer | CI cannot run visual tests, so the hook is what enforces them. Before push runs once per push, which is cheap enough to keep, where before commit would be skipped for being too slow and after commit cannot block anything. The hook runs only the visual tests: lint, build and story tests stay in CI, to keep pushes fast. |
| 1 January 2027 | Local screenshot tests with committed baselines replace Chromatic. Visual tests run locally only for now. CI runs lint, build and story tests, with no visual tests. | Maintainer | Avoids an external service and its token, and keeps the UI on the maintainer's machine. Local only because macOS and Linux render fonts differently. Running visual tests in CI is a possible follow-up (see Out of Scope). |
