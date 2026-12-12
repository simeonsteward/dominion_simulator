# Game logging (`RunGameWithLog`)

Opt-in per-turn state snapshots from `RunGame`, for evaluator
calibration and replay analysis. The contract is strict: **with
logging disabled (plain `RunGame`, or `RunGameWithLog` with a nil emit
func) the game is bit-identical** — same seed, same strategies, same
result, and not a single extra RNG draw anywhere.

Files: `internal/core/gamelog.go` (schema + snapshot builder),
`internal/core/game.go` (`RunGameWithLog` / shared `runGame`),
`internal/core/player.go` (the `Turn` emit point),
`internal/core/gamelog_test.go` (determinism/deep-copy tests).

## API

```go
type TurnSnapshot struct { /* schema below */ }
type SnapshotFunc func(TurnSnapshot)

func RunGame(seed int64, p1First bool, p1p, p2p *PlayerPriorities) (GameResult, error)
func RunGameWithLog(seed int64, p1First bool, p1p, p2p *PlayerPriorities, emit SnapshotFunc) (GameResult, error)
```

`RunGame` is unchanged in signature and behaviour; it is exactly
`runGame(..., nil)`. `RunGameWithLog` runs the identical game and,
when `emit != nil`, calls it synchronously (on the game goroutine) at
the emit points below. The callback receives a deep copy: retaining
or mutating a snapshot's maps is safe and cannot affect the running
game or any other snapshot. The callback must not panic (a panic
propagates and aborts the game) and should be cheap.

## Emit points

In order, per game:

1. **`game_start` × 2** — p1 first, then p2, regardless of `p1First`.
   Emitted inside `runGame` after starting decks are built
   (`setupStartingDecks`, incl. Heirloom/Shelter/Inherited setup) and
   after the Baker Coffer / Importer Favor setup bonuses, before the
   first `Turn`. `TurnNumber` is 0 for both. These rows are useful
   calibration anchors: identical-ish starting decks, differences
   come only from bonuses/hooks of setup.
2. **`turn_start` × 1 per `Turn` taken** — emitted in `Player.Turn`
   after *all* turn-start steps and immediately before `ActionPhase`:
   `NextTurnCards` draw, `NextTurnActions/Buys/Coins`, Villagers
   conversion to Actions, Duration effects, landscape turn-start
   effects, trait turn-start-hand effects, and Reserve
   `CallReserve("turn_start")`. So `Actions`/`Buys`/`Coins`/`HandSize`
   describe the exact state the player faces when making action
   decisions. Because extra turns and Fleet turns run ordinary
   `Turn` calls, they snapshot naturally. Turns dropped via
   `SkipNextTurn` never call `Turn`, so they emit nothing and the
   skipped player's per-player `TurnNumber` sequence stays
   consecutive (1, 2, 3, …) with no gaps.

There is no game-end snapshot and no mid-turn (buy/night/cleanup)
snapshot in this wave.

## Schema

| Field | Type | Meaning |
|---|---|---|
| `PlayerIndex` | int | 0 = p1, 1 = p2 (the taker of this turn; for `game_start`, the snapshot's own player). Set from the unexported `snapshotIndex` wired in `runGame` — `Turn` itself does not know p1 vs p2. |
| `TurnNumber` | int | Taker's turn number at snapshot: 0 at `game_start`, ≥ 1 at `turn_start` (incremented at `Turn` entry). |
| `Phase` | string | `"game_start"` or `"turn_start"` (the only phases this wave). |
| `Cards` | map[string]int | Deep copy of the taker's owned totals (`Player.Cards`), copied verbatim — including any 0 (or negative, if callers produced them) entries and any unregistered fixture IDs. No `MustCard`/`VP()` lookup happens during snapshotting, so unknown IDs cannot panic it; filter to positive counts when analysing (as `internal/eval` does). |
| `HandSize` | int | `totalInHand(taker)` — cards in hand at the emit point, *not* their identities. |
| `Actions`, `Buys` | int | Turn resources at the emit point (post turn-start bonuses/conversions). |
| `Coins` | int | Coins held at the emit point (normally 0 plus any `NextTurnCoins`/duration/reserve grants). |
| `Potions`, `Debt` | int | Potion pool and outstanding debt at the emit point. |
| `Coffers`, `Villagers`, `Favors` | int | Token pools at the emit point. Note `Villagers` at `turn_start` is post-conversion (already folded into `Actions`), so it is usually 0 unless a turn-start effect granted new ones. |
| `VPTokens` | int | VP-token count at the emit point. Full VP is *not* stored — the analyst computes it from `Cards` + `VPTokens` (+ landmarks, if modelled), which also avoids the `VP()` `MustCard` panic risk on fixture IDs. |
| `Supply` | map[string]int | Deep copy of current pile counts, one entry per `Kingdom.Supply` pile (0-count piles included). Ordered-queue groups have no Supply entries; see the two fields below. |
| `QueueFronts` | map[string]string | Ordered group → front (only buyable) card ID, from `Kingdom.OrderedQueues`. Empty/exhausted groups are omitted. |
| `QueueLens` | map[string]int | Ordered group → remaining queue length. Exhausted groups are present with 0 (a tombstone queue), which distinguishes "exhausted" from "never queued". |

All four maps are always non-nil in emitted snapshots. Snapshots
contain **only the taker's** player state plus the shared
supply/queue shape — there is no opponent snapshot field, no seed or
game ID, and no deck/hand contents (see "Dataset shape" for how a
collector compensates).

## Determinism guarantee

Logging never consumes RNG and never perturbs the game:

- `runGame` with `emit == nil` (plain `RunGame`, or
  `RunGameWithLog(..., nil)`) sets only two plain fields
  (`snapshotIndex`; `snapshotHook` stays nil) and emits nothing.
- The `Turn` emit point is `p.emitSnapshot("turn_start", kingdom)`,
  which returns immediately when `snapshotHook` is nil.
- When enabled, `makeTurnSnapshot` performs only reads and map
  copies: no RNG draws, no `MustCard`, no `VP()`, no mutation of
  player/kingdom state. Go map iteration order affects only copy
  insertion order, which is invisible in the copied maps and never
  feeds a player's `*rand.Rand` stream (shuffles use the player RNGs,
  which snapshotting never touches).

