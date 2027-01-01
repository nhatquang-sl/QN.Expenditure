# 02: Storybook tracer bullet on the statistics card

**Spec:** `../../SPEC.md`, slice S2

**What to build:** A developer can run Storybook alongside the app and open the trade history statistics card on its own, in several states, with fixed sample data and no backend. That one component goes through every layer the rest of the work depends on:
- the shared MUI theme (moved out of the app root so the app and Storybook use the same one), fonts, date picker localisation and an in-memory router, applied to every story;
- accessibility checks that fail on violations;
- story tests running in real Chromium through Vitest;
- Storybook lint rules under the existing zero-warning lint;
- a new frontend CI workflow that runs lint, build and story tests on pushes to `main`, separate from the Docker build and deploy pipeline;
- local visual tests: a command that screenshots each story in Chromium and compares it with a baseline image committed to the repo, with an update option to accept intended changes;
- a Git pre-push hook that runs the visual tests before a push leaves the machine, and cancels the push if they fail. The hook is committed in a `.githooks/` folder at the repo root and enabled with Git's `core.hooksPath` setting, which a `prepare` script in the root `package.json` sets on install, so no hook manager dependency is added. It runs only when the commits being pushed change files under the frontend folder, and on failure it names the failing story, where the diff images are, and the command to accept an intended change.

The frontend CLAUDE.md documents the Storybook commands and story conventions: colocated stories, typed fixtures, callbacks recorded with `fn()`, no importing the app store, accessibility opt-outs only with a written reason, and the visual test workflow (the pre-push hook runs them, update baselines on purpose and commit them, `git push --no-verify` skips the hook only when deliberate).

**First step:** check the current Storybook and Vitest docs for the screenshot assertion and where baselines are stored, before writing code.

**Blocked by:** 01 (Runtime upgrade)

**Status:** implemented and verified locally, awaiting commit, push and the maintainer checks

**Test results:** `TEST_RESULTS.md` (46 of 46 agent cases pass, 4 maintainer cases pending)

- [x] `npm run storybook` opens Storybook showing the statistics card stories (buy, sell, empty or zero, large numbers), styled exactly as in the app
- [x] Bare imports from the source folder resolve in stories as they do in the app
- [x] `npm run test-storybook` runs every story in Chromium and passes
- [x] A deliberately introduced accessibility violation makes the story test fail, and is then removed
- [x] Story files are linted, and are type-checked by `npm run build`
- [x] The app uses the shared theme module and looks unchanged
- [ ] A push to `main` that changes the frontend runs lint, build and story tests. A push that changes only other parts of the repo does not
- [x] The visual test command creates baselines for the statistics card stories, and they are committed
- [x] A deliberate visual change makes the visual test fail and saves expected, actual and diff images. Re-running with the update option accepts it
- [x] After `npm install` at the repo root, Git uses the committed hooks folder (`git config core.hooksPath` shows it)
- [x] Pushing a commit that changes the frontend runs the visual tests. A failing visual test cancels the push with a clear message (verified by running the hook directly; real push pending)
- [x] Pushing commits that change nothing in the frontend skips the visual tests (verified by running the hook directly; real push pending)
- [x] The production bundle and Docker image contain no Storybook code
- [x] The frontend CLAUDE.md documents the Storybook commands and story conventions
