# 01: Runtime upgrade

**Spec:** `../../SPEC.md`, slice S1

**What to build:** The frontend runs, builds and lints on Node 24 (the current LTS) with TypeScript 5.9 or later, which current Storybook requires. Local development, the frontend Docker build and CI all use the same Node version, and the project records which version that is. The TypeScript lint plugins are upgraded so they support the new TypeScript, and any type or lint errors that surface are fixed. The app also stops printing every environment variable to the browser console.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] The required Node version (24 LTS) is recorded in the project, and the frontend Docker build uses it
- [ ] TypeScript is 5.9 or later, and the TypeScript lint plugins are on a version that supports it
- [ ] `npm run lint` passes with zero warnings
- [ ] `npm run build` passes
- [ ] The frontend Docker image builds
- [ ] The app runs against the WebAPI, and login, trade history, signals, spot grids and settings pages load as before
- [ ] The browser console no longer shows the environment variables on load
