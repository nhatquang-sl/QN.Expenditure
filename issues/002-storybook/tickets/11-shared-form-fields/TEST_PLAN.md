# Test plan: ticket 11, shared form fields (expand)

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: all. Skill review: yes (composition patterns especially).

## What the fields must cover

From the survey of the old builder and its consumers:

| Field | Needed by | Must handle |
| --- | --- | --- |
| Text | Exchange setting (API key, secret, passphrase) | Trimmed strings. Empty treated as missing. Password-style masking for secrets |
| Number | Spot grids (prices, grids, investment, take profit, stop loss) | Empty gives `null`, not `NaN`. Parsed to a number. Optional fields allow empty |
| Select | Exchange name, sync symbol, (later) grid mode | Options with value and label. Numeric option values stay numbers where the schema expects them |
| Date-time | Sync start | A `Dayjs` value. Clearing handled. Fixed-width layout option |

All fields show the label, help text and validation message in one consistent way. The old builder joined the Zod message with server `UnprocessableEntity` errors, so the new fields must accept a server error message too.

## Open questions for the start of this ticket

1. **Server errors.** Pass server field errors through react-hook-form's `setError` (recommended), or as a separate prop? Proposal: `setError`, so a field only reads its error from one place.
2. **Computed values.** Spot grid forms show a live summary computed from other fields. Proposal: no "computed field" component. Forms use react-hook-form's `watch` or `useWatch` directly (tested in ticket 14).

## Step 0

- STD-PRE-1: the four existing forms as they look now (create exchange setting, create sync setting, create spot grid, update spot grid), including one with validation errors shown.
- This ticket must not change them, so they are the regression reference.

## Test cases

Each field is tested inside a small story form with a Zod schema (the seam). Submitted values are recorded with `fn()`.

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-11-01 | Auto | Stories for each field: Empty, Filled, Disabled, Error, With help text | Each renders its state |
| TC-11-02 | Auto | Text: submit empty with a required schema | The field shows the Zod message, and submit is not called |
| TC-11-03 | Auto | Text: type `"  abc  "` and submit | Submit is called with `"abc"` (when the schema trims) |
| TC-11-04 | Auto | Number: type `12.5` and submit | Submit is called with the number `12.5`, not the string |
| TC-11-05 | Auto | Number: leave an optional field empty | Submit is called with `null` (or `undefined`, as the schema defines), never `NaN` |
| TC-11-06 | Auto | Number: type `abc` | A validation message shows. Submit is not called |
| TC-11-07 | Auto | Select: choose an option | Submit is called with that option's value, keeping its type |
| TC-11-08 | Auto | Date-time: pick a date and time | Submit is called with a `Dayjs` equal to the picked moment, checked against a literal |
| TC-11-09 | Auto | Server error: call `setError` on a field (question 1) | The message shows on that field |
| TC-11-10 | Auto | Accessibility: every field has a label linked to its input. An error is linked with `aria-describedby` and marked `aria-invalid` | The axe check passes. Confirmed in the accessibility tree |
| TC-11-11 | Auto, Negative | Break the number parsing temporarily (return the raw string) (STD-11) | TC-11-04 fails. Revert |
| TC-11-12 | Auto | The old builder and its five importers are unchanged | `git diff` shows no changes to `components/form` or its consumers |
| TC-11-13 | Manual | The four existing forms | Identical to STD-PRE-1 (pixel diff) |
