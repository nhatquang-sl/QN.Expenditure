# Test plan: ticket 08, signal search bar and chart dialog hardening

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: all. Skill review: yes.

## Current behaviour

**`SignalSearchBar({ onSearch })`:**
- From defaults to the start of last month, and To to the end of today.
- Interval and signal type default to "All" (`''`).
- The Search button calls `onSearch({ from, to, interval, signalType })` with ISO dates.
- Nothing fires on change. There is no "from before to" check, and no form element, so Enter does not submit.
- There is **no clear or reset control**, although the ticket's criterion mentions one.

**`SignalChartDialog({ signal, interval, onClose, onIntervalChange })`:**
- Always open. Escape and a backdrop click call `onClose`.
- The title is "symbol · detected time". An interval select (1m to 1d) calls `onIntervalChange`.
- It renders the chart for a time range, with no WebSocket.
- Gaps: the close button has no aria-label, the select has no label, and the dialog is not labelled by its title.

## Open questions for the start of this ticket

1. **Clear control.** The ticket asks that clearing resets the filters, but no clear control exists. Add one, or drop that criterion? Proposal: drop it unless the skill review recommends one.
2. **Enter to submit.** Wrap the bar in a `form` so Enter submits? Proposal: yes. It is an interface guideline fix, and it is tested below.
3. **From after To.** Should the bar block or correct a from date after the to date? Proposal: disable Search and show a message, tested below if adopted.

## Step 0

- STD-PRE-1:
  - the signals page search bar with defaults, and with filters applied;
  - the chart dialog open for a seeded signal.
- Stories must use a fixed clock (see ticket 03, question 4).

## Test cases

### Search bar (the seam)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-08-01 | Auto | Click Search with the defaults (fixed clock) | `onSearch` is called once with the start of last month, the end of today, and `''` for interval and type, as ISO strings |
| TC-08-02 | Auto | Choose interval `5m` and type Long, then Search | Called with `interval: '5m'` and `signalType` as Long |
| TC-08-03 | Auto | Change a filter without clicking Search | `onSearch` is not called |
| TC-08-04 | Auto | Press Enter in a field (if question 2 is adopted) | `onSearch` is called |
| TC-08-05 | Auto | Set From after To (if question 3 is adopted) | Search is disabled, or a message shows. `onSearch` is not called |
| TC-08-06 | Auto | Accessibility: each select has a programmatic label | The axe check passes. Selects are labelled in the accessibility tree |

### Chart dialog (the seam; uses the presentational chart from ticket 06 with fixed candles)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-08-07 | Auto | Story renders the dialog | The title shows "symbol · date" in the 24-hour format, and both chart panels render from fixtures |
| TC-08-08 | Auto | Press Escape | `onClose` is called |
| TC-08-09 | Auto | Click the close button, found by its accessible name (for example "Close") | `onClose` is called. This also proves the button has a name |
| TC-08-10 | Auto | Change the interval to `1h` | `onIntervalChange('1h')` is called |
| TC-08-11 | Auto | Focus: when the dialog opens, focus moves inside it. The dialog's accessible name comes from its title | Confirmed in the story |
| TC-08-12 | Auto, Negative | Break `onClose` and `onIntervalChange` in turn (STD-11) | The matching tests fail. Revert |

### App regression

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-08-13 | Manual | Signals page in the test environment: search with filters, open a signal, change the interval, close the dialog with Escape, the button and the backdrop | The requests carry the chosen filters. The chart reloads for a new interval. Focus returns to the clicked date after closing |
| TC-08-14 | Auto | Visual tests against the ticket 03 and 06 baselines | Only intended changes, each explained |
