# 08: Signal search bar and chart dialog hardening

**Spec:** `../../SPEC.md`, slice S8

**What to build:** The signal search bar and the signal chart dialog are reviewed with the installed skills, and the findings are fixed. The dialog's stories use the presentational chart from ticket 06 with fixed candles. Interaction tests cover searching and filtering, and the dialog opening and closing. The signals page behaves as before.

**Blocked by:** 03 (Baselines for current prop-driven components), 06 (Chart split and dead code removal)

**Status:** ready-for-agent

- [ ] Skill findings are fixed, or listed with a reason for leaving them
- [ ] Interaction tests: changing filters and submitting calls the search handler with the chosen values, and clearing resets them. The dialog opens with the chart and closes by button and by Escape
- [ ] Accessibility checks pass, including focus moving into the dialog and back on close
- [ ] Visual test differences against the baselines are only the intended ones, and the updated baselines are committed
- [ ] On the signals page, searching, filtering and opening a signal's chart work against the WebAPI
- [ ] Lint, build and story tests pass
