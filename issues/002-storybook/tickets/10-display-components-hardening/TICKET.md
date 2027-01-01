# 10: Display components hardening

**Spec:** `../../SPEC.md`, slice S9 (split: display components)

**What to build:** The display-only components (the trade history statistics card, the signal statistics panel, backdrop loading and the error page) are reviewed with the installed skills, and the findings are fixed. They get no interaction tests. Rendering, accessibility and local visual tests guard them.

**Blocked by:** 03 (Baselines for current prop-driven components)

**Status:** ready-for-agent

- [ ] Skill findings are fixed, or listed with a reason for leaving them
- [ ] Accessibility checks pass with no opt-outs, covering contrast, headings, and labels for figures and loading states
- [ ] Visual test differences against the baselines are only the intended ones, and the updated baselines are committed
- [ ] Trade history and signals pages show statistics as before, and loading and error states still appear where expected
- [ ] Lint, build and story tests pass
