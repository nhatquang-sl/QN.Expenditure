# 13: Sync setting form migration

**Spec:** `../../SPEC.md`, slice S12

**What to build:** The sync setting create and update screens use react-hook-form with a Zod schema and the shared fields, instead of the class-based form builder. A developer can see the form's validation errors and a successful submit in Storybook. In the app, creating, updating, deleting and triggering a sync for a symbol work as before.

**Blocked by:** 11 (Shared form fields)

**Status:** ready-for-agent

- [ ] The sync setting screens no longer use the form builder
- [ ] Validation rules live in a Zod schema in the feature's types, and form types are derived from it
- [ ] Stories cover the empty create form, the pre-filled update form, validation errors and submit. Submit records the parsed values, including dates
- [ ] Creating, updating, deleting and syncing trade history for a symbol work against the WebAPI
- [ ] Lint, build and story tests pass. Visual tests pass locally, and the new baselines are committed
