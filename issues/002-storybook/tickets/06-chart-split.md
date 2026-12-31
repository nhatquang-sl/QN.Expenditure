# 06: Chart split and dead code removal

**Spec:** `../SPEC.md`, slice S6

**What to build:** The candlestick chart becomes a presentational component that takes candles, grid lines and an optional live candle as props. A candle data hook takes over loading candles for a pair, interval and optional time range, and keeping the live candle updated from the Binance feed. The spot grid chart and the signal chart dialog use the hook and pass the data in. A developer can view the chart in Storybook with fixed candles, so Chromatic snapshots stay stable. The unused duplicate chart helpers in the spot grid feature are deleted. The number-formatting helpers that spot grid screens still use stay.

**Blocked by:** 02 (Storybook tracer bullet on the statistics card)

**Status:** ready-for-agent

- [ ] The presentational chart makes no network or WebSocket calls
- [ ] The hook owns loading candles and the live feed, and closes the WebSocket on unmount and when the pair or interval changes
- [ ] Stories cover a normal series, a series with grid lines, a live candle update and an empty series, all with fixed sample candles
- [ ] The spot grid chart and the signal chart dialog show candles and live updates as before, including time-ranged charts in the signal dialog
- [ ] The unused chart helper copies are gone, and the number-formatting helpers still work where they are used
- [ ] Lint, build and story tests pass. Chromatic baselines are accepted for the new stories
