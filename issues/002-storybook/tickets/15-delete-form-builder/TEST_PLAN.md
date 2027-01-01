# Test plan: ticket 15, delete the class-based form builder (contract)

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: STD-01 to STD-04, STD-09 and STD-10. No new stories. Skill review: not applicable.

## Scope

Remove `components/form` (the `Form` component, the `Block`, `InputElement`, `ActionElement`, `ComputeElement`, `NumberElement` and `InputOption` classes, and its `elements/`), now that tickets 12 to 14 have migrated all five importers. Update the frontend CLAUDE.md.

## Step 0

- STD-PRE-2 on the starting commit.
- Record the bundle size (STD-PRE-3), so the removal's saving can be shown.

## Test cases

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-15-01 | Auto | Before deleting: search for any import of `components/form` | None. If any are found, stop: an earlier migration is incomplete |
| TC-15-02 | Auto | Delete the folder, then `npm run build` | Passes |
| TC-15-03 | Auto | `npm run lint` | Passes, with no unused leftovers (for example the old `useDebounce` helper or `lodash` `camelCase` used only by the builder) |
| TC-15-04 | Auto | `npm run test-storybook` and `npm run test-visual` | All pass. No baseline changes |
| TC-15-05 | Auto | Bundle size compared with Step 0 | The same or smaller. The difference is recorded |
| TC-15-06 | Auto | Dependencies used only by the builder | Listed. Each is removed from `package.json`, or kept with a reason |
| TC-15-07 | Manual | Frontend CLAUDE.md | No mention of the builder. Points to the shared fields and react-hook-form with Zod |
| TC-15-08 | Manual | Test environment: create and update an exchange setting, a sync setting and a spot grid | All work as after tickets 12 to 14 |
