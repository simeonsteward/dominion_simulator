# Strategy matrix (`cmd/matrix`)

`cmd/matrix` runs the full pairwise (round-robin) tournament over a set
of named buy-priority strategies (`sim.RoundRobin` in
`internal/sim/tournament.go`), fits Bradley-Terry ratings to the
results (`sim.BradleyTerry` in `internal/sim/ratings.go`), writes a
JSON results file, and prints a ratings leaderboard plus the pairwise
win/loss matrix to stdout.

## Usage

```sh
go run ./cmd/matrix \
  -strategies chapel_money,big_money_ultimate,smithy_money,council_room_money \
  -trials 200 -seed 42 -out matrix-results.json
```

At least two strategies are required. Each `-strategies` token is a
buy-strategy basename: surrounding whitespace, a trailing `.json`, and
any directory components are stripped, so `chapel_money`,
`chapel_money.json`, and `strategies/chapel_money.json` are equivalent
and name the entry `chapel_money`. The buy list is loaded from
`strategies/<name>.json` and **must exist** — a missing or invalid buy
file is a clear error naming the file, never a silent empty buy list.

### Flags

| Flag | Default | Meaning |
| --- | --- | --- |
| `-strategies` | (required) | Comma-separated buy-strategy basenames, e.g. `chapel_money,big_money_ultimate,smithy_money` |
| `-trials` | `200` | Games per pairing |
| `-seed` | `42` | Base RNG seed |
| `-out` | `matrix-results.json` | JSON output path |
| `-action` | `action_play_priority` | Shared action play list |
| `-treasure` | `treasure_play_priority` | Shared treasure play list |
| `-trash` | `trash_priority` | Shared trash list |
| `-discard-mandatory` | `discard_mandatory_priority` | Shared mandatory discard list |
| `-discard-benefit` | `discard_benefit_priority` | Shared beneficial discard list |
| `-trash-mandatory` | `trash_mandatory_priority` | Shared mandatory trash list |
| `-trash-benefit` | `trash_benefit_priority` | Shared beneficial trash list |
| `-night` | `night_play_priority` | Shared night play list (optional; empty name = empty list) |
| `-event` | `event_buy_priority` | Shared event buy list (optional) |
| `-project` | `project_buy_priority` | Shared project buy list (optional) |
| `-may` | `default_may_priority` | Shared may-do list (optional) |
| `-mode` | `default_mode_priority` | Shared mode-choice list (optional) |
| `-amount` | `default_amount_priority` | Shared amount-choice list (optional) |
| `-spend-favors` | `false` | Spend favors on ally abilities in the buy phase (all entries) |

All shared-list defaults mirror `cmd/engine` exactly, including its
loading semantics: `-action`/`-treasure`/`-trash` must exist and be
valid; the discard/trash lists fall back to an empty list when the
file is missing; the optional night/event/project/may/mode/amount
lists treat an empty flag value as an empty list (and a missing file
as an empty list, an invalid file as an error). See
`docs/default-strategies.md` for the contents of the default strategy
files.

## Bundle model (limitation)

Each entry is a **bundle**: the named strategy contributes only its
`BuyPriority` list. Every other list (action/treasure play, trash,
discard, night, event, project, may, mode, amount) and `SpendFavors`
come from the shared flags and are identical for all entries — the
shared lists are loaded once and reused.

Consequences:

- This tool compares **buy strategies** under one fixed play
  strategy. It cannot compare play-list variants against each other
  in a single run; to test a changed play list, run the matrix again
  with the corresponding override flag (which changes every bundle at
  once) and compare the two runs.
- Ratings are relative to the field you enter: adding or removing a
  strategy changes every rating (see normalization below), so only
  compare ratings across runs with the same entry set, or compare
  orderings.

## Output

The `-out` JSON file has this shape:

```json
{
  "entries": ["big_money_ultimate", "chapel_money"],
  "trials": 200,
  "seed": 42,
  "matches": [
    {"a_name": "big_money_ultimate", "b_name": "chapel_money",
     "summary": {"wins": 104, "ties": 18, "losses": 78}}
  ],
  "ratings": {"big_money_ultimate": 1.13, "chapel_money": 0.87}
}
```

