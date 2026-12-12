# State evaluator (`internal/eval`)

A heuristic, zero-sum evaluation of a Dominion game state from one
player's perspective: positive means the position is better for that
player. This package is the foundation for later learned evaluation
(calibrated weights) and RL-style search. It is a read-only layer over
`internal/core`; nothing here mutates a player or a kingdom, and its
only core callbacks are the `Points` / `LandmarkScore` readers that
`Player.VPWithKingdom` already invokes.

Files: `internal/eval/eval.go` (implementation),
`internal/eval/eval_test.go` (tests). This document: definitions,
weights, fairness contract, limitations, and the calibration plan.

## API

```go
type Features struct {
    ScoreDiff, DeckCoinDiff, DeckSizeDiff          float64
    ActionDensityDiff, TerminalDensityDiff         float64
    AvgCardCostDiff, CoinsNowDiff                  float64
    ResourcesDiff, ProvinceDiff                    float64
    EmptyPiles                                     float64 // global, not a diff
    TurnDiff, DistinctNamesDiff                    float64
}

func Extract(p, o *core.Player, k *core.Kingdom) Features
func Evaluate(p, o *core.Player, k *core.Kingdom) float64 // >0 better for p
func WinProb(eval float64) float64                        // logistic squash
const WinProbScale = 6.0
```

Contract highlights:

- **Antisymmetric.** `Evaluate(o, p, k) == -Evaluate(p, o, k)`. Every
  term in `Evaluate` is a player-minus-opponent difference, the two
  density terms are multiplied by the symmetric average deck size, and
  the sole global field (`EmptyPiles`) is excluded. Swapping players
  negates each feature (except `EmptyPiles`, which is unchanged), and
  negating a float sum term-by-term in the same order negates the sum.
- **Nil-safe.** A nil player is an empty player (no cards, no
  resources, turn 0); a nil kingdom adds no landmark VP and reports
  `EmptyPiles == 0`. For scoring, a nil opponent is presented to
  landmark hooks as an empty player rather than nil.
