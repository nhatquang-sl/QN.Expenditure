# Test plan: ticket 13, sync setting form migration

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: all. Skill review: yes.

## Current behaviour (must be preserved)

- **Fields:**
  - Symbol: select of XAUT, KCS, BTC, ETH, BNB and LTC against USDT.
  - Start Sync: date-time, defaulting to now minus 6 months, or the existing value on update.
- **Rules:** symbol trimmed, 1 to 50 characters. Start sync must be a `Dayjs`.
- **Submit:** sends `startSync` in milliseconds through `useUpsertSyncSetting`, which calls `syncSettingsClient.upsertSetting` and refreshes `['syncSettings']`. No snackbar and no navigation.
- **Update and delete:**
  - Update uses the `:symbol` route and the settings list.
  - Delete is in the list item. It refreshes and navigates to the list.
- **Sync trade history** (`useSyncTradeHistoryBySymbol`):
  - calls `tradeClient.syncTradeHistoryBySymbol(symbol)`;
  - on success, shows the snackbar "Successfully synced N trades." and refreshes `['sync-settings']`;
  - on failure, shows a snackbar with the error.
- **Known bug:** the sync refreshes `['sync-settings']`, but the list uses `['syncSettings']`, so the list does not refresh after a sync.

## Open questions for the start of this ticket

1. **Fix the refresh-key bug here?** It sits right next to this form. Proposal: yes, as a one-line fix tested below, recorded in the results.
2. **The default start date depends on "now".** Stories must fix the clock (same approach as ticket 03, question 4).

## Step 0

- STD-PRE-1: create form (default date), update form for BTC-USDT, the list, and the sync success snackbar.
- Record a save request body.
- Note that the sync needs real KuCoin keys to succeed. The test environment has fake keys, so the failure path is what gets tested there.

## Test cases

### Form stories (the seam)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-13-01 | Auto | Stories: Create (fixed clock), Update (pre-filled), Server error | Each renders. The create default date is exactly 6 months before the fixed clock |
| TC-13-02 | Auto | Submit without a symbol | The symbol message shows. Submit is not called |
| TC-13-03 | Auto | Choose BTC-USDT, pick a date, submit | Submit is called with `{ symbol: 'BTC-USDT', startSync: <literal milliseconds for the picked date> }` |
| TC-13-04 | Auto | Clear the date and submit | The date message shows |
| TC-13-05 | Auto, Negative | Send the `Dayjs` object instead of milliseconds temporarily (STD-11) | TC-13-03 fails. Revert |
| TC-13-06 | Auto | The form's imports | No import of `components/form` |

### App flows (test environment)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-13-07 | Manual | Create ETH-USDT with a start date | Saved, and the list shows it with that date. The request body matches Step 0's shape |
| TC-13-08 | Manual | Update BTC-USDT's start date | Saved. The list shows the new date |
| TC-13-09 | Manual | Delete a setting | Removed. Navigates to the list |
| TC-13-10 | Manual | Sync trade history with the fake keys | The error snackbar shows the failure message. The page stays usable |
| TC-13-11 | Manual | After a successful sync (simulated by checking the refreshed query in DevTools, or with real keys by the maintainer) | With question 1 adopted, the list refreshes, confirmed by a new list request after the sync |
| TC-13-12 | Manual | Pixel diff with STD-PRE-1 | Only intended differences, each explained |
