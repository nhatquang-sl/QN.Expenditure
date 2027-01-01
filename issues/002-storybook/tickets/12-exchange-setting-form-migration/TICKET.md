# 12: Exchange setting form migration

**Spec:** `../../SPEC.md`, slice S11

**What to build:** The exchange setting create and update screens use react-hook-form with a Zod schema and the shared fields, instead of the class-based form builder. A developer can see the form's validation errors and a successful submit in Storybook, with no backend. In the app, creating, updating and deleting exchange settings work as before, using the existing mutation hooks.

**Blocked by:** 11 (Shared form fields)

**Status:** ready-for-agent

- [ ] The exchange setting screens no longer use the form builder
- [ ] Validation rules live in a Zod schema in the feature's types, and form types are derived from it
- [ ] Stories cover the empty create form, the pre-filled update form, validation errors and submit. Submit records the parsed values
- [ ] Creating, updating and deleting an exchange setting work against the WebAPI, with the same success and error notifications
- [ ] Lint, build and story tests pass. Visual tests pass locally, and the new baselines are committed
