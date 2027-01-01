# 14: Spot grid create and update migration

**Spec:** `../../SPEC.md`, slice S13 (split: migration)

**What to build:** The spot grid create and update screens use react-hook-form with a Zod schema and the shared fields, instead of the class-based form builder. Any computed fields keep working (values the builder derived from other inputs). A developer can see the form's validation errors and a successful submit in Storybook. In the app, creating and updating spot grids work as before.

**Blocked by:** 11 (Shared form fields)

**Status:** ready-for-agent

- [ ] The spot grid create and update screens no longer use the form builder
- [ ] Validation rules, including relationships between fields such as lower and upper price, live in a Zod schema in the feature's types
- [ ] Values that were computed from other inputs still update as the user types
- [ ] Stories cover create, update, validation errors (including errors that involve more than one field) and submit with parsed values
- [ ] Creating and updating a spot grid work against the WebAPI, and the grid detail page shows the saved values
- [ ] Lint, build and story tests pass. Visual tests pass locally, and the new baselines are committed
