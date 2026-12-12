# Auto Strategy Pipeline v1

Implemented baseline evolutionary scaffolding in `internal/autostrategy`:
- initialize candidate population from baseline priorities
- evaluate via short simulations
- rank by score
- keep top half and clone loop hook

Evolution operators (implemented in `internal/autostrategy/mutate.go`):
- real mutation operators over `PlayerPriorities`: swap, move, pool-insert
  (usually always-true condition, sometimes count-in-deck/coin gated),
  remove (core Buy/Action/Treasure lists are never emptied), May deny-toggle,
  `SpendFavors` flip, and mode insert/change via a modes-by-card map
- uniform per-list crossover (`Crossover`) and deep cloning
  (`ClonePriorities`); `Mutate` applies 1-3 weighted mutators per call
- `EvolveWithConfig` driver (seeded, deterministic): mutated baseline
  clones, elites kept, offspring from crossover+mutation, fitness vs the
  baseline via `sim.Run`; the legacy `Evolve(seed, baseline, pop, gens)`
  signature is preserved and delegates with defaults

Next upgrades:
- kingdom-specific and cross-kingdom fitness
- result persistence and resumable runs
