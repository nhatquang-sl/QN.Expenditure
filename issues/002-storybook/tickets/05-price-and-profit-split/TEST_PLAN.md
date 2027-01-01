# Test plan: ticket 05, current price and total profit split

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: all. Skill review: yes.

## Current behaviour

- `CurrentPrice({ symbol })` renders `selectPrice(symbol)`, which is `state.spotPrice.prices[symbol] ?? 0`.
- `TotalProfit({ spotGrid })` renders `baseBalance × price + quoteBalance + profit − investment`, raw and unformatted.
- Prices are updated by Binance WebSockets in the spot grids page (`{symbol}@kline_{interval}`) and in each list row (`@kline_1h`).
- `selectPrice` builds a new selector on every render (not memoised).

## Open questions for the start of this ticket

1. **Formatting.** `TotalProfit` prints raw floating-point values (for example `12.499999999`). Keep this behaviour, or format it (for example two decimals)? Proposal: keep it in this ticket, because the split should not change behaviour, and record it for ticket 10.
2. **If ticket 03 moves the spot grid tabs here** (ticket 03, question 2): add the tab stories and the `TabSummary` callback to this plan.

## Step 0

- STD-PRE-1: the spot grids list (a row with live price and total profit) and the grid detail page, against the test environment's paused grid. The live price comes from Binance's public stream.

## Test cases

### Display components (the seam)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-05-01 | Auto | Current price stories: Typical price, Very small (`0.00001234`), Very large (`123456789.5`), Missing (shows `0`) | Each renders its value exactly as before |
| TC-05-02 | Auto | Total profit stories: Positive, Negative, Zero, Missing price (price `0`) | The value matches the formula with independent worked examples, not recomputed in the test. For example, base `0.01` at price `95000`, quote `100`, profit `12.5` and investment `1000` gives `62.5` |
| TC-05-03 | Auto | Both display components' imports | No `react-redux` and no `store` import |

### Containers and app behaviour

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-05-04 | Manual | Spot grids list in the test environment | Current price and total profit update live as Binance messages arrive, as before |
| TC-05-05 | Manual | Grid detail page | Current price updates live. The status tab's total profit matches the list |
| TC-05-06 | Manual | Pixel diff with STD-PRE-1, with live values masked | Layout unchanged |
| TC-05-07 | Auto | Search callers | Existing callers import the containers, with no change to their usage |
