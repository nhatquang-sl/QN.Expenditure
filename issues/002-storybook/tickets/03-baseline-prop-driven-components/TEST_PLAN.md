# Test plan: ticket 03, baselines for current prop-driven components

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: all. Skill review: not applicable (no refactoring).

## Open questions for the start of this ticket

1. **`SignalStatisticsPanel` is not prop-driven.** It calls `useGetSignalStatistics` (React Query) itself. Proposal: as the "smallest change needed to render in Storybook", split it into a view that takes the statistics as a prop and a thin container that keeps the hook. Signals page callers keep using the container.
2. **The spot grid tabs are not prop-driven.** `TabSummary` dispatches `setGridDetails` to Redux, and `TabStatus` renders `TotalProfit`, which reads the price from Redux. Proposal: move the tabs out of this ticket to after ticket 05 (the price and profit split), and give `TabSummary` an `onGridDetailsChange` callback in place of the dispatch.
3. **`ErrorPage` and `NotFound` are identical, and `ErrorPage` is unused.** Proposal: story `NotFound` only, and record `ErrorPage` as dead code for removal in ticket 10.
4. **`SignalSearchBar` defaults its dates from the current time,** so its screenshots would change daily. Stories must fix the clock, or pass initial dates if the component is given that option. Decide which here.

## Step 0

- STD-PRE-1 screenshots:
  - signals page (table, statistics panel, search bar);
  - candle analytics page (month calendar);
  - a page with a loading backdrop mid-load;
  - the not-found page (`/does-not-exist`).

## Test cases

### Trade table (`components/table`)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-03-01 | Auto | Stories: Default (a few rows), Sortable columns with an active sort, Empty (`data: []`), Loading (`isLoading`, no data), Many rows with pagination | Each renders. Empty shows "No data available.", and Loading shows "Loading..." |
| TC-03-02 | Manual | Loading with stale data (`isLoading` plus existing rows) | Shows the rows with no loading indicator. This is current behaviour and recorded as a finding for ticket 07 |
| TC-03-03 | Auto | Long cell content and many columns | No layout break. The baseline records current wrapping |

### Backdrop loading

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-03-04 | Auto | Stories: Loading (`loading: true`) inside a sized container, Hidden (`loading: false`) | Spinner is centred over the container. Hidden renders nothing visible |

### Not found / error page

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-03-05 | Auto | Stories for a route error response (404 with `statusText` and `data.message`) and a thrown error. A decorator supplies the route error, because the component calls `useRouteError` | Shows "Oops!", the fixed message and the status text or message. No console errors other than the component's own `console.error` |

### Signal statistics panel (after the split in question 1)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-03-06 | Auto | View stories: Loading (6 skeletons), Typical values, Zero or negative averages (shows the dash placeholder), Positive profit ("+x.xx%"), No data (renders nothing) | Each matches its description |
| TC-03-07 | Manual | Signals page after the split | The panel looks the same as STD-PRE-1 (pixel diff) and still filters by interval and signal type |

### Signal search bar

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-03-08 | Auto | Stories: Default (fixed clock), Interval and type selected | Renders with "All" defaults, and the dates come from the fixed clock. Three visual runs match |

### Month calendar

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-03-09 | Auto | Stories: Mixed up and down month, All up, All down, Flat and empty cells, A month starting on Sunday (Monday-first layout) | Colours follow the 10-step scales. Text is white from level 5. Flat or empty cells are white |

## Checks specific to this ticket

| ID | Check | Expected |
| --- | --- | --- |
| TC-03-10 | Component code is unchanged, apart from the agreed smallest changes | `git diff` on component files shows only the question 1 split (and anything else agreed) |
| TC-03-11 | Accessibility opt-outs | Any story needing one has a reason and is listed in the results for ticket 07, 08, 09 or 10 to fix |
| TC-03-12 | Baseline review (STD-05) | All new baselines are opened and checked for correct rendering before committing |
