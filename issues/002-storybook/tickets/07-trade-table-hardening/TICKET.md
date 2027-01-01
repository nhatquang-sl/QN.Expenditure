# 07: Trade table hardening

**Spec:** `../../SPEC.md`, slice S7

**What to build:** The shared trade table is reviewed with the installed skills (React best practices, composition patterns, web interface guidelines), and the findings are fixed. Where a skill conflicts with the repo conventions, the repo conventions win. Interaction tests confirm that paging and sorting call their handlers with the right values. List pages that use the table (trade history, signals) behave as before.

**Blocked by:** 03 (Baselines for current prop-driven components)

**Status:** ready-for-agent

- [ ] Skill findings are fixed, or listed with a reason for leaving them
- [ ] Interaction tests: moving to the next page and changing the page size call the paging handler with the new values. Clicking a sortable header calls the sort handler and toggles the direction
- [ ] Accessibility checks pass with no opt-outs
- [ ] Visual test differences against the ticket 03 baselines are only the intended ones, and the updated baselines are committed
- [ ] Trade history and signals pages page and sort correctly against the WebAPI
- [ ] Lint, build and story tests pass
