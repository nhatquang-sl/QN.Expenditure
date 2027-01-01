# Test plan: ticket 07, trade table hardening

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: all. Skill review: yes.

## Current behaviour

- `TableData` takes columns, data, loading, count, page, rows per page, and sort and paging callbacks.
- Sorting a new column fires `(col, 'asc')`. The active ascending column fires `(col, 'desc')`. The active descending column fires `('', 'desc')`, which clears the sort.
- Rows-per-page options are 10, 20, 50 and 100. A page change fires `(newPage, rowsPerPage)`, and a rows-per-page change fires `(0, size)`.
- Its only caller is the signals page.

**Known gaps (skill review candidates):**
- There is no loading indicator when stale data is shown.
- The `aria-label` falls back to "table-data", and there is no caption.
- Sortable headers need `aria-sort`.

## Step 0

- STD-PRE-1: the signals page table, sorted and unsorted, on page 1 and page 2.
- Confirm that ticket 03's table baselines pass (STD-PRE-2).

## Test cases

### Interaction tests (the seam)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-07-01 | Auto | Click a sortable, unsorted header | `onSortChange` is called with `(colId, 'asc')` |
| TC-07-02 | Auto | Click the active ascending header | Called with `(colId, 'desc')` |
| TC-07-03 | Auto | Click the active descending header | Called with `('', 'desc')` |
| TC-07-04 | Auto | Click a non-sortable header | Not called |
| TC-07-05 | Auto | Click "next page" | `onPageChange` is called with `(1, rowsPerPage)` |
| TC-07-06 | Auto | Change rows per page to 50 | `onPageChange` is called with `(0, 50)` |
| TC-07-07 | Auto, Negative | For TC-07-01 to TC-07-06, break each handler temporarily (STD-11) | Each matching test fails. Revert |

### Accessibility and skill findings

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-07-08 | Auto | Accessibility check on every table story | Passes with no opt-outs |
| TC-07-09 | Manual | Keyboard: Tab to a sortable header and press Enter | The sort changes. A focus ring is visible |
| TC-07-10 | Manual | Screen reader semantics (DevTools accessibility tree) | The table has a meaningful name (from a prop, not "table-data"). Sorted headers expose `aria-sort` |
| TC-07-11 | Auto | Story: Loading with stale data | A loading indicator is visible, if adopted from the skill review. Otherwise the reason is recorded |
| TC-07-12 | Manual | Skill findings list (STD-SK-1) | Each finding is fixed or left with a reason |

### Visual and app regression

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-07-13 | Auto | Visual tests against ticket 03's baselines | Only intended changes. Each changed baseline is explained |
| TC-07-14 | Manual | Signals page in the test environment: sort each sortable column through all three states, change pages, change rows per page | The requests carry the right `sortBy`, `sortOrder`, `pageNumber` and `pageSize` (DevTools Network), and rows update |
