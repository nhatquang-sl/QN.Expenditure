# 01: Runtime upgrade

**Spec:** `../../SPEC.md`, slice S1

**What to build:** The frontend runs, builds and lints on Node 24 (the current LTS) with TypeScript 5.9 or later, which current Storybook requires. Local development, the frontend Docker build and CI all use the same Node version, and the project records which version that is. The TypeScript lint plugins are upgraded so they support the new TypeScript, and any type or lint errors that surface are fixed. The app also stops printing every environment variable to the browser console.

**Blocked by:** None (can start immediately)

**Status:** done (merged in pull request #5)

**Test results:** `TEST_RESULTS.md` (13 of 13 rows pass)

- [x] The required Node version (24 LTS) is recorded in the project, and the frontend Docker build uses it
- [x] TypeScript is 5.9 or later, and the TypeScript lint plugins are on a version that supports it
- [x] `npm run lint` passes with zero warnings
- [x] `npm run build` passes
- [x] The frontend Docker image builds
- [x] The app runs against the WebAPI, and login, trade history, signals, spot grids and settings pages load as before
- [x] The browser console no longer shows the environment variables on load

**Notes:**
- Lint already failed on `main` (35 problems). Getting to zero meant deleting dead chart files (the spot grid chart copies and an unused chart types file, which ticket 06 had planned to remove) and making small fixes in about 17 files that do not change behaviour.
- `npm audit` dropped from 24 to 21 vulnerabilities. The remaining ones were already there and are outside this ticket.