- **Unknown-ID-safe.** Unregistered card IDs in `Cards` (e.g. the
  `zz_*` fixtures that only exist inside package core's tests) never
  reach `core.MustCard`. See "Score computation" below.

## Fairness contract (what features may look at)

Features are built **only** from:

- `Player.Cards` — owned totals per card name. A card counts wherever
  it physically is (draw pile, hand, discard, in play, Duration/Tavern
  mats, Exile, SetAside), because ownership does not change between
  zones. This is the same basis `VP()` and `TotalCoinInDeck()` use, and
  it makes composition features invariant to zone shuffling.
- Public numeric fields: `Coins`, `Coffers`, `Villagers`, `Favors`,
  `Potions`, `Debt`, `TurnNumber`.
- Kingdom supply *shape* for the `EmptyPiles` context count only.

Explicitly **not** used:

- Draw-pile order (`Player.Deck` is never read). In a real game the
  order of the facedown draw pile is hidden information; an evaluator
  that peeked at it would be cheating, and a learned model trained on
  it would learn to predict the simulator's shuffle instead of play
  quality. A test (`TestDeckOrderAndHandDoNotAffectFeatures`) pins
  this: different `Deck` slices and different `Hand` maps with equal
  `Cards` extract identically.
- Hand contents (`Player.Hand` is never read). The opponent's hand is
  hidden information too, and `Cards` already includes hand cards in
  the owned totals.

### Rejected: `DeckTop5CoinDiff`

A tempting extra feature — the coin value of the top 5 cards of each
player's `Deck` (`Deck[0]` is the top; `Draw` pops from the front) —
is **deliberately not in `Features`** (v0). It is exactly the leakage
above: it reveals upcoming draws the player cannot know. If it is ever
studied, it should be as a separate, explicitly-named diagnostic
(cheating ablation / upper-bound estimate), never folded into the
default feature set or an RL observation. The fairness test above
would fail if it were added to `Extract` without changing this
contract.

## Feature definitions

All features are **p minus o** unless stated. Composition is over
`Cards` entries with positive count; entries with count <= 0 are
ignored for composition. Unknown IDs count toward size and distinct
names (an owned card is owned even if this binary has no definition
for it) but contribute 0 to coin, cost, action/terminal counts, and VP.

| Field | Definition | Notes |
|---|---|---|
| `ScoreDiff` | `p.VPWithKingdom(o,k) - o.VPWithKingdom(p,k)` | Card VP over owned totals (incl. `VPTokens` and Miserable −2/−4 via `VP()`) + landmark VP if `k` has landscapes. Anchor feature: 1 VP = 1 eval point. |
| `DeckCoinDiff` | `TotalCoinInDeck` difference: Σ `Coin` × count over owned Treasures | Mirrors core exactly, incl. dynamic treasures at static `Coin` (e.g. Philosopher's Stone counts 0). |
| `DeckSizeDiff` | Owned card count difference (Σ positive `Cards` counts) | *Not* `len(Deck)`. Bigger is worse all-else-equal (dilution). |
| `ActionDensityDiff` | (Action cards / owned) difference | `Action` type only; Night/Command cards don't consume Actions in this engine. 0 for an empty deck. |
| `TerminalDensityDiff` | (terminal-proxy Actions / owned) difference | Proxy — see below. 0 for an empty deck. |
| `AvgCardCostDiff` | (Σ printed `Cost` × count / owned) difference | Printed coin cost only: no traits, no `CostReduction`, no potion/debt costs. Unknowns cost 0 but count in the divisor. 0 for an empty deck. |
| `CoinsNowDiff` | `p.Coins - o.Coins` | Mid-turn only; reset by cleanup. Only comparable at a consistent turn phase (below). |
| `ResourcesDiff` | `(Coffers+Villagers+Favors+Potions−Debt)` difference | Equal weights are a v0 simplification: the tokens are not fungible (potions only buy potion-cost cards, villagers convert at turn start, favors spend via allies). Calibration may split these. |
| `ProvinceDiff` | Owned `province` copies difference | Tempo term on top of ScoreDiff (province VP already counted there). Colony not counted here. |
| `EmptyPiles` | Global context: empty supply piles + empty ordered queues in `k`, mirroring core's unexported `emptyPileCount` | **Not** a difference, unchanged by swapping, excluded from `Evaluate`. Nil kingdom → 0. (A nil `*SupplyPile` counts as empty instead of panicking like a raw field read would.) |
| `TurnDiff` | `p.TurnNumber - o.TurnNumber` | More turns taken at equal VP is worse (opponent still to move; ties favor lower `TurnNumber` in `RunGame`). |
| `DistinctNamesDiff` | Distinct owned names (case-normalized, positive count) difference | Weak positive: more name synergies live. |

### Terminal proxy

"Terminal" (an Action whose play does not replenish the action
economy) has **no metadata on `core.Card`** — there is no `+Actions`
field — and probing `PlayAction` on a cloned player was rejected:
card effects are arbitrary, stateful code (they draw, gain, trash,
consult priorities and RNG, and can panic on a probe kingdom), which
is the opposite of what a cheap pure evaluator may do.

v0 therefore uses a curated exception set, `nonTerminalActions` in
`eval.go`: an Action card counts as terminal **unless** its ID is
listed. The list was audited against the current core `PlayAction`
implementations in this simulator (not against the physical game) and
keeps only cards whose play, in core today, raises `owner.Actions` on
the main play path (villages, cantrips, `sentinel`-style lookups that
grant actions, etc.). Consequences, all deliberate:

- Conditional action grants default to terminal (the grant may not
  happen in a given state; a state-free feature cannot know).
- Duration cards granting actions *next* turn default to terminal for
  this turn's action economy.
- Several printed-game cantrips are terminal here because the core
  implementation grants no actions (`nomad_camp`,
  `jack_of_all_trades`, `replace`, `transmute`, `sentinel`, `tracker`,
  `town` at the time of writing). The evaluator models the simulator
  that will be searched/calibrated, not the tabletop game.
- Amplifiers that play actions without raising `Actions`
  (`golem`, `throne_room`-style) default to terminal.

When core gains real per-card `+Actions` metadata, the set should be
deleted and the proxy replaced by the exact definition; the feature
name and sign (more terminals = worse) stay the same.

### Score computation

`Player.VP()` and `TotalCoinInDeck()` call `MustCard` on every `Cards`
key and panic on unknown IDs. So `ScoreDiff` is computed as:

1. If **both** players' `Cards` contain only registered IDs (any count,
   including ≤ 0 entries, since `VP()` iterates all keys) — the normal
   case — call `VPWithKingdom` directly. Semantics are then exactly
   core's, quirks included.
2. Otherwise use a sanitized fallback: unknown cards contribute 0 VP
   and are removed from a shallow copy before any `Points` /
   `LandmarkScore` hook runs (some `Points` hooks, e.g. Vineyard's,
   iterate the whole `Cards` map themselves and would panic on the
   unknown ID). Sanitized copies drop ≤ 0 entries too; that divergence
   only affects decks that are already outside core's invariants.

## `Evaluate`: weights and rationale

```
eval = ScoreDiff*1.0 + DeckCoinDiff*0.35 + DeckSizeDiff*(-0.10)
     + ActionDensityDiff*avgSize*1.5 + TerminalDensityDiff*avgSize*(-1.0)
     + AvgCardCostDiff*0.30 + CoinsNowDiff*0.50 + ResourcesDiff*0.50
     + ProvinceDiff*0.50 + TurnDiff*(-0.70) + DistinctNamesDiff*0.10
```

`avgSize` is the average of the two owned-card counts. Multiplying a
density difference by `avgSize` converts it to an equivalent *card
count* at the average deck size (one extra action card in a 20-card
deck is a density difference of 0.05, i.e. 0.05 × 20 × 1.5 = 1.5
points). This keeps the per-card price of an action constant across
deck sizes instead of shrinking it as decks grow. `avgSize` is
symmetric, so the density terms stay antisymmetric.

Weights are relative to 1 VP = 1 point:

| Term | Weight | Rationale |
|---|---:|---|
| `ScoreDiff` | 1.0 | Anchor by definition. VP is also the actual win condition, so nothing may outweigh a real point for long (the combo of other terms can, deliberately, only for large material gaps). |
| `DeckCoinDiff` | 0.35 | A deck coin pays its face value once per shuffle cycle *if* drawn with a buy to spend; marginal coin is worth a fraction of a banked point. Gold-over-Copper (+2) ≈ +0.7. |
| `DeckSizeDiff` | −0.10 | Small dilution penalty only. The added card's coin/VP/cost are already priced elsewhere; this is a tie-breaker against bloat, kept tiny on purpose. |
| Action density | ×avgSize×1.5 | +1.5 per extra action-card-equivalent. |
| Terminal density | ×avgSize×−1.0 | −1.0 per extra terminal-card-equivalent, so a terminal action nets +0.5/card (worth having, clog-prone) vs +1.5 for a village/cantrip. True terminal harm is nonlinear (collisions depend on village supply); the linear pair is the v0 approximation. |
| `AvgCardCostDiff` | 0.30 | Weak deck-quality / top-end-access proxy. Kept below per-card action values because cost largely double-counts coin and score. |
| `CoinsNowDiff` | 0.50 | Spendable-now money is real but perishable; half a point per coin. Phase-sensitive (below). |
| `ResourcesDiff` | 0.50 | Tokens are conditional future spending power (coffer = future coin, villager = future action, potion/favor = restricted, debt = forced future payment). 0.5/token, debt negative inside the feature. |
| `ProvinceDiff` | 0.50 | Tempo/race term only; the 6 VP is already in `ScoreDiff`. Avoids double-counting the province as ~6.5 points of "score". |
| `TurnDiff` | −0.70 | A turn behind at equal score is nearly a point: the opponent has a full turn to convert, and `RunGame` awards VP ties to the lower `TurnNumber`. Also encodes first-player compensation early. |
| `DistinctNamesDiff` | 0.10 | Tie-breaker for name-synergy potential. |

### `WinProb`

`WinProb(x) = 1 / (1 + exp(-x/6))`, computed in an overflow-safe form.
0 → 0.5, +6 → ~0.73, +12 → ~0.88, ±10⁹ saturate to 1/0 without NaN.
The scale (6 eval points per logit) is a prior guess, on the order of
"a province lead with equal decks is a strong but not certain favorite";
calibration replaces it.

### Phase sensitivity

`CoinsNowDiff` (and, during one's own turn, stale opponent coins) is
only meaningful when states are sampled at a consistent point — e.g.
always at the start of the player-to-move's buy phase, or always at
end-of-turn. `Evaluate` itself is phase-agnostic arithmetic; callers
and logging must be consistent. `TurnDiff` similarly interacts with
whose turn it nominally is; logging should record the player to move.

## Known limitations (v0)

- **Linear and additive.** No interactions (terminals × villages,
  score × empty piles, resources × remaining turns). Calibration can
  add interactions only as odd functions of the differences (see plan).
- **Correlated features double-count** by design (cost ≈ coin + score;
  densities ≈ size-adjusted counts). Weights are sized small where
  double-counting is worst; a fitted model will sort this out.
- **Static treasure values.** `DeckCoinDiff` uses printed `Coin`;
  actions that generate coins, dynamic treasures, and engine draw
  quality are invisible except through cost/density proxies.
- **Terminal proxy** misclassifies conditional/omitted cantrips and
  duration-next-turn action grants (above).
- **Score is live VP, not endgame projection.** Unconverted engine
  (huge hands, pending duration effects) is only priced via the proxy
  features; late-game, `ScoreDiff` should arguably be up-weighted as
  piles empty — a calibration/interaction question, not hidden weight
  fiddling.
- **Two-player only.** `Extract` takes exactly two players; multiplayer
  would need a per-opponent pairwise generalization.

## Calibration plan

The weights above are uncalibrated priors. Once self-play game logging
exists (it does not yet; this package adds none), fit them as follows.
Feature definitions are intended to stay fixed; only weights/scale move.

1. **Log states at decision points.** From self-play (and later, search
  one-step lookahead states), record per sampled state: `Features`,
   `EmptyPiles`, the player to move (perspective), turn phase,
   kingdom/seed + strategy matchup IDs, and the final outcome from p's
   perspective (win = 1, tie = 0.5, loss = 0). Snapshot phase must be
   consistent (see `CoinsNowDiff` above) — record it and either stratify
   or include phase as a logged covariate, not a feature hack.
2. **Build the dataset antisymmetrically.** Each logged state yields
   two rows: (features as extracted, label L) and (negated difference
   features, 1−L), with `EmptyPiles` unchanged. Fit **with no
   intercept** (an intercept is an even term and would break
   `Evaluate(o,p) == -Evaluate(p,o)`).
3. **Fit logistic regression** on the 11 difference features
   (`EmptyPiles` excluded additively; it may enter later only
   multiplied by a difference feature, which stays odd under swapping).
   Standardize using training-fold statistics, fit with L2
   regularization (choose strength by validation log-loss), then fold
   standardization back into raw-feature coefficients so the shipped
   `Evaluate` remains a plain linear form. Optionally fit the
   logistic *scale* directly: the fitted coefficients already absorb
   `WinProbScale`; if the two-stage form (heuristic direction +
   `WinProbScale`) is kept instead, fit the single scale parameter by
   minimizing log-loss on validation data with the direction fixed.
4. **Split by game, not by row.** States from one game are highly
   correlated; split train/validation/test by game seed (and ideally by
   kingdom selection / strategy matchup) so leakage doesn't flatter
   the fit. Augmentation duplicates of a state must stay in the same
   fold as the original.
5. **Evaluate honestly.** Report log-loss/Brier score, calibration
   curve (reliability bins), and AUC on held-out games; compare against
   the current heuristic weights as the baseline to beat. Check
   antisymmetry of the fitted form holds by construction (no
   intercept), and re-run the package tests (sign/monotonicity tests
   may need updating if fitted weights legitimately flip a small
   prior, e.g. `DistinctNamesDiff`).
6. **Ship by replacing constants.** Copy fitted coefficients into the
   `weight*` constants in `eval.go` (and the fitted scale into
   `WinProbScale`), update the weights table here, and record the
   dataset description (games, strategies, seeds, log-loss) in this
   file. Iterate: as strategies/search improve, the state distribution
   shifts, so refit on fresh self-play (an RL/evaluator co-adaptation
   loop), keeping the old weights as fallback if a refit regresses
   held-out log-loss.
7. **Later, interactions (carefully).** Candidates: difference ×
   `EmptyPiles` (score matters more as the game closes), action ×
   terminal balance terms, phase-specific `CoinsNowDiff` handling.
   Each candidate must be an odd function of (p − o) so antisymmetry
   survives, must be justified by held-out log-loss, and is a code
   change to `Evaluate`, not just new weights.

## Tests

`go test ./internal/eval/` covers: exact feature values on a crafted
position; antisymmetry of `Evaluate` and of every difference feature
(with the global-term behavior of `EmptyPiles`); empty-board neutrality
(fresh `Initialize`d players, equal decks, zero players, nils); province
advantage; gold-rich vs copper deck; debt penalty / coffer credit;
turn penalty; village (non-terminal) vs smithy (terminal) density;
nil-safety (incl. nil antisymmetry); unknown `zz_*` IDs incl. the
Vineyard sanitization path; deck-order/hand fairness; and `WinProb`
monotonicity, bounds, symmetry, and saturation.

Run: `gofmt -l internal/eval`, `go vet ./...`, `go test ./...`.

## Calibration results (self-play logistic fit)

Implemented in `internal/eval/calibrate.go` (`GenerateCalibrationDataset`,
`RunCalibration`); reproduce (env-gated, skipped by default) with:

```
EVAL_CALIBRATE_FULL=1 go test ./internal/eval/ -run TestCalibrationFullRunEnvGated -v
```

**Dataset (official run).** 200 games, seeds 0..199 (`seed = baseSeed + i`),
`chapel_money` vs `big_money_ultimate` buy lists with all other
`cmd/engine` default priority lists (`SpendFavors=false`). Seat/first-player
cycle with period 4 (game `i`: seats swap on odd `i`, p1 first on
`i%4 ∈ {0,1}`) so neither strategy is confounded with seat or going first.
Each `turn_start` snapshot is paired with the opponent's most recent prior
snapshot (`game_start` seeds the pairing); synthetic players/kingdom are
rebuilt from snapshots (`Cards` + numeric fields + `Landscapes`/`Traits`,
now carried by `TurnSnapshot`). Official-run outcomes from p1's perspective:
91 wins / 12 ties / 97 losses; 7,005 original rows, 14,010 rows after
antisymmetric augmentation (each swapped twin recomputed via
`Extract(o, p, k)`, label `1-y`). Splits by game-seed hash
(splitmix64, 70/15/15, assigned before augmentation): train 144 games /
10,186 rows, val 23 games / 1,658 rows, test 33 games / 2,166 rows.

**Method.** Regression basis is the 11 `Evaluate` terms above (density
diffs already multiplied by `avgSize`; `EmptyPiles` excluded). Scale-only
standardization: divide each basis feature by its train RMS scale, no
centering (oddness preserved; on the augmented train set means are ~0 so
RMS = std). No-intercept logistic regression by full-batch gradient
descent, 500 iterations, lr 0.5, zero init, objective mean log-loss +
`(λ/(2n))‖w‖²` with λ=1.0 (sum-form L2). Baseline: the hand weights with a
single Platt scale `a` fitted on train (`prob = logistic(a·eval)`,
Newton; official run `a = 0.17554132966345354`, effective scale 5.697).

**Metrics (official run; heuristic = hand weights + train Platt scale).**

| Split | Heuristic log-loss | Fitted log-loss | Heuristic Brier | Fitted Brier | Heuristic acc@0.5 | Fitted acc@0.5 |
|---|---:|---:|---:|---:|---:|---:|
| train | 0.626821 | 0.614684 | 0.204927 | 0.199306 | 0.6365 | 0.6464 |
| val | 0.633442 | **0.629449** | 0.211259 | 0.209772 | 0.6068 | 0.6273 |
| test | 0.612213 | **0.579137** | 0.201814 | 0.188090 | 0.6611 | 0.6879 |

Fitted beats the heuristic on val log-loss (0.629449 < 0.633442), so per the
plan the fitted weights were adopted (below) and `WinProbScale` set to 1.0:
the fitted logit is exactly the new `Evaluate` value, and `WinProb` applies
`logistic(eval/WinProbScale)`. Note: re-running the env-gated calibration
after adoption baselines against the then-current (fitted) constants, not
the original hand weights tabulated here.

**Weights before → after** (raw fitted coefficients, logit units).

| Constant | Hand (before) | Fitted (adopted) | Train RMS scale |
|---|---:|---:|---:|
| `weightScore` | 1.0 | 0.1454064432750321 | 4.9037 |
| `weightDeckCoin` | 0.35 | 0.10508911034781826 | 3.3308 |
| `weightDeckSize` | −0.10 | −0.04395356765765324 | 1.5843 |
| `weightActionCard` | 1.5 | 0.5781912931904837 | 0.3585 |
| `weightTerminalCard` | −1.0 | −0.5187964703708506 | 0.3441 |
| `weightAvgCardCost` | 0.30 | 1.1521742553377838 | 0.2554 |
| `weightCoinsNow` | 0.50 | **−5.137455721599944** | 0.0140 |
| `weightResources` | 0.50 | 0.14856980737703365 | 0.4721 |
| `weightProvince` | 0.50 | 0.19463158090761143 | 0.9459 |
| `weightTurn` | −0.70 | −0.16687019740907683 | 0.7122 |
| `weightDistinctNames` | 0.10 | −0.15131502788614598 | 0.6554 |
| `WinProbScale` | 6.0 | 1.0 | — |

Exact-value expectations in `eval_test.go` that pinned the hand weights were
updated to the calibrated values (the plan above anticipates test updates
when fitted weights legitimately move/flip priors, e.g.
`DistinctNamesDiff`).

**Caveats.**

- **Engine nondeterminism across runs.** Repeating the identical 200-game
  command gave slightly different datasets/outcomes each time (e.g. val
  log-loss fitted-vs-heuristic margins of −0.0055, +0.0018, −0.0071,
  −0.0023, −0.0040 across five runs; fitted won val in 4/5 and won test by
  ~0.03 in every run). The varying quantities are `RunGameWithLog` results
  themselves (games complete before any reconstruction), so some card
  effects are map-iteration-order sensitive despite the seed. Treat the
  official numbers as one realization; the val margin is within repeat-run
  noise, the test margin is not. The tiny-seed determinism test
  (seeds 0..5) is stable.
- **`CoinsNowDiff` is essentially unidentified at `turn_start`.** It was
  nonzero in exactly one original/swapped pair (seed 104) in a diagnostic
  200-game run; RMS scale 0.014 inflates its folded raw weight to −5.14.
  Within the turn_start distribution this barely matters (the feature is
  almost always 0), but mid-turn callers must beware: the phase-sensitivity
  warning above applies doubly to the fitted value. A future refit should
  consider excluding, clamping, or more strongly regularizing this feature.
- **λ convention sensitivity.** The shipped convention is documented in
  `calibrate.go` (mean loss + `(λ/(2n))‖w‖²`, λ=1). A sensitivity run with
  the mean-form penalty (mean loss + `(λ/2)‖w‖²`, λ=1) shrinks coefficients
  heavily and loses on val (0.6459 vs 0.6355); the adoption decision is
  therefore convention-dependent at this λ.
- **Queued-pile blindness.** Snapshots carry no `Supply` entries for queued
  piles and the synthetic kingdom does not reconstruct `OrderedQueues`, so
  `PileCountFor`-style reads for queued cards read 0 in calibration
  features. Affects `ScoreDiff` reconstruction only where `Points` /
  `LandmarkScore` hooks read supply/queue state.
- **Landmark VP reconstruction is partial.** Landscapes/traits are now
  snapshotted, but other hook inputs (trash, pile counters, projects,
  miserable state, hand/deck identities, transient in-play state) are not
  in `TurnSnapshot` and read as zero in synthetic players; opponent halves
  are also stale by up to one round (pairing lag, per
  `docs/game-logging.md`).
- **Only two strategies.** Both seats always play the same two default
  buy lists; fitted weights may not transfer to other strategies/search
  distributions. Refit as strategies improve (co-adaptation loop above).
- **No larger-sample check.** A supplementary 1,000-game run timed out
  (601s test timeout) stuck in a core alchemy card effect at seed 918
  (`cards_alchemy.go` play path), unrelated to calibration code; the
  200-game evidence above is what exists.
