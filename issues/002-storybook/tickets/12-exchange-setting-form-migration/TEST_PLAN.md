# Test plan: ticket 12, exchange setting form migration

**Status:** Draft. Review and update at the start of the ticket.
**Ticket:** `TICKET.md`
**Standards:** `../../TEST_STANDARDS.md`. Standard checks: all. Skill review: yes.

## Current behaviour (must be preserved)

- **Fields:** Exchange Name (select: Binance, KuCoin, Coinbase, Kraken, Bybit), Api Key, Secret, Passphrase.
- **Rules:**
  - Exchange name is required, with a custom message.
  - Api key and secret are trimmed, 1 to 500 characters.
  - Passphrase is optional, up to 500 characters. An empty value is treated as missing.
  - A passphrase is **required for KuCoin** (cross-field rule).
- **Submit:** `useUpsertExchangeSetting` calls `exchangeSettingsClient.upsertSetting` and refreshes `['exchangeSettings']`.
- **Feedback:** no snackbar and no navigation after saving. Errors show in an alert above the form. The form resets after a successful save.
- **Routes:**
  - Create is the index route. It duplicates the form code, without defaults.
  - Update is `:exchangeName` (parsed as a number). It shows a loading backdrop, then finds the setting in the list.
  - Delete is in the list item. It refreshes and navigates back to the list.

## Open questions for the start of this ticket

1. **Success feedback.** There is none today. Add a success snackbar? Proposal: keep the current behaviour and record it as a finding.
2. **Reset after save on update.** Resetting an update form to empty after saving looks like a bug. Proposal: keep the saved values on update, and reset only on create. Tested below if adopted.

## Step 0

- STD-PRE-1:
  - create form empty;
  - create form with validation errors (empty submit, KuCoin without a passphrase);
  - the update form for the seeded KuCoin setting;
  - the list.
- Record the request body of a save (DevTools Network) for the same input, to compare with after the migration.

## Test cases

### Form stories (the seam)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-12-01 | Auto | Stories: Create (empty), Update (pre-filled with fixed data), Submitting, Server error | Each renders |
| TC-12-02 | Auto | Submit empty | Messages on exchange name, api key and secret. Submit is not called |
| TC-12-03 | Auto | KuCoin without a passphrase | The passphrase shows the "required for KuCoin" message |
| TC-12-04 | Auto | Binance without a passphrase | Valid. Submit is called with no passphrase |
| TC-12-05 | Auto | Api key with surrounding spaces | Submitted trimmed |
| TC-12-06 | Auto | 501-character secret | The maximum-length message shows |
| TC-12-07 | Auto | Valid submit | Submit is called with exactly `{ exchangeName, apiKey, secret, passphrase? }`, checked against a literal |
| TC-12-08 | Auto, Negative | Remove the KuCoin rule temporarily (STD-11) | TC-12-03 fails. Revert |
| TC-12-09 | Auto | The form's imports | No import of `components/form` |

### App flows (test environment)

| ID | Type | Steps | Expected |
| --- | --- | --- | --- |
| TC-12-10 | Manual | Create a Binance setting | Saved (visible in the list). The request body matches Step 0's shape |
| TC-12-11 | Manual | Update the seeded KuCoin setting | Saved. Values after saving as decided in question 2 |
| TC-12-12 | Manual | Server-side validation error (force one, for example an over-long value sent past the client) | The message shows on the field or in the alert |
| TC-12-13 | Manual | Delete a setting | Removed from the list. Navigates to the settings list |
| TC-12-14 | Manual | Pixel diff with STD-PRE-1 | Only intended differences, each explained |
