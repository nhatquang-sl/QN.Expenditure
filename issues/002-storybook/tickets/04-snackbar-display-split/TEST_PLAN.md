# Test plan: ticket 04, snackbar display split

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: all. Skill review: yes (STD-SK-1, STD-SK-2).

## Current behaviour (the split must preserve it)

- `showSnackbar(message, severity='info', vertical='top', horizontal='right')` queues a message.
- `ConsecutiveSnackBars` opens the first message, auto-hides after 4 seconds, and ignores clickaway.
- The close button (aria-label "close") and the Alert's close both close it. A newer message closes the current one and opens next.
- It is rendered in `features/layout/main.tsx` and `features/auth/login/index.tsx`.
- **Known bug:** `openSnackbar` clears the whole queue, so messages queued after the first are dropped. It also logs to the console on every render.

## Open questions for the start of this ticket

1. **Fix the dropped-messages bug here, or only split?** Proposal: split only, and record the bug as a separate ticket. Fixing it changes behaviour, which this ticket says should stay the same.
2. **Remove the per-render `console.log` while splitting?** Proposal: yes. It is debug output, not behaviour.

## Step 0

- STD-PRE-1:
  - a success, an error and an info snackbar in the app, triggered from the test environment (for example, add a duplicate BNB sync setting for the error);
  - the login page error snackbar (wrong password).

## Test cases

### Display component (the seam)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-04-01 | Auto | Stories: Success, Info, Warning, Error, Long message, Closed, each placement (top-right, top-left) | Each severity shows the right Alert colour and icon. A long message wraps inside the snackbar. Closed renders nothing visible |
| TC-04-02 | Auto | Interaction: click the close button | The `onClose` callback fires once (recorded with `fn()`) |
| TC-04-03 | Auto | Interaction: the Alert's own close action | `onClose` fires |
| TC-04-04 | Auto, Negative | Disconnect `onClose` from the close button temporarily (STD-11) | TC-04-02 fails. Revert |
| TC-04-05 | Auto | The display component's imports | No `react-redux` and no `store` import |

### Container and app behaviour (manual, test environment)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-04-06 | Manual | Add a duplicate BNB sync setting | Error snackbar "… already exists." at the same position as before, and it closes after about 4 seconds |
| TC-04-07 | Manual | Log in with a wrong password | Error snackbar on the login page, top-left |
| TC-04-08 | Manual | Dismiss with the close button | It closes immediately |
| TC-04-09 | Manual | Click elsewhere while it is open | It stays open (clickaway ignored) |
| TC-04-10 | Manual | Trigger two messages quickly | Same as before: the second replaces the first (the dropped-queue bug stays unless question 1 says otherwise) |
| TC-04-11 | Manual | Pixel diff of each STD-PRE-1 snackbar screenshot | No difference |
