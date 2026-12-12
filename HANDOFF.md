# Handoff — Dominion Simulator (2026-12-12)

Pick up here. Everything below is committed and pushed except where noted as **in-flight**.

## PR stack (bottom → top, all OPEN, all green at commit time)

| PR | Branch → base | Contents |
|---|---|---|
| #2 | `migrate-to-golang` → `master` | Go migration + Prosperity/Cornucopia (pre-existing, DRAFT) |
| #3 | `expansions-all-cards` → `migrate-to-golang` | All remaining expansions (716 registrations), mechanics waves 1–3, choice policy, wiki cache note, turn-cap fix |
| #5 | `common-helpers-sweep` → #3 | Card files rewired onto `internal/core/common.go`; prefixed duplicates deleted |
| #6 | `ordered-piles` → #5 | Knights/Ruins/Loot/split ordered queues |
| #7 | `wiki-default-strategies` → #6 | Tiered action order, synthesized trash/discard lists, default may/mode/amount files, engine flag defaults |
| #8 | `strategy-matrix` → #7 | `cmd/matrix` round-robin CLI + Bradley–Terry ratings |
| #9 | `supply-consistency` → #8 | Queue-aware pickers, Divine Wind rebuild, Heirloom/Shelter/Bane setup, split single-slot |
| #10 | `vendor-deps` → #9 | Vendored Go deps (offline builds) |
| #11 | `mechanics-wave6` → #10 | Traits, WatchDiscard/WatchPlay, Capitalism/Fleet, states, landmark tokens |
| #15 | `mechanics-wave7` → #11 | Trait dispatch zones/steps, state buy-phase returns, Inherited setup |
| #16 | `roadmap-foundations` → #15 | `internal/eval` heuristic evaluator + `internal/autostrategy` mutations/Evolve |
| #17 | `game-logging` → #16 | `RunGameWithLog` per-turn snapshots (bit-identical when disabled) |
| #18 | `wave7b-traits` → #17 | All 15 Plunder Traits implemented |

Current checked-out branch: `wave7b-traits` (tip of stack).

## ⚠️ In-flight — do not touch these files until the agent reports

**Evaluator calibration agent** (session `ses_d954a8fd3ffeS0eTahCBYyQXZg`, still running; its
uncommitted changes are in the working tree right now):

- `internal/core/gamelog.go` + `gamelog_test.go` (modified — snapshot Landscapes/Traits fields)
- `internal/eval/calibrate.go` + `calibrate_test.go` (new, untracked)
- `internal/eval/eval.go` (weights may be replaced by fitted values — only if calibration wins on val)
- `docs/state-evaluator.md` (results section to be appended)

Status at handoff: Step 1 done (gamelog tests pass); tiny-dataset tests pass; full
200-game calibration runs in ~1.2 s. **Fitted-vs-heuristic result is unstable because
of engine nondeterminism (see next section)** — a 1000-game stability run is in flight.
When it reports: commit its files as the next stacked PR
(`evaluator-calibration` → base `wave7b-traits`), or fold into #16 if trivial.

## 🔴 Known issue: engine nondeterminism (blocks replay parity)

Same seed ⇒ sometimes different games. Cause: Go map-iteration order leaking into
gameplay decisions (`for cardID := range p.Hand/Cards/Supply` picks, tie-breaks).
`chooseTrashFromHand` fallback and `gainByExactCost` were made deterministic;
many card effects still iterate maps for choices (e.g. "first found" scans).
**Fix direction:** sweep decision points to deterministic ordering
(`SortedHandIDs`, sorted supply keys, explicit tie-breaks) — same pattern as the
common-mechanics extraction. Until fixed, treat all sim results as distributional
(seeded runs are reproducible *enough* for win% with large trials, not exact replay).

## Architecture (where things live)

- `internal/core/` — game engine. Key files: `player.go` (turn phases, cleanup,
  PurchasePhase), `game.go` (`RunGame` turn queue + 1000-turn safeguard),
  `gamelog.go`, `hooks.go`/`observers.go` (trigger + watch dispatch, `hookDepth`
  re-entrancy guard), `landscapes.go` (events/projects/landmarks/prophecies,
  favor spending), `ordered.go` (queues), `setup.go` (10-pile selection,
  Heirloom/Shelter variants, `RestrictToKingdom`), `common.go` (shared helpers),
  `choices.go` (MayDo/ChooseMode/ChooseAmount policy API), `cards_*.go` (716 cards).