`summary` is from `a_name`'s perspective (`wins` = games won by
`a_name`, `losses` = games won by `b_name`), matching
`sim.RoundRobin`/`sim.Run`. Stdout prints a leaderboard (rank,
strategy, rating, field win% with ties counting half, and total
W-T-L vs the field) followed by the pairwise matrix in compact
`W-L-T` cells from the row player's perspective, with columns indexed
by a legend in `-strategies` order.

## Rating method

`BradleyTerry` (`internal/sim/ratings.go`) fits classic Bradley-Terry
strengths by iterative minorization-maximization (MM):

- Model: `P(i beats j) = p_i / (p_i + p_j)`, `p_i > 0`.
- Update (applied simultaneously to all players, Jacobi-style, from
  `p_i = 1`): `p_i <- W_i / sum_j N_ij / (p_i + p_j)`, where `N_ij`
  is the number of games played between `i` and `j` and `W_i` is
  `i`'s total wins.
- **Ties count as half a win and half a loss:** a match contributes
  `wins + 0.5*ties` to player A and `losses + 0.5*ties` to player B.
- **Normalization:** after every iteration the strengths are scaled
  to sum to `n` (the number of players, "sum-to-n"), so 1.0 is the
  field average and the implied win probabilities are unaffected by
  the arbitrary BT scale.
- **Prior smoothing:** each player gets one pseudo-match against a
  hypothetical average-strength opponent (`p = 1.0`): +0.5 wins and
  +0.5 losses, i.e. the numerator gains 0.5 and the denominator gains
  `1 / (p_i + 1)`. This keeps every rating finite and strictly
  positive — an undefeated player cannot diverge to infinity and a
  winless player cannot collapse to 0 — and makes strengths
  comparable across groups that never played each other.
- **Missing pairings** contribute nothing (`N_ij = 0` terms drop
  out); duplicate or reversed records for a pair are summed. With
  zero matches the ratings are empty.
- Iteration stops after 200 iterations or when the largest absolute
  change drops below `1e-9`. Players are processed in sorted name
  order and updates are simultaneous, so the fit is deterministic:
  the same input always yields bit-identical ratings.

Ratings are **relative**, not absolute skill numbers: `p_i / (p_i +
p_j)` is the fitted probability that `i` beats `j` in this field,
under these shared play lists, averaged over random kingdoms.

## Seed determinism

`sim.RoundRobin` seeds each pairing with `seed + i*97 + j`, where
`i, j` are the entries' indices in `-strategies` order (kept as-is).
Within a pairing, `sim.Run` alternates the first player per trial and
uses per-trial seeds `pairSeed + trial*13`; games are spread over
worker goroutines but each trial's seed is fixed by its index, so
win/tie/loss counts are reproducible regardless of scheduling.

Because pairing seeds depend on entry order, **reordering
`-strategies` changes which kingdoms each pairing sees** — keep the
order fixed when comparing runs, and treat small `-trials` rankings
cautiously: at 20 trials per pairing the leaderboard is dominated by
sampling noise over which kingdoms happen to be drawn. The default
200 trials per pairing is a reasonable starting point; use more (or
multiple seeds) for close strategies.

## Example output

Smoke run (4 strategies, `-trials 20`, `-seed 42`, the default):

```text
Bradley-Terry ratings (20 trials per pairing, seed 42)
rank strategy                   rating      win% W-T-L vs field
1    chapel_money               1.2985     59.2% 34-3-23
2    big_money_ultimate         0.9155     47.5% 26-5-29
3    council_room_money         0.8930     46.7% 26-4-30
4    smithy_money               0.8930     46.7% 25-6-29

Pairwise matrix (row vs column, W-L-T from row perspective; columns are legend indices)
  1 = chapel_money
  2 = big_money_ultimate
  3 = smithy_money
  4 = council_room_money
row\col             1       2       3       4
chapel_money        -       13-6-1  10-9-1  11-8-1
big_money_ultimate  6-13-1  -       11-6-3  9-10-1
smithy_money        9-10-1  6-11-3  -       10-8-2
council_room_money  8-11-1  10-9-1  8-10-2  -
```

At 20 trials per pairing on this seed, `chapel_money` leads the
field — treat that ordering as noise (as few as 20 kingdoms decide
each pairing). The JSON written by this run contains the same
pairings under `matches[{a_name,b_name,summary{wins,ties,losses}}]`
plus the fitted `ratings` map.
