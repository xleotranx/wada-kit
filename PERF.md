# Performance measurements

December 2026, Apple M4, macOS arm64, Go 1.27.4. Medians of five samples.
The baseline was 91a6f4b with the same benchmark fixtures. Notes used
alternating baseline and candidate binaries with a warmed 900 × 640 MyGo
tester. Frame times cover the Notes page without a native window or GPU.

```sh
GOWORK=off go test ./kernel -run '^$' -bench . -benchmem -benchtime=150ms -count=5
GOWORK=off go test ./examples/notes -run '^$' -bench NotesFrame -benchmem -benchtime=250ms -count=5
```

| Workload | Before | After | Decision |
| --- | ---: | ---: | --- |
| Inspect 8 plugins | 2.04 µs | 1.25 µs | Group registrations by install index in one pass |
| Inspect 128 plugins | 135.27 µs | 21.09 µs | Same change, unchanged allocation count |
| Emit to 1 listener | 60.41 ns | 52.16 ns | Store typed callbacks |
| Emit to 32 listeners | 1.748 µs | 1.447 µs | 32 allocations fell to zero |
| Subscribe and dispose 64 listeners | 9.68 µs | 5.51 µs | 27,600 bytes fell to 9,448 |
| Notes with 10 rows | 15.42 µs | 15.39 µs | Time within noise, 96 bytes fell to 16 |
| Notes with 1,000 rows | 552.46 µs | 30.00 µs | Virtualize above 12 rows, 749 allocations fell to 18 |

## Experiments

- The Inspector CPU profile highlighted map iteration. Each plugin previously
  scanned every registry. Sorting still happens per plugin.
- Boxing an event once reduced 32-listener dispatch to 1.465 µs but increased
  single-listener time to 64 ns. Replaced it with typed callbacks, which
  measured 50 ns and 1.428 µs before the disposal changes. Discarded an
  invalid run that omitted listener registration. Tests now count deliveries.
- With typed callbacks, the scope benchmark took 9.36 µs. Cloning only during
  active dispatch brought it to 6.89 µs. Searching from the most recent
  subscription brought it to 5.51 µs. Nested dispatch retains its snapshot.
- Always using a virtual list reduced the large frame to 30 µs but slowed
  10 rows from 15.17 to 22.28 µs. Kept direct rendering for short lists.
  Capturing the palette in the hybrid renderer cost 816 bytes per small
  frame, passing it to a helper cost 768, capturing two colors cost 128,
  and extracting the row helper took it to 64. Computing the row index
  without a captured closure brought it to 16.

Compare repeated samples on the same machine. Tests guard dispatch allocations
and delivery, registration ownership, and a budget of 100 text elements for
the 1,000-note viewport. No production telemetry is collected by these checks.
