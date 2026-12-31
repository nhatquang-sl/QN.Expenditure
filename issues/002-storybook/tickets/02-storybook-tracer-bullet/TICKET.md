# 02: Storybook tracer bullet on the statistics card

**Spec:** `../../SPEC.md`, slice S2

**What to build:** A developer can run Storybook alongside the app and open the trade history statistics card on its own, in several states, with fixed sample data and no backend. That one component goes through every layer the rest of the work depends on:
- the shared MUI theme (moved out of the app root so the app and Storybook use the same one), fonts, date picker localisation and an in-memory router, applied to every story;
- accessibility checks that fail on violations;
- story tests running in real Chromium through Vitest;
- Storybook lint rules under the existing zero-warning lint;
- a new frontend pull request workflow that runs lint, build, story tests and Chromatic, separate from the Docker build and deploy pipeline;
- a first Chromatic baseline on `main`.

The frontend CLAUDE.md documents the Storybook commands and story conventions: colocated stories, typed fixtures, callbacks recorded with `fn()`, no importing the app store, and accessibility opt-outs only with a written reason.

**Maintainer actions:** create a private Chromatic project, add its project token as a GitHub secret, and optionally require the workflow in branch protection on `main`.

**Blocked by:** 01 (Runtime upgrade)

**Status:** ready-for-agent

- [ ] `npm run storybook` opens Storybook showing the statistics card stories (buy, sell, empty or zero, large numbers), styled exactly as in the app
- [ ] Bare imports from the source folder resolve in stories as they do in the app
- [ ] `npm run test-storybook` runs every story in Chromium and passes
- [ ] A deliberately introduced accessibility violation makes the story test fail, and is then removed
- [ ] Story files are linted, and are type-checked by `npm run build`
- [ ] The app uses the shared theme module and looks unchanged
- [ ] A pull request touching the frontend runs lint, build, story tests and Chromatic. A pull request touching only other parts of the repo does not
- [ ] Chromatic shows the statistics card snapshots, and the baseline is accepted on `main`
- [ ] The production bundle and Docker image contain no Storybook code
- [ ] The frontend CLAUDE.md documents the Storybook commands and story conventions
