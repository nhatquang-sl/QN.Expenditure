# Test plan: ticket 14, spot grid create and update migration

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: all. Skill review: yes.

## Current behaviour (must be preserved)

- **Fields:** Lower Price, Upper Price, Trigger Price, Number of Grids, Investment, Take Profit, Stop Loss, and a live "Summary Grid".
  - Create defaults: 80000, 100000, 90000, 10 grids, investment 100.
  - Update defaults come from `spotGridClient.get(id)`.
- **Rules (`GridOrderSchema`):**
  - Prices, grids and investment are numbers. Take profit and stop loss are optional numbers. Grid mode defaults to ARITHMETIC.
  - Cross-field rule: upper must be greater than lower, with the error on upper.
  - There are **no positivity or whole-number checks** (for example, a negative number of grids passes).
- **Live summary:**
  - The tabs are recomputed from lower, upper, grids and investment × 0.75, about 1 second after typing (the old builder debounced at 1000 ms).
  - On update, a Status tab is added.
  - On create, changing the trigger price dispatches `setTriggerPrice`, which recolours the chart's grid lines.
- **Submit:** the symbol comes from the Redux `spotGrid` slice.
  - Create calls `spotGridClient.create({...data, symbol})` and resets the form.
  - Update calls `spotGridClient.update(id, UpdateSpotGridCommand.fromJS(...))`.
  - No snackbar, no navigation, and no cache refresh.
- **To verify in Step 0:** the old builder's custom debounced `onChange` may stop react-hook-form from seeing typed values. Confirm what the current forms actually submit, because the migration must not copy a bug by accident.

## Open questions for the start of this ticket

1. **Positivity and whole-number checks.** Add them (grids a positive whole number, prices and investment positive)? Proposal: yes. It is cheap and prevents nonsense grids. Tested below if adopted.
2. **Debounce.** Keep a delay before the summary recalculates, or update on every keystroke? Proposal: update immediately with `useWatch`. The calculation is cheap, and the visual tests only check the settled result.
3. **Refresh after update.** The list and detail do not refresh after an update. Proposal: refresh `['SpotGrids']` and `['SpotGrids', id]` after a save.

## Step 0

- STD-PRE-1:
  - create form with defaults and its summary;
  - create form after changing grids to 4;
  - update form for the seeded grid, including its Status tab;
  - chart grid-line colours before and after changing the trigger price.
- Record the create and update request bodies for the same inputs (checks the `onChange` question above).

## Test cases

### Form stories (the seam; the symbol is passed in as a prop, not read from Redux in the story)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-14-01 | Auto | Stories: Create (defaults), Update (fixed grid, with Status tab), Validation errors, Server error | Each renders. The summary matches the recorded Step 0 values for the same inputs |
| TC-14-02 | Auto | Change Number of Grids from 10 to 4 | The summary shows 4 rows, with profit per grid matching a known worked example |
| TC-14-03 | Auto | Upper price lower than lower price | The "upper must be greater" message shows on upper. Submit is not called |
| TC-14-04 | Auto | Negative grids and zero investment (if question 1 is adopted) | Messages on each. Submit is not called |
| TC-14-05 | Auto | Leave take profit and stop loss empty and submit | Submit is called with them as `null` or missing, never `NaN` |
| TC-14-06 | Auto | Valid create submit | Submit is called with exact numeric values and grid mode ARITHMETIC, checked against a literal |
| TC-14-07 | Auto | Change the trigger price (create) | The trigger-price callback fires with the new number (in place of the direct Redux dispatch in the story) |
| TC-14-08 | Auto, Negative | Remove the cross-field rule temporarily (STD-11) | TC-14-03 fails. Revert |
| TC-14-09 | Auto | The forms' imports | No import of `components/form` |

### App flows (test environment; the seeded grid stays paused)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-14-10 | Manual | Create a grid with typed values | Saved with exactly the typed values (request body checked, compared with Step 0) |
| TC-14-11 | Manual | Update the seeded grid's number of grids | Saved. The detail page shows the new value (and the list refreshes, if question 3 is adopted) |
| TC-14-12 | Manual | Change the trigger price on create | The chart grid lines recolour as before |
| TC-14-13 | Manual | Pixel diff with STD-PRE-1 | Only intended differences, each explained |
| TC-14-14 | Manual | Set the created grid to paused, or delete it afterwards | No test grid is left running |
