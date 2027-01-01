# Test plan: ticket 06, chart split

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: all. Skill review: yes.

## Current behaviour (the split must preserve it)

- `Chart({ pair, interval, gridLines?, startTime?, endTime? })` fetches candles from `https://api.binance.com/api/v3/klines`.
- It draws two synced lightweight-charts panels:
  - the main panel: candles, volume, Bollinger bands (upper, SMA20, lower) and grid lines;
  - the RSI panel.
- The visible range and crosshair are synced both ways. Times are shifted to local time.
- A Binance WebSocket (`{pair}@kline_{interval}`, lowercased) opens only when there is no time range. It is reopened when the pair or interval changes, and closed on unmount.
- A failed fetch only logs to the console. The chart stays blank, with no loading or error state.
- Callers:
  - `features/bnb/spot-grids/chart.tsx`, live, with grid lines from Redux;
  - `signal-chart-dialog.tsx`, with a time range and no WebSocket.

## Open questions for the start of this ticket

1. **Loading and error states.** The presentational chart will take candles as props, so the hook can now report loading and errors. Add a visible loading or error state in the callers, or keep today's blank-on-failure behaviour? Proposal: keep the behaviour in this ticket and expose `isLoading` and `error` from the hook for ticket 08 to use.

## Step 0

- STD-PRE-1:
  - the spot grid detail page chart (with grid lines);
  - the signal chart dialog, for a seeded signal.
- Record:
  - the number of WebSocket connections opened and closed when switching pair and interval on the spot grids page (DevTools Network, WS filter);
  - that no socket opens for the signal dialog.

## Test cases

### Presentational chart (the seam)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-06-01 | Auto | Stories with fixed candle fixtures: Normal series, With grid lines (green below the trigger price, red above), Live candle update (an args change appends or updates the last candle), Empty series | Each renders both panels with no console errors. Empty shows empty panels without throwing |
| TC-06-02 | Auto | Visual tests on those stories, run three times | Identical every run. No live data reaches the stories |
| TC-06-03 | Auto | Network during the stories | No requests to `api.binance.com` and no WebSocket |
| TC-06-04 | Auto | Interaction: zoom or scroll the main panel | The RSI panel's visible range follows (read the chart's visible logical range from the story) |
| TC-06-05 | Auto, Negative | Remove the range sync temporarily (STD-11) | TC-06-04 fails. Revert |
| TC-06-06 | Auto | The presentational chart's imports | No `fetch`, no `WebSocket`, no `react-redux` and no `store` |

### Candle data hook

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-06-07 | Manual | Spot grids page: change the pair, then the interval, then leave the page | One socket per pair and interval. The old socket closes on each change, and none remain after leaving (DevTools WS list). Same counts as in Step 0 |
| TC-06-08 | Manual | Signal chart dialog | Candles load for the time range (detected time minus 400 intervals, to entry hit or creation), and no WebSocket opens |
| TC-06-09 | Manual | Live updates on the spot grids page | The last candle and price label update as messages arrive |

### Dead code and regression

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-06-10 | Manual | Pixel diff with STD-PRE-1 for the chart area, with the live candle masked | Candles, volume, Bollinger bands, RSI and grid lines render the same |
| TC-06-11 | Auto | Search for imports of the removed chart helper copies | None (already removed in ticket 01, so confirm nothing came back) |
