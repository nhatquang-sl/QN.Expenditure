# 11: Shared form fields (expand)

**Spec:** `../../SPEC.md`, slice S10

**What to build:** A set of shared form fields built on react-hook-form (text, number, select and date-time) that show their label, help text and validation message consistently. A developer can see each field's states in Storybook. This is the "expand" step: the class-based form builder and its users are untouched, so nothing in the app changes yet.

**Blocked by:** 02 (Storybook tracer bullet on the statistics card)

**Status:** ready-for-agent

- [ ] Each field has stories for empty, filled, disabled and error states
- [ ] Interaction tests: in a small story form with a Zod schema, invalid input shows the field's message and valid input submits the parsed value (numbers as numbers, dates as dates)
- [ ] Each field has an accessible label, and errors are announced to assistive technology
- [ ] The form builder and the screens that use it are unchanged
- [ ] Lint, build and story tests pass. Visual tests pass locally, and the new baselines are committed
