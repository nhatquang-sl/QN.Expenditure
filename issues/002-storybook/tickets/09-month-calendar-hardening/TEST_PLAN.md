# Test plan: ticket 09, month calendar hardening

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: all. Skill review: yes.

## Current behaviour

- `MonthCalendar({ group, greenScale, redScale })` is display-only.
- It lays out `group.cells` in Monday-first weeks. Each cell shows "d/m" and "pct%".
- Colour comes from a 10-step green (up) or red (down) scale, with white text from step 5. Flat or empty cells are white.
- The heading and table label are "MonthName Year".
- **It has no month navigation and no day selection.** The ticket's interaction tests ("previous and next change the month", "selecting a day calls its handler") do not match the component.
- Accessibility gaps: direction is shown by colour only, and day headers have no explicit `scope`.

## Open questions for the start of this ticket

1. **Interaction tests.** The component has nothing to interact with. Proposal: replace the ticket's interaction criteria with display and accessibility checks (below), and check whether the candle analytics page (which renders one calendar per month) has navigation worth testing. If it does not, record that.
2. **Direction without colour.** Proposal: add a text or icon cue (for example "▲ 1.2%" or "▼ 0.8%"), visible or screen-reader-only, so direction does not depend on colour alone.

## Step 0

- STD-PRE-1: the candle analytics page with several months.
- Confirm that ticket 03's calendar baselines pass (STD-PRE-2).

## Test cases

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-09-01 | Auto | Story: a month starting on Sunday | The first week has 6 empty cells before the 1st, confirming the Monday-first layout |
| TC-09-02 | Auto | Story: cells at each scale boundary (minimum, the middle, steps 4 and 5, maximum) | Background steps match the scale. Text turns white at step 5. Checked against known colour values from the scale definitions, not recomputed |
| TC-09-03 | Auto | Story: a flat cell (0%) and a missing cell | Both white, with no percentage text for the missing cell |
| TC-09-04 | Auto | Accessibility check on every story | Passes with no opt-outs. Day headers are exposed as column headers |
| TC-09-05 | Auto | Direction cue (if question 2 is adopted): find an up cell and a down cell by accessible text | Each announces its direction, not only its colour |
| TC-09-06 | Auto, Negative | Remove the direction cue temporarily (STD-11) | TC-09-05 fails. Revert |
| TC-09-07 | Manual | Contrast: DevTools contrast check on the darkest green and red steps, and on the step 4 and 5 boundary | Text meets WCAG AA contrast |
| TC-09-08 | Manual | Skill findings list (STD-SK-1) | Each finding is fixed or left with a reason |
| TC-09-09 | Auto | Visual tests against ticket 03's baselines | Only intended changes (for example the direction cue), each explained |
| TC-09-10 | Manual | Candle analytics page in the test environment | All months render as before, apart from the agreed changes. No page errors |
