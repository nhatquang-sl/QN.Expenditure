# Test plan: ticket 10, display components hardening

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: all. Skill review: yes.

## Components and known gaps

| Component | Known gaps found in the survey |
| --- | --- |
| Statistics card | Meaning relies on the chip colour alongside its text. Check label and value pairing for screen readers |
| Signal statistics panel (view from ticket 03) | Success and error meaning shown by colour only. The six period cards are not a list. There is no error state (an error renders nothing) |
| Backdrop loading | The progress indicator has no accessible name or live region |
| Not found page | A redundant `statusText \|\| statusText` expression. The unused duplicate `ErrorPage` (if ticket 03 confirmed it dead) |

## Open questions for the start of this ticket

1. **Error state for the statistics panel.** An error currently renders nothing. Add a visible "Could not load statistics" message? Proposal: yes. It is user-visible behaviour, tested below.
2. **Delete `ErrorPage`?** Proposal: yes, if ticket 03 confirmed nothing imports it.

## Step 0

- STD-PRE-1:
  - trade history statistics cards (compare with ticket 02's evidence);
  - the signals statistics panel;
  - a loading backdrop;
  - the not-found page.

## Test cases

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-10-01 | Auto | Accessibility check on every story of the four components | Passes with no opt-outs |
| TC-10-02 | Auto | Backdrop loading story | The progress indicator has an accessible name (for example "Loading") and is announced (`role="progressbar"` with a label, or a live region) |
| TC-10-03 | Auto | Statistics panel: each period card exposes its period name with its figures | Find "Today" and read its signal count by accessible name, not by colour |
| TC-10-04 | Auto | Statistics panel error story (if question 1 is adopted) | Shows the error message instead of nothing |
| TC-10-05 | Auto, Negative | Remove the error message temporarily (STD-11) | TC-10-04 fails. Revert |
| TC-10-06 | Auto | Statistics card: each label is programmatically paired with its value (for example a description list or a table) | A screen reader reads "Total Funds 14917.50" as a pair |
| TC-10-07 | Manual | Contrast on secondary text and chip colours | Meets WCAG AA |
| TC-10-08 | Auto | Not found page stories | Same visible text as before, with the redundant expression removed |
| TC-10-09 | Auto | If `ErrorPage` was deleted, search for its imports | None. The build passes |
| TC-10-10 | Manual | Skill findings list (STD-SK-1) | Each finding is fixed or left with a reason |
| TC-10-11 | Auto | Visual tests against the ticket 02 and 03 baselines | Only intended changes, each explained |
| TC-10-12 | Manual | Trade history, signals and a loading state in the test environment | Look as before, apart from the agreed changes. No page errors |