- `internal/strategy/` — JSON strategy schema → compiled conditions
  (single binary comparison only; no AND/OR; see `docs/default-strategies.md`).
- `internal/sim/` — parallel runner, `RoundRobin`, parity baseline, ratings.
- `internal/eval/` — heuristic state evaluator (calibration in flight).
- `internal/autostrategy/` — Evolve + mutation operators.
- `cmd/engine` (2-player sim), `cmd/matrix` (round-robin + ratings), `cmd/strategy-cli`.
- `strategies/*.json` — default lists (action order tiered, treasure, trash/discard,
  night/event/project, `default_may/mode/amount_priority.json`).

## Docs (read these first)

- `docs/mechanics-hooks.md` — engine API per wave (hooks, phases, traits, states)
- `docs/common-mechanics.md` — helper inventory + sweep mapping
- `docs/gap-worklist.md` — every documented approximation in card files (wave-1 era; many since fixed)
- `docs/default-strategies.md` — wiki-default entries, sources, compromises/FLAGs
- `docs/state-evaluator.md`, `docs/game-logging.md`, `docs/matrix.md`, `docs/auto-strategy.md`
- `docs/shared-mechanics.md` — phase-1 API (superseded in part by mechanics-hooks)

## Offline / network

- Go deps vendored (`-mod=vendor` works; CI enforces tidy + vendor freshness).
- Wiki cached in `.wiki-cache/` (gitignored): `modules/` = 1,856 structured card-data
  files; `strategy/` = 513 Strategy sections from pre-Oct-2024 revisions. **Use these
  instead of fetching.** Strategy advice post-dates Oct 2024 only on the Anubis-blocked
  main wiki (search snippets are the channel). Arcana previews start 2026-12-21 — fetch
  then, once, into the same cache.
- Remaining external needs: Go toolchain, GitHub (PRs), future errata/Arcana fetches.

## Commands

```
go test ./... -count=1                       # full suite (vendored automatically)
go vet ./...
go run ./cmd/engine -trials 1000             # defaults wired (night/event/project/may/mode/amount)
go run ./cmd/matrix -strategies chapel_money,big_money_ultimate,smithy_money,council_room_money -trials 200
```

## Remaining work (priority order)

1. **Land calibration agent** (in flight) — commit its files as next stacked PR. Decide
   weights from its val metrics.
2. **Determinism sweep** — eliminate map-iteration decision points (see 🔴 above);
   add a same-seed-twice equality test across many seeds. Prerequisite for replay parity.
3. **Deferred mechanics leftovers** (documented per-card in files + `docs/mechanics-hooks.md`):
   - Landmark pools: Arena (buy-phase-start hook), Baths (end-of-turn hook),
     Mountain Pass (bid state), Obelisk (chosen-pile state) — all still score 0.
   - Possession faithful implementation (extra-turn control + redirection).
   - Riverboat setup set-aside, Daimyo replay-next, Villa/Cavalry phase-return,
     Enchantress opponent restriction — all need new core hooks.
   - Generic-deferred helpers (72 from extraction inventory) — second hoisting wave.
   - Trait leftovers: Fated choice (top/bottom), Friendly/Shy once-per-turn gates are
     token-marker hacks; trait watcher zones exist now.
4. **Arcana** (after 2026-12-21 previews): fetch card list once into `.wiki-cache/`,
   implement as new expansion file following the established patterns.
5. **Roadmap features** (user's goals): replay parity vs other simulators
   (distributional; needs #2 above + kingdom-fixed logging comparisons),
   matrix-driven evolution runs at scale (Evolve vs rated pool, larger trials),
   evaluator calibration loop (fit → evolve → refit), then RL policy parameterization
   over the choice API (state = `eval.Features` + snapshot fields; actions = the
   May/Mode/Amount/priority decisions — the policy layer was designed for this).

## Invariants not to break

- Seeded determinism of `RunGame` results (logging/hooks must never consume RNG).
- New strategy entries must preserve default behavior when absent (choice-policy defaults).
- `go test ./...` green before every commit; each phase = one stacked PR.
