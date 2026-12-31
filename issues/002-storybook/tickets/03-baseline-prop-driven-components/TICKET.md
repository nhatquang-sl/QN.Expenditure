# 03: Snapshots of current prop-driven components

**Spec:** `../../SPEC.md`, slice S3

**What to build:** Every component that already works from props alone gets stories showing its current behaviour. Those stories become the Chromatic baselines that later refactors are reviewed against. The components are the trade table, backdrop loading, the error page, the signal statistics panel, the signal search bar, the month calendar and the spot grid status and summary tabs. No component code changes in this ticket, apart from the smallest change a component genuinely needs before it can render in Storybook.

**Maintainer action:** review and approve the new baselines in Chromatic.

**Blocked by:** 02 (Storybook tracer bullet on the statistics card)

**Status:** ready-for-agent

- [ ] Each listed component has stories for its relevant states: default, loading, empty and error where applicable, plus edge values such as long symbols, large numbers and negative values
- [ ] Sample data is typed from the generated API types
- [ ] No story imports the app store or makes a network call
- [ ] All stories pass the story tests. Any accessibility opt-out has a written reason and is listed for ticket 07, 09 or 10 to fix
- [ ] Chromatic baselines for all listed components are approved on `main`
