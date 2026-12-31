# Test plan: ticket 01, runtime upgrade

**Ticket:** `TICKET.md`
**Branch:** `feature/storybook-01-runtime-upgrade`

## Purpose

Ticket 01 moves the frontend to Node 24, TypeScript 5.9 and typescript-eslint v8. To get lint passing, it also deletes dead chart files and makes small fixes that should not change behaviour. This plan checks by hand that the app still behaves as before.

## Already verified by the agent

| Check | Result |
| --- | --- |
| `npm run lint`, zero warnings | Pass |
| `npm run build` (tsc + vite) | Pass |
| Frontend Docker image builds on Node 24 | Pass. The endpoint placeholder is still in the bundle for the entrypoint swap |
| No environment variable dump in the console | Pass on the login page |
| Pages load against the WebAPI | Not checked. The WebAPI was not running |

## Setup

1. Start the WebAPI.
2. In `src/WebUI.React`, run `nvm use && npm run dev`.
3. Open the app and log in.

## Higher risk: rewritten code

| # | Area | What changed | Steps | Expected | Result |
| --- | --- | --- | --- | --- | --- |
| 1 | Sidebar | The menu list became a component | Open each sidebar menu item. Open and close the sidebar. | Every item shows and goes to the right page | [ ] |
| 2 | Table sorting (signals, trade history) | Sort logic changed from a ternary to `if`/`else` | Click a sortable column header three times | Ascending, then descending, then back to unsorted | [ ] |
| 3 | Sync settings (BNB, sync settings) | The columns definition moved files | View the table. Add a sync setting, change one's date, press sync. | Symbol, last sync time (as a date picker) and actions show. Add, update and sync work | [ ] |
| 4 | Spot grid update | A stray line was deleted | Open an existing grid, change a value, save | The summary updates while typing, and the save succeeds | [ ] |
| 5 | Charts (spot grid detail, signal chart dialog) | Binance rows got a proper type. Bollinger gain and loss logic changed to `if`/`else` | Open a chart, then zoom or scroll one panel | Candles, volume and Bollinger bands render. The live candle updates. The panels stay in sync | [ ] |

## Lower risk: error handling

`catch (err: any)` changed to `catch (err)`. Behaviour should be identical.

| # | Scenario | Steps | Expected | Result |
| --- | --- | --- | --- | --- |
| 6 | Login failure | Log in with a wrong password | An error snackbar shows | [ ] |
| 7 | Register conflict | Register with an email that already exists | An error snackbar shows | [ ] |
| 8 | Duplicate sync setting | Add a sync setting for a symbol that already exists | An error snackbar shows | [ ] |
| 9 | Password rule (regex escape removed) | Register with no special character, then with `[` or `!` | Rejected without one, accepted with one | [ ] |

## Should be untouched

| # | Page | Expected | Result |
| --- | --- | --- | --- |
| 10 | Login history | The list loads | [ ] |
| 11 | Trade history, settings, candle analytics | The pages load as before | [ ] |
| 12 | Browser console after login | No environment variable object on load | [ ] |

## Optional

| # | Check | Expected | Result |
| --- | --- | --- | --- |
| 13 | Run the Node 24 image with the docker-compose setup | The app loads over HTTPS and calls the configured WebAPI address | [ ] |

## Sign-off

If the sidebar, table sorting and sync settings (rows 1 to 3) pass, the remaining changes are very low risk. Record any failure with its row number, steps and what happened, in `TEST_RESULTS.md` in this folder.