Pinned by tests in `internal/core/gamelog_test.go`:

- `TestRunGameWithLogMatchesRunGame` — seeds 1..30:
  `RunGameWithLog` (collecting) and `RunGameWithLog` with a nil emit
  both return exactly the plain `RunGame` result.
- `TestRunGameWithLogSnapshotCountAndOrder` — 2 `game_start` rows,
  then one `turn_start` row per turn with consecutive per-player
  `TurnNumber`s; covers `p1First=false` (first `turn_start` is p2's,
  `game_start` order stays p1, p2).
- `TestRunGameWithLogDeepCopyIndependence` — mutating every map of
  every captured snapshot, then re-running the seed, reproduces the
  pre-mutation log exactly (`reflect.DeepEqual`); a snapshot retained
  from emission time still shows its emission-time deck sum after
  the game ends (no aliasing to the live deck).
- `TestRunGameWithLogQueueFrontsForKnightsSeed` — finds a seed whose
  `SelectKingdomForSeed` selection includes the Knights
  representative and asserts a `knights` queue front/length in the
  snapshots.

## Intended calibration dataset shape

The snapshot has no seed/game fields by design; the collector owns
identity. Intended pipeline:

1. **Collect.** Wrap the emit func in a per-game closure that stamps
   each snapshot with external metadata — game/seed ID, emit sequence
   number (the chronological order across both players), `p1First`,
   strategy IDs for p1/p2 — and retains/streams the rows. After
   `RunGameWithLog` returns, join the game's final `GameResult`
   (which is from **p1's** perspective: `GameResultWin` = p1 won)
   onto every row of that game.
2. **Label from the snapshot player's perspective.** For
   `PlayerIndex == 0`: win = 1, tie = 0.5, loss = 0. For
   `PlayerIndex == 1` invert the win/loss labels (tie stays 0.5).
3. **Build diff features by pairing.** Snapshots are taker-only, so
   p-vs-o difference features (the `internal/eval.Extract` shape)
   pair each `turn_start` snapshot with the opponent's *latest prior*
   snapshot in the same game (their `game_start` or last
   `turn_start`). `Supply`/`QueueFronts`/`QueueLens` are shared
   global state, so take them from the current (taker's) snapshot.
   Known approximation: the opponent half is stale by up to one
   round — `Cards` changes the taker caused on the intervening turn
   (attacks, forced gains/trashes) are not reflected. Exact paired
   states would need a future wave that snapshots both players at
   each `turn_start`; until then, treat pairing lag as a documented
   noise source (it is exact at `game_start`).
4. **Antisymmetric augmentation.** Each paired row yields two
   training rows: (difference features as extracted from the taker's
   perspective, label L) and (negated difference features, label
   1−L), with global fields (`Supply`, queues, any empty-pile count)
   unchanged under the swap. Fit a no-intercept model so
   antisymmetry holds by construction. Keep both rows of a pair —
   and all rows of a game — in the same train/validation/test fold;
   split by game/seed (and ideally kingdom/matchup), never by row.

For replay analysis, taker-only rows are used directly (deck
composition over time, resource curves, supply depletion), joined
with the final result and the collector's metadata.

## Memory / cost notes

- **Disabled:** no snapshots are built and no maps are copied; the
  only costs are a nil-hook check per `Turn` and two field writes at
  setup. This is the hot-path configuration (self-play search,
  matrix runs).
- **Enabled, per snapshot:** one `Cards` copy (distinct owned card
  IDs — typically a few dozen entries, growing with deck variety),
  one `Supply` copy (one entry per current pile; in `RunGame` the
  kingdom is restricted to 9 Basic piles + 10 selected Kingdom piles
  + required extras, i.e. a few dozen entries — the copy cost scales
  with the *actual* `k.Supply` size, so a hypothetical unrestricted
  kingdom carrying every registered pile would copy ≈450 entries
  per snapshot), plus one entry per ordered-queue group in each of
  `QueueFronts`/`QueueLens`. Allocation is O(those sizes) per turn —
  negligible next to playing the turn, but it is real allocation, so
  do not enable logging inside search loops.
- **Retention:** a full game retains 2 + (turns taken) snapshots.
  Retaining every snapshot for thousands of calibration games is a
  dataset-scale memory footprint; prefer streaming emit callbacks
  that extract features (or write rows) incrementally and discard
  the raw snapshot, or stride-sample turns if raw retention is
  needed.

## Limitations (this wave)

- Taker-only snapshots (no opponent state at the same instant; see
  the pairing caveat above), no hand/deck contents (by design — the
  draw pile is hidden information an evaluator must not train on),
  one phase (`turn_start`) plus `game_start`, no game-end snapshot,
  and no seed/matchup identity inside the struct (collector-owned).
