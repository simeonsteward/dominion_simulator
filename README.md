# Dominion Simulator

A Go simulator for the deck-building game [Dominion](https://wiki.dominionstrategy.com/index.php/Main_Page) by Donald X. Vaccarino.

It runs repeated games between two configured strategies and reports win/tie/loss results. The project also includes a round-robin matrix runner, a strategy CLI, and a small web UI backend.

Inspired by Geronimoo's Dominion Simulator.

## Requirements

- Go (see `go.mod` for the required version; this project currently targets Go 1.26)
- Optional: `make` for the provided convenience targets

## Quick start

```sh
# run tests
make test

# run a simulation (defaults: chapel_money vs big_money_ultimate, 100000 trials)
make sim

# run a simulation with custom flags
make sim ARGS='-p1 chapel_money -p2 big_money_ultimate -trials 10000 -seed 42'

# run a round-robin strategy matrix
make matrix ARGS='-strategies chapel_money,big_money_ultimate,smithy_money,council_room_money -trials 200 -seed 42 -out matrix-results.json'
```

You can also use `go` directly:

```sh
go run ./cmd/engine -p1 chapel_money -p2 big_money_ultimate -trials 10000
go run ./cmd/matrix -strategies chapel_money,big_money_ultimate,smithy_money -trials 200
go run ./cmd/strategy-cli validate -name chapel_money
go run ./cmd/webui
```

## Commands

| Command | Description |
| --- | --- |
| `cmd/engine` | Runs head-to-head simulations between two buy strategies. |
| `cmd/matrix` | Runs a full pairwise round-robin over named buy strategies and fits Bradley-Terry ratings. |
| `cmd/strategy-cli` | Creates, validates, and migrates strategy JSON files. |
| `cmd/webui` | Lightweight HTTP backend (`/health`, `/simulate`) on `:8080`. |

### Engine flags (`cmd/engine`)

Key flags (see `go run ./cmd/engine -h` for the full list):

- `-p1`, `-p2` — buy-priority strategy names (from `strategies/<name>.json`)
- `-trials` — number of games (default: `100000`)
- `-seed` — base RNG seed (default: `42`)
- `-action`, `-treasure`, `-trash` — shared play/trash priority lists
- `-discard-mandatory`, `-discard-benefit`, `-trash-mandatory`, `-trash-benefit` — discard/trash priority lists
- `-night`, `-event`, `-project`, `-may`, `-mode`, `-amount` — optional shared lists
- `-spend-favors` — spend favors on ally abilities during buy phase
- `-bench` — compact bench output
- `-parity-baseline` — optional JSON baseline file for parity checks

### Matrix flags (`cmd/matrix`)

- `-strategies` — comma-separated buy-strategy basenames (required)
- `-trials` — games per pairing (default: `200`)
- `-seed` — base RNG seed (default: `42`)
- `-out` — JSON output path (default: `matrix-results.json`)

The matrix compares buy strategies under a fixed shared play strategy. See [`docs/matrix.md`](docs/matrix.md) for details and output format.

### Strategy CLI (`cmd/strategy-cli`)

```sh
# interactively create a strategy (writes strategies/<name>.json)
go run ./cmd/strategy-cli create -name my_strategy

# copy/seed a strategy from an existing JSON file
go run ./cmd/strategy-cli create -name my_strategy -input path/to/strategy.json

# validate a strategy file
go run ./cmd/strategy-cli validate -name my_strategy

# migrate/reformat a strategy file to the current format
go run ./cmd/strategy-cli migrate -name my_strategy
```

## Strategies

Strategy definitions live in `strategies/*.json`. Buy strategies are selected by basename (for example, `chapel_money` loads `strategies/chapel_money.json`).

Default/shared strategy files include:

- Buy: `chapel_money`, `big_money_ultimate`, `smithy_money`, `council_room_money`
- Play/trash: `action_play_priority`, `treasure_play_priority`, `trash_priority`, `night_play_priority`
- Discard/trash choices: `discard_mandatory_priority`, `discard_benefit_priority`, `trash_mandatory_priority`, `trash_benefit_priority`
- Optional choices: `event_buy_priority`, `project_buy_priority`, `default_may_priority`, `default_mode_priority`, `default_amount_priority`

See [`docs/default-strategies.md`](docs/default-strategies.md) for how the default strategy sets were constructed.

## Project layout

```text
cmd/            CLI entry points (engine, matrix, strategy-cli, webui)
internal/core/  Game engine: cards, state, turn flow, kingdom/supply, game loop
internal/sim/   Simulation orchestration, benchmarking, tournaments, ratings
internal/strategy/ Strategy JSON schema and condition evaluation
internal/io/    Strategy and snapshot file I/O
internal/eval/  Heuristic state evaluator
internal/autostrategy/ Strategy mutation/evolution experiments
pkg/api/        Stable facade for future UIs/services
strategies/     Strategy JSON definitions
docs/           Architecture and design notes
testdata/       Test fixtures and parity baselines
```

More details: [`docs/architecture.md`](docs/architecture.md).

## Development

```sh
make fmt
make vet
make test
make build
```

Built binaries are placed in `./bin/`.

## Notes

- Simulation results are statistical; use larger trial counts for more stable comparisons.
- The engine is under active development and card/mechanics coverage is still expanding. See [`docs/`](docs/) and [`HANDOFF.md`](HANDOFF.md) for current status and known issues.
