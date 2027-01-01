# 04: Snackbar display split

**Spec:** `../../SPEC.md`, slice S4

**What to build:** The global snackbar becomes a display component that takes its message, severity and open state as props and reports closing through a callback, plus a thin container that keeps the existing Redux wiring. A developer can see every severity and message length in Storybook. In the app, notifications appear and close exactly as before.

**Blocked by:** 02 (Storybook tracer bullet on the statistics card)

**Status:** ready-for-agent

- [ ] The snackbar display does not import the app store or the Redux library
- [ ] Stories cover each severity, a long message and the closed state, and closing is recorded as a callback
- [ ] Existing callers use the container unchanged
- [ ] In the app, a notification still appears after an action (for example saving a setting) and closes on dismiss and on timeout
- [ ] Lint, build and story tests pass. Visual tests pass locally, and baselines for the new stories are committed
