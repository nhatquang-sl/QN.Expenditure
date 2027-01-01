# 05: Current price and total profit split

**Spec:** `../../SPEC.md`, slice S5

**What to build:** The spot grid current price and total profit displays become components that take their values as props, plus thin containers that keep reading the live price from the store. A developer can see positive, negative, zero and missing values in Storybook. On spot grid pages, prices and profits update live as before.

**Blocked by:** 02 (Storybook tracer bullet on the statistics card)

**Status:** ready-for-agent

- [ ] Neither display component imports the app store or the Redux library
- [ ] Stories cover positive, negative, zero and missing values, and very large or very small prices
- [ ] Existing callers use the containers unchanged
- [ ] On the spot grid list and detail pages, current price and total profit still update live
- [ ] Lint, build and story tests pass. Visual tests pass locally, and baselines for the new stories are committed
