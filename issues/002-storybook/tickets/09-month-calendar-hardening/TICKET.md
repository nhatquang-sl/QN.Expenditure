# 09: Month calendar hardening

**Spec:** `../../SPEC.md`, slice S9 (split: month calendar)

**What to build:** The candle analytics month calendar is reviewed with the installed skills, and the findings are fixed. Interaction tests cover moving between months and selecting a day. The candle analytics page behaves as before.

**Blocked by:** 03 (Snapshots of current prop-driven components)

**Status:** ready-for-agent

- [ ] Skill findings are fixed, or listed with a reason for leaving them
- [ ] Interaction tests: the previous and next controls change the visible month, and selecting a day calls its handler with that date
- [ ] The calendar can be used with the keyboard, and accessibility checks pass
- [ ] Chromatic differences against the ticket 03 baseline are only the intended ones, and are approved
- [ ] The candle analytics page works as before against live data
- [ ] Lint, build and story tests pass
