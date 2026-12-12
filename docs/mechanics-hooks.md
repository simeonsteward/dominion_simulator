# Mechanics hooks (Phase 2 foundation)

This document describes the additive engine API in `internal/core` added so
Phase 3 ("plug the cards in") can wire expansion cards faithfully. It
extends the contract in `docs/shared-mechanics.md`; nothing there changed
signatures. All Phase-1 card registrations are untouched and keep working
with nil hook fields (a nil hook is simply never called).

## Card types (`types.go`)

Added, same naming pattern:

```go
CardTypeOmen      CardType = "Omen"
CardTypeCommand   CardType = "Command"
CardTypeLoot      CardType = "Loot"
CardTypeEvent     CardType = "Event"
CardTypeProject   CardType = "Project"
CardTypeLandmark  CardType = "Landmark"
CardTypeWay       CardType = "Way"
CardTypeProphecy  CardType = "Prophecy"
```

## Card hook fields (`card.go`)

All hooks are self-hooks: the hook that fires is the one on the card being
gained/trashed/bought/discarded/in play/on a mat. (Observer hooks — e.g.
"whenever any card is gained" reacting from a card in play — are not part
of this wave; see "Remaining for Wave 2".)

```go
PlayTreasureFull func(owner, opponent *Player, kingdom *Kingdom, quantity int)
OnTrashEffect    func(owner, opponent *Player, kingdom *Kingdom)
OnGainEffect     func(owner, opponent *Player, kingdom *Kingdom)
OnBuyEffect      func(owner, opponent *Player, kingdom *Kingdom, boughtID string)
OnDiscardEffect  func(owner, opponent *Player, kingdom *Kingdom)
CleanupEffect    func(owner, opponent *Player, kingdom *Kingdom)
DurationEffect   func(owner, opponent *Player, kingdom *Kingdom)
ReserveEffect    func(owner, opponent *Player, kingdom *Kingdom, trigger string)
```

(Plus the pre-existing `OverpayEffect`, unchanged apart from the cap
below.)

### Firing points

| Hook | Fires from | When / how often |
|---|---|---|
| `PlayTreasureFull` | `PlayTreasureFromHand` (preferred over `PlayTreasure`) | Once per play, before the cards move hand → in play. `PlayTreasure` (legacy) is used only when `PlayTreasureFull == nil`. |
| `OnGainEffect` | `Gain`, `GainToHand`, `GainToTopDeck`, `GainToExile` (via internal `gainInternal` for `Gain`) | Once per copy, after the supply removal and zone move succeed. Failed gains fire nothing. Direct `addToDiscard` calls do **not** fire it. |
| `OnTrashEffect` | `TrashCardFromHand` (via internal `trashCardFromHand`) | Once per copy, after Hand/Cards are decremented and `kingdom.AddTrash` succeeds. Direct `kingdom.AddTrash` calls in card files do **not** fire it. |
| `OnBuyEffect` | `PurchasePhase` | Once per buy, after the gain, debt/coffer bookkeeping, and `OverpayEffect`. `boughtID` is the bought card's ID. |
| `OnDiscardEffect` | `DiscardCardFromHand` (via internal `discardCardFromHand`), `DiscardHand` | Once per copy, after the copies reach the discard pile and leave the hand. `discardDownTo` threads its real opponent/kingdom through. Cleanup's automatic hand discard does **not** fire it (see `CleanupEffect`). |
| `CleanupEffect` | `Cleanup` (via internal `cleanup`) | Once per copy in `CardsInPlay` that is about to be discarded, after the traveller exchange, before discarding. Copies retained by `DurationMat` are skipped. Runs over a snapshot: effects should not rely on modifying `CardsInPlay`. |
| `DurationEffect` | `Turn` | Once per `DurationMat` entry (snapshot), at turn start after `NextTurn*`/Villagers are applied, before `CallReserve("turn_start")` and the Action phase. |
| `ReserveEffect` | `CallReserve` | See "Reserve" below. |

### Nil opponent/kingdom call sites (implementations must nil-check)

Existing public signatures did not change, so some helpers have no
opponent (or kingdom) to pass. Hook implementations **must** nil-check
`opponent` (and `kingdom` where noted):

| Call site | opponent | kingdom |
|---|---|---|
| `PlayTreasures` → `PlayTreasureFull` | real | real |
| `PlayTreasureFromHand` (direct) → `PlayTreasureFull` | nil | nil |
| `PurchasePhase` buy → `OnBuyEffect`, and the buy's `OnGainEffect` | real | real |
| Standalone `Gain` / `GainToHand` / `GainToTopDeck` / `GainToExile` → `OnGainEffect` | nil | real |
| `TrashCardFromHand` (direct) → `OnTrashEffect` | nil | real |
| `TrashUpToNCardsInHand` → `OnTrashEffect` | real | real |
| `DiscardCardFromHand` (direct) / `DiscardHand` → `OnDiscardEffect` | nil | nil |
| `discardDownTo` → `OnDiscardEffect` | real | real |
| `Turn` → `DurationEffect`, `ReserveEffect`, `CleanupEffect` | real | real |
| `Cleanup()` (direct) → `CleanupEffect` | nil | nil |
| `PlayActionFromHand` / shadow play → `ReserveEffect("after_action")` | real | real |
| `CallReserve` (direct) | whatever the caller passes | whatever the caller passes |

### Re-entrancy policy (non-reentrant trigger hooks)

`Kingdom` has an unexported `hookDepth`. While an `OnGainEffect`,
`OnTrashEffect`, or `OnBuyEffect` hook is firing for a kingdom,
`hookDepth > 0` and nested invocations of those three hooks are skipped
(the underlying gain/trash/buy still happens; only the hook is
suppressed). This guarantees termination for hooks that gain/trash/buy
(such a hook sees exactly one call for the outer event). The other hooks
(`OnDiscardEffect`, `CleanupEffect`, `DurationEffect`, `ReserveEffect`)
do not set the guard, so a gain made inside e.g. a `DurationEffect` fires
`OnGainEffect` normally (and that `OnGainEffect`'s own nested gains are
guarded). `PlayAction`/`PlayTreasure` effects are not hooks and are
unguarded: gains inside a played card's effect fire `OnGainEffect`
normally.

## Player additions (`player.go`)

```go
// Player fields
DurationMat []string // card IDs kept in play across Cleanup, 1 entry per kept copy
OverpayCap  int      // <0 (default -1 via NewPlayer) = unlimited; >=0 caps overpayment (0 = never overpay)

// PlayerPriorities fields (zero-value compatible; strategy agent wires these)
NightPlayPriority  []CardCondition
EventBuyPriority   []CardCondition // reserved; not wired yet
ProjectBuyPriority []CardCondition // reserved; not wired yet
```

### OverpayCap

In `PurchasePhase`, when a bought card has an `OverpayEffect`:
`overpaid = min(leftover coins, OverpayCap)` if `OverpayCap > 0`, else all
leftover coins (legacy behaviour). Only `overpaid` coins are spent;
`OverpayEffect(owner, opponent, kingdom, overpaid)` runs next, then
`OnBuyEffect`.

### DurationMat lifecycle

- A card effect puts a copy on the mat (typically in its `PlayAction`:
  append the card's ID to `owner.DurationMat`). The played copy itself is
  in `CardsInPlay` via the normal play path.
- `Cleanup()`: traveller exchange first, then, per in-play copy, if
  `DurationMat` still has an unconsumed entry for that ID the copy is
  **retained in `CardsInPlay`** (no `CleanupEffect`, `Cards` ownership
  unchanged); otherwise `CleanupEffect` fires and the copy is discarded.
  If the mat lists n copies of an ID and play has m ≥ n, exactly n are
  retained. `DurationMat` entries are **not** discarded or consumed by
  Cleanup.
- Next `Turn()`: `DurationEffect` fires once per mat entry. Effects own
  removing their entry from `DurationMat` when the duration ends (e.g.
  at the end of `DurationEffect`); iteration uses a snapshot, so removing
  entries mid-iteration is safe. A retained in-play copy whose mat entry
  is gone is discarded (with `CleanupEffect`) at that turn's Cleanup.
- `AttackBlocked` also looks at `DurationMat` (see below), so durations
  that block attacks (Guardian) work while on the mat.

### Turn order

```
TurnNumber++
NextTurnCards draw; NextTurnActions/Buys/Coins applied and cleared
Villagers -> Actions
DurationEffect per DurationMat entry (snapshot)
CallReserve("turn_start")
ActionPhase            (includes Shadow deck-top play, below)
PlayTreasures
PurchasePhase          (debt, coffers, buys, overpay, OnBuy hooks)
NightPhase             (new)
Cleanup                (internal cleanup(opponent, kingdom))
```

### Night phase

```go
func (p *Player) PlayNightFromHand(cardID string, opponent *Player, kingdom *Kingdom) bool
func (p *Player) NightPhase(opponent *Player, kingdom *Kingdom)
```

`PlayNightFromHand` requires the Night type (unknown IDs return false
rather than panicking), consumes **no Action**, invokes `PlayAction` if
set (effect-then-move order, mirroring `PlayActionFromHand`), then moves
hand → `CardsInPlay`. It does not trigger `CallReserve("after_action")`.

`NightPhase` repeats until no priority entry plays. It uses
`NightPlayPriority` when non-empty; otherwise it falls back to
`ActionPlayPriority` entries filtered to Night-type cards (compatibility
for strategies that list Night cards as actions).

### Reserve (Tavern mat)

```go
func (p *Player) CallReserve(trigger string, opponent *Player, kingdom *Kingdom)
```

Iterates a snapshot of `TavernMat`; for each entry whose card is
registered and has a `ReserveEffect`, calls it with the trigger.
CallReserve does **not** auto-remove anything — a Reserve effect that
calls itself typically removes its own copy from `TavernMat` (safe under
the snapshot). Call sites: `Turn` start (`"turn_start"`) and after every
successful action play (`PlayActionFromHand`, and Shadow deck plays) with
`"after_action"`. Night plays do not trigger `"after_action"`.

### Shadow

- `shuffle()`: after merging discard into deck and shuffling, Shadow-type
  cards are stable-partitioned to the **bottom** of the deck (relative
  order preserved; unknown IDs treated as non-Shadow).
- `ActionPhase()`: when no hand action was playable in an iteration, if
  `Actions >= 1`, the deck is non-empty, and the top card is a registered
  Shadow Action, it is played from the deck — **only if** some
  `ActionPlayPriority` entry for that ID has a true Condition (a matching
  entry is required; no entry ⇒ not played). Play order: remove deck top,
  `Actions--`, append to `CardsInPlay`, invoke `PlayAction`, then
  `CallReserve("after_action")`. Each play consumes a card and an Action,
  so the loop is naturally bounded.

Note the heuristic interplay: shuffling puts Shadow cards at the bottom,
so the deck-top Shadow play mainly triggers when the remaining deck is
all/mostly Shadow cards, or a Shadow card was put on top by other means
(`GainToTopDeck`, `TopDeckFromHand`). This is the specified mechanism,
not a full shadow-mat simulation.

## Mechanics helpers (`mechanics.go`)

```go
func AttackBlocked(defender *Player) bool
```

True if `defender.Hand` contains `"moat"`, or `defender.CardsInPlay` or
`defender.DurationMat` contains `"lighthouse"`, `"guardian"`, or
`"champion"`. Pure string checks (no `MustCard`, nil defender ⇒ false).
Scope limits: a Moat in play, or those blockers only in hand, do not
block. Attack cards are expected to consult this for the opponent at the
start of their effect.

```go
var BoonDeckIDs []string // plug-in init()s append wiki Boon IDs
var HexDeckIDs  []string // plug-in init()s append wiki Hex IDs

func DrawBoon(p *Player, k *Kingdom) (string, bool)
func DrawHex(p *Player, k *Kingdom) (string, bool)
```

Each `Kingdom` lazily builds its Boon/Hex decks (`ensureBoonHexDecks`:
shuffled copies of the package vars, once per kingdom) on first draw.
Draw pops the front ID (top of deck, matching the `Deck` convention) and
returns false when the deck is empty or no IDs are registered. `p` is
currently unused (reserved). The Boon/Hex *cards* themselves are
registered by the plug-in phase; the engine only deals IDs. Shuffling
uses the global `math/rand` source (a Kingdom has no RNG) — determinism
of games that draw Boons/Hexes is a Wave-2 concern.

## Supply (`supply.go`)

`Kingdom` gains `Boons []string`, `Hexes []string`, `Landscapes []string`
(serialized), initialized empty by `NewKingdom`/`Initialize`.
`Landscapes` is unused this wave (Wave-2 landscapes agent).

## Tests

`internal/core/hooks_test.go` covers every mechanic above: treasure-full
preference, per-copy OnGain/OnTrash/OnBuy/OnDiscard/Cleanup firing with
nil-opponent safety, the hookDepth guard (including OnBuy→Gain
cross-guard), DurationMat retention across Cleanup and DurationEffect at
Turn start (with Villagers-ordering assertion), NightPhase (explicit
priority and compat fallback, no Action consumption), CallReserve
(`turn_start`/`after_action`, self-removal), Shadow shuffle partitioning
and deck-top play, AttackBlocked cases, DrawBoon/DrawHex (pop semantics,
exhaustion, nil kingdom), and OverpayCap. Tests temporarily swap hook
fields on existing registered cards and restore them via `t.Cleanup`
(no test cards are registered). Night/Reserve/Shadow cases use existing
registered cards (`guardian`, `guide`, `alley`) and skip if absent.

## Remaining for Wave 2

- **Landscape buy path:** buying Events/Projects (and Landmark/Way/
  Prophecy setup), using `EventBuyPriority`/`ProjectBuyPriority` and
  `Kingdom.Landscapes`. No engine path exists yet.
- **Kingdom selection / setup decks:** choosing 10 kingdom piles plus
  landscapes/boons/hexes/loot/prophecy per game; supply auto-add currently
  puts every registered card in every game.
- **Observer/reaction hooks:** triggers that fire on *other* players'
  cards (e.g. Watchtower-style "when you gain"), attack-reaction windows
  beyond the `AttackBlocked` heuristic, and proper Moat-in-hand choice.
- **Deterministic Boon/Hex shuffling:** thread a per-kingdom RNG (or a
  `Kingdom` seed) so `RunGame` stays deterministic once cards draw
  Boons/Hexes.
- **Faithful Shadow mat** instead of bottom-of-deck + deck-top heuristic.

## What plug-in (Phase 3) agents must do per hook

- `PlayTreasureFull`: set it instead of `PlayTreasure` when the treasure
  effect needs opponent/kingdom; nil-check both. Leave `PlayTreasure`
  set only as a deliberate fallback.
- `OnGainEffect` / `OnTrashEffect`: replace snapshot-checking code
  (e.g. Dark Ages trash synergies) with the hook; remember direct
  `kingdom.AddTrash`/`addToDiscard` calls bypass it — route through
  `TrashCardFromHand`/`Gain*` where the hook must fire. Always nil-check
  `opponent`.
- `OnBuyEffect`: for on-buy triggers (Empires); note it fires after
  `OverpayEffect`, and gains made inside it won't fire `OnGainEffect`
  (guard).
- `OnDiscardEffect`: for discard reactions (e.g. Faithful Hound);
  remember Cleanup's automatic discard doesn't fire it — only explicit
  `DiscardCardFromHand`/`DiscardHand`/`discardDownTo` do.
- `CleanupEffect`: for end-of-turn in-play effects; skip logic for
  duration-kept copies is automatic.
- `Duration` cards: in `PlayAction`, append the card ID to
  `owner.DurationMat`; implement `DurationEffect` for the start-of-next-
  turn part and remove the mat entry there when the duration ends.
- `Reserve` cards: implement `ReserveEffect` (remove own copy from
  `TavernMat` when called); ensure the played copy lands on `TavernMat`
  (existing Phase-1 approximations already append it — verify per card).
- `Night` cards: nothing special needed if approximations already set
  `PlayAction`; `NightPhase` now plays them for real. Strategies should
  list them in `NightPlayPriority` (or keep them in `ActionPlayPriority`
  for the fallback). Note they are no longer playable in the Action
  phase only if strategies stop listing them there — the fallback only
  applies in the Night phase.
- `Shadow` cards: nothing needed beyond types + `PlayAction`; shuffle
  partitioning and deck-top play are automatic. Strategies must include
  the card in `ActionPlayPriority` with a true condition for it to be
  deck-played.
- Attacks: call `AttackBlocked(opponent)` and skip the attack part when
  true.
- Fate/Doom: append wiki Boon/Hex IDs to `BoonDeckIDs`/`HexDeckIDs` in
  the card file's `init()`, register the Boon/Hex cards themselves, and
  use `DrawBoon`/`DrawHex` in Fate/Doom effects.
- Overpay cards (Guilds/Empires): set `owner.OverpayCap` in the effect
  that enables overpaying (heroes etc.) if a cap applies; 0 = legacy
  all-leftover behaviour.

## Wave 3 (mechanics coordinator)

Additive engine mechanics so the plug-in pass can wire the remaining
cards faithfully. No public signature changed; every new hook/field is
nil/zero-safe for existing cards. Shared code lives in `card.go`,
`player.go`, `observers.go` (new), `landscapes.go`, `supply.go`,
`game.go`, `hooks.go`. Tests: `internal/core/observers_test.go`
(same swap-and-restore style as `hooks_test.go`).

### Cleanup order (changed) and reset timing

`cleanup(opponent, kingdom)` now runs, in order:

1. **Traveller exchange** on the live `CardsInPlay` (unchanged).
2. **CleanupEffects** for the non-retained in-play copies (post-exchange
   IDs), with `GainedThisTurn`/`BoughtThisTurn` **still intact** —
   Hermit-style "bought/gained nothing this turn" checks work here.
   DurationMat retention counts are snapshotted before this step:
   exactly n of m ≥ n copies are retained and skip their CleanupEffect.
   Effects iterate that snapshot but may mutate the **live**
   `CardsInPlay`/`Hand`/`Deck`/`Discard` (remove their own copy to
   topdeck/exile/trash/return it to its pile).
3. **Reset** `GainedThisTurn`/`BoughtThisTurn` to nil.
4. **Discard** the live Hand, then the live `CardsInPlay` remainder
   minus the retained copies. Because step 4 reads the live list, a
   copy removed by its CleanupEffect does **not** also land in the
   discard pile (the Scheme/Island/Mining Village/Hermit/Stockpile
   duplication bug is fixed).
5. Draw 5; reset `Actions`/`Buys`/`Coins`/`MerchantBonus`/
   `CostReduction` and `NoBuyThisTurn`.

Every `Cleanup()` resets tracking, including `Initialize`'s (a fresh
player starts empty). The public `Cleanup()` (nil opponent/kingdom)
follows the same order; only the hook arguments differ. DurationMat
changes made *inside* a CleanupEffect do not affect this cleanup's
retention (counts were snapshotted in step 2).

### Observer (watch) hooks

New `Card` fields (`card.go`), signature
`func(owner, other *Player, kingdom *Kingdom, id string)`:

```go
WatchGainEffect  func(owner, other *Player, kingdom *Kingdom, gainedID string)
WatchTrashEffect func(owner, other *Player, kingdom *Kingdom, trashedID string)
WatchBuyEffect   func(owner, other *Player, kingdom *Kingdom, boughtID string)
```

`owner` is the **watcher** (owner of the watching card/project);
`other` is the **actor** who gained/trashed/bought. Dispatch is in
`observers.go` (`fireWatchGain`/`fireWatchTrash`/`fireWatchBuy`,
called from the central paths in `player.go`):

| Watch hook | Fires from | When |
|---|---|---|
| `WatchGainEffect` | `gainInternal`, `GainToHand`, `GainToTopDeck`, `GainToExile` | After the gained card's `OnGainEffect`, once per watcher per gain call (not per copy). Failed gains fire nothing. |
| `WatchTrashEffect` | `trashCardFromHand` (incl. `TrashUpToNCardsInHand`) | After `OnTrashEffect`. There is no central non-hand trash helper; direct `kingdom.AddTrash` calls in card files bypass watchers exactly as they bypass `OnTrashEffect` — route through `TrashCardFromHand` where the watcher must fire. |
| `WatchBuyEffect` | `PurchasePhase` buys | After the bought card's `OnBuyEffect`. |

Semantics (specified design decisions):

- **Zones scanned**, in order, for **both** players when the path knows
  both (buys, and gain/trash with a real opponent): `CardsInPlay`,
  `DurationMat`, `TavernMat`, `Hand`, owned `Projects`. Project IDs
  resolve to their Card's Watch fields. Hand IDs are visited sorted.
  Candidate watchers are **snapshotted before any hook runs**.
- **Dedup:** once per unique watched card ID per watcher per event,
  however many copies/zones the watcher holds it in. One `Gain(n)` call
  is one event (watchers fire once; `OnGainEffect` still fires per copy).
- **Shared landscapes vs per-player projects:** a landscape in
  `kingdom.Landscapes` whose card is not a Project (ally, prophecy,
  landmark, event, way) is a global rule with no owner, so its watcher
  fires **once with `owner == other == actor`**. Project landscapes
  fire only for their owner, via that player's `Projects` zone; a
  project nobody owns never fires.
- **Nil opponent:** standalone `GainToHand`/`GainToTopDeck`/
  `GainToExile`/`TrashCardFromHand` pass no opponent, so only the
  actor's zones are scanned and self-watches fire with
  `other == owner == actor`. A nil kingdom dispatches nothing.
- **Re-entrancy:** watchers share `Kingdom.hookDepth` with the `On*`
  hooks — while any `On*`/`Watch*` hook fires, nested `On*`/`Watch*`
  firings are skipped (the gain/trash/buy still happens).
- Only registered cards with a non-nil Watch field fire; unknown IDs
  in any zone are skipped without panicking.

### Turn-start, end-of-buy, and shuffle landscape steps

New `Card` fields `TurnStartEffect`, `EndOfBuyEffect`,
`OnShuffleEffect`, each `func(owner, opponent *Player, kingdom *Kingdom)`.
Helpers live in `landscapes.go` and iterate snapshots:

- **Turn start** (`Turn`, after DurationEffects, before
  `CallReserve("turn_start")`): each owned Project's `TurnStartEffect`,
  then each **activated** prophecy's `TurnStartEffect` with the current
  turn player as owner (prophecies are global; plug-in effects interpret
  `owner` as the turn player). Runs on every player's turn start once
  activated.
- **End of buy** (`PurchasePhase` end, via `endOfBuyPhase`): each owned
  Project's `EndOfBuyEffect`, then `CallReserve("end_of_buy", ...)`.
  Fires **exactly once per `PurchasePhase` call on every exit path**
  (debt-blocked, no-buy, nil priorities, normal). ReserveEffect
  implementations must switch on the trigger string and ignore triggers
  they do not handle (a full Turn now records `turn_start` and
  `end_of_buy`).
- **Shuffle** (`shuffle()`, after the merge/shuffle/Shadow partition):
  each owned Project's `OnShuffleEffect` (Star Chart pattern).
  `shuffle()` has no opponent/kingdom parameters, so `opponent` is nil
  and `kingdom` is the player's unexported `lastKingdom`, recorded at
  `Turn` start (`nil` outside Turn-driven play).

Updated `Turn` order:

```
TurnNumber++; lastKingdom recorded
NextTurnCards draw; NextTurnActions/Buys/Coins applied and cleared
Villagers -> Actions
DurationEffect per DurationMat entry (snapshot)
TurnStartEffect: owned Projects, then activated prophecies   (new)
CallReserve("turn_start")
ActionPhase / PlayTreasures
PurchasePhase (debt, coffers, favors, buys, overpay, OnBuy, WatchBuy,
               landscape buys, EndOfBuy + CallReserve("end_of_buy"))
NightPhase
Cleanup (order above)
```

### Favor spending

`PlayerPriorities.SpendFavors bool` (zero = off). In `PurchasePhase`,
right after the coffers conversion (before the debt/no-buy returns, so
spending a favor is not itself a "buy"): for each landscape in
`kingdom.Landscapes` whose card sets `FavorEffect`, if `p.Favors > 0`
spend 1 and call `FavorEffect(p, opponent, kingdom)` — once per ally
per PurchasePhase. Heuristic: real ally abilities vary in cost;
per-ally costs are deferred to the plug-in.

### Pile counters

`SupplyPile.Counter int` (`json:"counter"`, default 0), independent of
`Count`, with kingdom helpers in `supply.go`:

```go
func (k *Kingdom) AddPileCounter(id string, n int) bool // false: nil kingdom / no pile (landscapes never have piles); n may be negative, counter unclamped
func (k *Kingdom) PileCounter(id string) int            // 0: nil kingdom / no pile
```

For Farmers' Market/Temple/Wild Hunt gathering VP, Tax, and
landmark/VP pools: plug-in effects increment on play/gain and take/reset
via these helpers.

### Set-aside zone

```go
SetAside []string // on Player; Cards ownership unchanged by moves
func (p *Player) SetAsideFromHand(cardID string) bool // Hand -> SetAside
func (p *Player) TakeFromSetAside(cardID string) bool // SetAside -> Hand
```

Dedicated storage for durations expected to return (Gear, Archive,
Crypt, Haven), separate from `Exile` (cards exiled for the game/effect
as written). Nothing in Cleanup touches `SetAside`; a DurationEffect
typically takes the card back at turn start.

### Extra / skip turns and the no-buy contract

New `Player` fields: `ExtraTurns int`, `SkipNextTurn bool`,
`NoBuyThisTurn bool`, `PendingNoBuy bool`.

- `PurchasePhase` with `NoBuyThisTurn` buys no cards/events/projects.
  Debt payment, coffers conversion, favor spending, and the end-of-buy
  step still resolve. Cleanup clears `NoBuyThisTurn` at that turn's
  end.
- **PendingNoBuy:** a granter of an extra turn (Mission's EventEffect)
  sets `ExtraTurns++` **and** `PendingNoBuy = true` during the current
  turn. Because cleanup clears `NoBuyThisTurn` at the end of the
  *current* turn, the no-buy for the *extra* turn must ride in
  `PendingNoBuy`: when RunGame starts the extra turn it copies
  `NoBuyThisTurn = PendingNoBuy; PendingNoBuy = false` (extracted as
  `consumeExtraTurn` in `game.go`).
- `RunGame` now drives a turn queue instead of strict alternation,
  preserving `p1First` exactly when the new fields are unused and
  checking game-over after every Turn as before: if current has
  `SkipNextTurn`, clear it and pass to the other player **without
  calling Turn** (TurnNumber does not increase — favourable under the
  TurnNumber tie-break); after a Turn, if `consumeExtraTurn` takes a
  queued extra, the same player goes again (Turn() increments
  TurnNumber for extra turns just like ordinary ones).

### Plug-in checklist (gap-worklist categories unlocked)

- **on-gain hook** → `WatchGainEffect`/`OnGainEffect`: Port, Lost City,
  Messenger, Fortune, Forum, Emporium, Villa (gain part), Groundskeeper,
  Rocks (gain side), Charm, Empires Castles on-gain, Hovel, Death Cart
  (gain-2-Ruins), Blessed Village/Cursed Village/Skulk/Tracker on-gain,
  Hostelry/Livery horse gains, Duplicate (watch + reserve call).
- **on-trash hook (generic)** → `WatchTrashEffect` for other players'
  watchers and central `trashCardFromHand` for self effects: Dark Ages
  `darkagesOnTrash` triggers (Fortress, Rats, Cultist, Overgrown Estate,
  Feodum, Catacombs, Hunting Grounds, Squire, Sir Vander, Market Square
  reaction), Rocks/Crumbling Castle trash side, Counterfeit. Remember:
  direct `kingdom.AddTrash` still bypasses — route through
  `TrashCardFromHand` where triggers must fire.
- **on-buy hook** → `WatchBuyEffect`: Haunted Woods and Swamp Hag
  opponent-buy triggers via the opponent's DurationMat watcher.
  (Villa's buy-phase return to the Action phase is still deferred.)
- **discard-from-play / cleanup hook** → fixed CleanupEffect live
  remainder + intact tracking: Scheme, Island, Mining Village, Hermit
  (Madman exchange now sees real `BoughtThisTurn`), Stockpile/Merchant
  Camp topdecking, Spoils return-to-pile, Encampment set-aside-and-
  return at cleanup, Alchemist/Herbalist topdeck decisions at
  discard-from-play, Vampire's Bat exchange timing. (Play-time
  self-trash from `PlayAction` — Engineer, Small Castle — is a
  separate timing issue and remains for the plug-in to route around.)
- **end-of-buy hook** → `EndOfBuyEffect` + reserve `"end_of_buy"`:
  Wine Merchant's end-of-buy discard from the Tavern mat; project
  end-of-buy ongoing parts.
- **turn-start / shuffle landscape steps** → `TurnStartEffect`
  (project and activated-prophecy turn starts), `OnShuffleEffect`
  (Star Chart).
- **favor-spending route** → `SpendFavors` + `FavorEffect` (1 per ally
  per buy phase; per-ally costs deferred).
- **shared Gathering pile state** → pile counters: Farmers' Market,
  Temple, Wild Hunt accumulation; Tax/landmark pools via
  `PileCounter` reads in `LandmarkScore`.
- **set-aside zone** → Gear, Archive, Crypt, Haven (set aside at play,
  `TakeFromSetAside` in the DurationEffect).
- **extra turns** → Mission (`ExtraTurns` + `PendingNoBuy` in its
  EventEffect). Possession still also needs decision control and
  gain/trash redirection, which remain deferred Approximations.

## Wave 5 — choice policy

### Model

Mechanics enumerate the legal choices; **strategy decides** them;
the engine provides a reasonable **default policy** where no strategy
entry exists, overridable per card. Card effects therefore stop
hardcoding choice heuristics and instead call the policy methods in
`internal/core/choices.go` with the current heuristic expressed as the
default. With no strategy entries the defaults reproduce the previous
behaviour (see the exemplar migrations below).

New fields on `PlayerPriorities` (`player.go`, all zero-value
compatible; nil = no overrides, defaults apply everywhere):

```go
type ModeChoice struct { CardCondition; Mode string }
type AmountChoice struct { CardCondition; Amount int }

MayPriority    []CardCondition
ModePriority   []ModeChoice
AmountPriority []AmountChoice
```

(The wrapper structs live in `choices.go`; the field/type names above
are the contract the strategy JSON encoding is built against.)
Methods on `*Player` (`choices.go`), all nil-`Priorities`-safe (a nil
receiver also returns the default). Conditions are evaluated exactly
like the other priority lists, are passed the given
opponent/kingdom (conditions must nil-check them if they dereference
them), and a nil `Condition` counts as true:

```go
func (p *Player) MayDo(cardID string, opponent *Player, kingdom *Kingdom, defaultAllow bool) bool
func (p *Player) ChooseMode(cardID string, opponent *Player, kingdom *Kingdom, defaultMode string) string
func (p *Player) ChooseAmount(cardID string, opponent *Player, kingdom *Kingdom, max int, defaultAmount int) int
func (p *Player) TrashPickIsExplicit(cardID string, opponent *Player, kingdom *Kingdom) bool
```

Semantics:

- `MayDo`: the **first** `MayPriority` entry naming `cardID` decides —
  its Condition result is returned whatever it is. A deny rule is an
  entry whose condition is false in the states where you refuse; an
  allow rule is one whose condition is true where you accept. No
  entry ⇒ `defaultAllow`.
- `ChooseMode`: `ModePriority` entries for `cardID` in order; the
  first whose Condition is true wins (its `Mode` is returned). None ⇒
  `defaultMode`.
- `ChooseAmount`: first `AmountPriority` entry for `cardID` whose
  Condition is true wins, clamped to `[0, max]` (a negative `max` is
  treated as 0). None ⇒ `clamp(defaultAmount, 0, max)`.
- `TrashPickIsExplicit`: replicates `chooseTrashFromHand`'s
  resolution order for `beneficial=true` (`BeneficialTrashPriority`,
  falling back to `TrashPriority` only when the beneficial list is
  empty): the first entry with a copy in hand and a true Condition
  decides, and the result is whether that entry names `cardID`. It is
  therefore false for fallback (weakest-card) picks, for cards ranked
  behind an earlier matching entry, and for `MandatoryTrashPriority`
  entries (not consulted by the beneficial resolution). Exemplar
  gates use it to distinguish strategy-chosen picks from fallbacks.

### Exemplar migrations (behaviour-preserving by default)

- **Chapel** (`cards_base.go`): the hard junk loop became
  `amount = ChooseAmount("chapel", ..., 4, min(4, junkCount))`, where
  `junkCount` uses the old predicate (curse/estate/copper, Ruins,
  Shelter, Victory costing ≤$2), then trashes `amount` picks from
  `chooseTrashFromHand`. With no `AmountPriority` and the default
  junk-first trash priorities this is identical to before (junk only,
  up to 4; existing `TestChapelTrashesOnlyJunk` /
  `TestChapelTrashesNothingWithoutJunk` still pass). A strategy can
  now override the amount and have its ranked picks trashed even when
  they are not junk (e.g. `AmountPriority` chapel=4 with Province
  ranked first in `BeneficialTrashPriority` trashes the Province).
- **Forager** (`cards_darkages.go`, `darkagesChooseForagerTrash`): the
  trash gate is now junk/low-value (existing predicate) **or** an
  explicit strategy pick (`TrashPickIsExplicit`) **restricted to
  Treasure-type cards**. The Treasure restriction is load-bearing:
  the default beneficial trash list ranks Duchy/Province, and those
  Victory cards are not Treasures, so they are still never trashed by
  default (Copper is a Treasure but already junk). A strategy that
  ranks Gold first in its beneficial trash priorities opts into the
  payload mode: Forager trashes the Gold and pays coins per distinct
  Treasure in the trash, computed as before. Regression tests:
  gold-only hand ⇒ no trash; beneficial `[gold]` ⇒ Gold trashed,
  coins = distinct trashed Treasures; beneficial default list with
  Duchy/Province in hand ⇒ explicit pick exists but the guard blocks
  it. Tests: `internal/core/choices_test.go`.

### Migration checklist for Wave-5B plug-in agents

Recipe per decision point:

1. Inventory: `grep heuristic` in `cards_*.go`, plus the patterns
   grep misses — "may is always taken", fixed thresholds (e.g.
   Minion's `Coins < 5`), loops that always trash/discard a pick
   (e.g. Salvager, Vault's discard-down-to loop).
2. Classify: may-toggle → `MayDo`; either/or branch → `ChooseMode`;
   how-many → `ChooseAmount`; which-card → the existing
   buy/trash/discard priority lists (use `TrashPickIsExplicit` only
   for gated mandatory picks, Forager-style).
3. Extract the current heuristic into the default
   (`defaultAllow`/`defaultMode`/`defaultAmount` computed from the
   same state, in the same order relative to state mutations), then
   branch on the policy result. With nil new lists the behaviour must
   be bit-for-bit the old behaviour — add a regression test asserting
   the old outcome with no entries, plus an override test.
4. Document the mode strings you introduce in the card comment and
   reuse them consistently; the strategy encoding keys on
   `MayPriority`/`ModePriority`/`AmountPriority` entries by card ID.
5. Caveats: entries are keyed **only by card ID**, so a card with two
   sequential choices of the same kind (Count's two choices;
   Storeroom's two discard amounts) cannot use two independent
   `ChooseMode`/`ChooseAmount` calls — encode one combined decision,
   or leave the second choice on its default and say so. Query the
   policy on the **deciding** player (for reactions/watchers that is
   the watcher, not the actor).

Representative decision points (IDs verified against the card files;
this is an inventory starting point, not exhaustive):

- **May toggles** — `MayDo(card, opponent, kingdom, <current always-take/heuristic bool>)`:
  Adventures Reserve calls `ratcatcher`, `guide`, `coin_of_the_realm`,
  `duplicate`, `transmogrify` (all "always call" today); Guilds
  `plaza` (discard a Treasure for +1 Coffers — may gate plus the
  existing cheap-Treasure pick as default); Hinterlands `stables`
  (discard a Treasure to draw); Seaside `salvager` (may trash for
  coins; default true preserves today's always-trash); Menagerie
  `wayfarer` (may gain a Silver); Nocturne `pixie` (may trash itself,
  today gated on `totalInHand >= 4`); Dark Ages `ironmonger` (may
  discard the revealed card).
- **Mode choices** — `ChooseMode(card, opponent, kingdom, <current heuristic branch as mode string>)`:
  Dark Ages `count` (two choices — see caveat), `graverobber`
  (gain-from-trash vs trash-and-gain), `squire` on-trash
  Actions/Buys/Silver; Intrigue `minion` (money vs discard-and-attack,
  default from `Coins < 5`); Hinterlands `develop` (which of the
  +$1/−$1 gains goes on top); Menagerie `barge` and `village_green`
  (now vs next turn, defaults hand ≥6 / hand ≤2 defer); Empires
  `wild_hunt` (cash-in heuristic), `charm` (always first mode today);
  Adventures `amulet` (next-turn branch never chosen today) —
  duration/next-turn choices should route through the same call at
  the deferred decision point where one exists.
- **Amount choices** — `ChooseAmount(card, opponent, kingdom, max, <current count>)`,
  then loop that many existing picks: Base `chapel` (done); Dark Ages
  `storeroom` (discard-for-draw and discard-for-coins counts — two
  amounts, see caveat); Seaside `warehouse` (discard count, max 3,
  default 3); Prosperity `vault` (discard any number, default = the
  current discard-down-to-3 count); Adventures `artificer` (discard
  up to 3); Guilds `butcher` (Coffers spend amount, today spend all).
  Guilds/Empires overpay amounts (`stonemason`, `doctor`,
  `masterpiece`, `herald`) are decided in `PurchasePhase`, not in a
  `PlayAction`, and need their own wiring if migrated.
- **Reaction toggles** — `MayDo(<reaction card>, <watcher>, <actor>, kingdom, true)`
  checked on the reacting player before the reaction card is
  consumed from hand: Dark Ages `beggar` (`darkagesBeggarReaction`,
  always taken), `market_square` (`WatchTrashEffect` /
  `darkagesMarketSquareReaction`, always taken); Menagerie
  `falconer` (`WatchGainEffect`, always played from hand),
  `village_green` discard reaction (always taken; the same card's
  now/next mode choice above uses `ModePriority`, a different list,
  so both can coexist), `black_cat` defender reaction.
- **Gated mandatory picks** (Forager pattern): Dark Ages `hermit`
  (trash-a-card step, junk-first today — a pick decision, not a may;
  gate only if a no-trash strategy option is wanted), `death_cart`
  (trash another Action). Naming choices (Dark Ages `sage`,
  `rebuild`, `mystic`; Guilds `journeyman`, `doctor`) and
  gain-priority picks (e.g. Rising Sun `receive_tribute`) have **no**
  Wave-5 API — they stay heuristics or await a future named-card /
  gain-choice policy; do not force them into `ChooseMode`.

## Ordered piles (Knights / Ruins / Loot / split piles)

`internal/core/ordered.go`. Real Dominion groups several card IDs into
one supply pile whose contents are ordered: only the top card (or, for
split piles, the top segment) is buyable/gainable. The deferred note in
`setup.go` is now implemented as an opt-in post-construction step —
`NewKingdom` behaviour is unchanged (every card its own pile) until a
caller opts in, so all pre-existing tests/callers are unaffected.

### Model

```go
OrderedQueues map[string][]string `json:"ordered_queues"` // Kingdom field, supply.go
// groupID -> queue; FRONT = index 0 = top = only buyable/gainable card
```

Queued groups have **no `Supply` entries** (Init removes the member
piles); availability and stock come from the queue:

```go
func (k *Kingdom) InitOrderedPiles(rng *rand.Rand)  // build queues from surviving piles
func (k *Kingdom) PileAvailable(id string) bool     // Supply Count>0, or queue front == id
func (k *Kingdom) PileCountFor(id string) int       // Supply count, or copies of id left in its queue
```

`PileCount` (setup.go) is unchanged and reads `Supply` only — Baker/
Importer setup checks in `RunGame` are unaffected (they are not queued
cards). `PileCountFor` counts remaining copies anywhere in the queue
(a buried card can have stock > 0 while unavailable); `PileAvailable`
is the eligibility gate. Queue membership is static for the whole
game and **wins over any stray Supply pile** for the same ID (e.g. the
lazy pile recreation in `plunderGainLoot` when no queue exists, or
manual test piles): a queued card is available only at the front.

An emptied queue stays in the map as an empty slice (tombstone, not
deleted — deliberate deviation, see below). Emptying a queue counts as
exactly ONE empty pile toward the 3-pile end condition (decrement
fires once, on the transition to empty; later removals fail the front
check). Emptying only the top segment of a split pile does not count.

### Group formation rules (`InitOrderedPiles`)

A group forms only from piles **present in `Supply` at init time**,
with real pile sizes regardless of auto-supply counts (10). Groups
already present are skipped, so a second call is a no-op.

| Group key | Members (present in Supply) | Queue | Shuffled |
|---|---|---|---|
| `"knights"` | every Knight pile (all `IsKnightCard` IDs) | 1 copy each (10) | yes |
| `"ruins"` | every `RuinsPileIDs` pile | 10 copies each (50) | yes |
| `"loot"` | every Plunder Loot pile (`plunderLootIDs`) | 2 copies each (30) | yes |
| top card ID (`"catapult"`, `"encampment"`, `"gladiator"`, `"patrician"`, `"settlers"`) | BOTH halves of the split pair | `[top×5, bottom×5]` | no (fixed order) |

Split pairs (top = cheaper card first, verified in
`cards_empires.go`): catapult/rocks, encampment/plunder,
gladiator/fortune, patrician/emporium, settlers/bustling_village.
Note Empires `plunder` (the split bottom) is unrelated to the Loot
queue. Shuffling uses the passed `rng` (Knights, then Ruins, then
Loot, in that order); a nil `rng` keeps the deterministic base order
(sorted IDs, copies grouped) — split queues are never shuffled. A
split pile with only one half selected/in Supply stays a normal pile.

Consequence of presence-based formation: kingdom *selection* still
treats both split halves as separate selectable slots (both can be
selected, using 2 of the 10 slots; a single half selected gets a
normal 10-copy pile). Faithful one-slot selection is not modelled.

### Removal and availability integration

- `Kingdom.RemoveFromSupply` (supply.go): queued membership is checked
  first — the card must be the queue front with at least `n`
  *consecutive* front copies; those pop. Buried cards and over-runs
  fail atomically. Non-queued IDs use the unchanged Supply path.
  (Gladiator's self-trash from Supply now works through the queue:
  it pops the front Gladiator, uncovering Fortune at 5.)
- `Player.PurchasePhase` and `Player.chooseBuyUpToCost` (player.go):
  `pile != nil && pile.Count > 0` replaced by `kingdom.PileAvailable(id)`.
- `gainByExactCost` (mechanics.go) and the common pickers
  `ChooseGainUpToCost` / `ChooseGainExactCost` (common.go, priority
  phase + fallback): candidates are Supply IDs **union queue fronts**
  (`Kingdom.candidateSupplyIDs`), gated by `PileAvailable`. A priority
  entry naming a buried card (e.g. a specific non-front Knight)
  simply never hits — strategies cannot choose which Knight/Ruin/Loot
  is on top, matching the physical game.
- `plunderGainLoot` (cards_plunder.go): when a `"loot"` queue exists
  (including as an exhausted tombstone) it gains the front card and
  never falls through to the legacy lazy per-type piles — that
  fall-through is why tombstones are kept instead of deleting emptied
  queues (deleting would resurrect a fresh 30-card lazy Loot pile
  after the real one emptied). With no queue, legacy behaviour is
  unchanged, including its empty-pile neutralization per Loot type.
  `darkagesGainRuins` needs no change: its rotation tries every Ruins
  ID, so it lands exactly the queue front(s).

### Setup order in `RunGame`

`RestrictToKingdom` → `InitOrderedPiles(rand.New(rand.NewSource(seed ^ 0x0dd0)))`
→ `selectLandscapesForGame` (game.go). Restrict must run first: it
keeps all Knight piles when a Knight is selected, Spoils+Ruins when a
Looter is selected, and both split halves when both are selected, and
Init then collapses whatever survived. `RestrictToKingdom` itself is
unchanged. Note the Loot caveat: Restrict keeps Loot piles only when
listed in selected/extras, so in a default `RunGame` no Loot queue
forms and `plunderGainLoot`'s lazy piles apply as before; pass the
Loot IDs in extras (or call Init on an unrestrict­ed kingdom) to get
the grouped queue.

### Known blind spots / caveats

- **Strategy `CountInSupply` reads `k.Supply` directly**
  (`internal/strategy/schema.go`) and therefore reads 0 for queued
  cards (all Knights/Ruins/Loot and both split halves). Conditions on
  those piles' stock are blind; use engine-side `PileCountFor` if a
  future condition needs it. Accepted for now.
- Card-file helpers that read `kingdom.Supply[id]` directly (several
  `cards_*.go` gain pickers) do not see queue fronts; only the central
  paths above were wired. Sweep those helpers onto `PileAvailable`/
  `candidateSupplyIDs` opportunistically.
- `emptyPileCount` (mechanics.go, per-empty-pile effects such as City)
  counts Supply piles only; an emptied queue is deleted from Supply's
  perspective and does not count there (it does count once toward the
  3-pile game end via `EmptyPilesTo`).
- **Divine Wind** (`risingsunDivineWind`) re-deals only `Supply` piles:
  it does not clear or rebuild `OrderedQueues`, and it re-adds Knight
  piles as individual Supply piles when the Knights slot is re-dealt.
  Queue membership still wins in `PileAvailable`/`RemoveFromSupply`,
  so a stale queue can shadow the re-dealt piles. Re-deal handling for
  queues is deferred (needs a Divine Wind rework in cards_risingsun.go).
- Young Witch's Bane remains unmodelled (see setup.go deferred note);
  queues do not change that.
- `selectLandscapesForGame`'s Omen/Attack supply scans read `Supply`
  only, so a kingdom whose only Attack piles are the Knights queue may
  get an extra Attack pile added for Approaching Army. Harmless but
  noteworthy.

Tests: `internal/core/ordered_test.go` (formation from full supply and
from Restrict, front-only availability/gain for all four group kinds,
split top-segment gating, empty-queue-counts-once, PurchasePhase and
gain-picker integration, nil-rng determinism, idempotent re-init,
no-init legacy behaviour, RunGame smoke on a Knights seed).

## Supply consistency sweep + setup completion (coordinator pass)

Closes the remaining setup/supply gaps left by the ordered-piles
landing. New tests: `internal/core/setup_consistency_test.go`. No
existing test needed changes: `KingdomPileIDs` shrinkage (split
bottoms) and Divine Wind's bottom-pile addition broke no pinned
expectations (checked across the full suite).

### 1. Supply-direct readers swept onto the ordered helpers

Every `\.Supply\[` availability/count read in `internal/core`
(`cards_*.go`, `mechanics.go`, `common.go`, `player.go`) was
classified. Availability reads now use `Kingdom.PileAvailable`
(front-only for queued cards — never `PileCountFor`, which counts
buried copies); pile enumeration for gain/buy pickers now uses
`Kingdom.candidateSupplyIDs()` (Supply IDs ∪ queue fronts, sorted)
instead of ranging `Supply`. Kingdoms without queues behave
identically (helpers fall back to `Supply`), which the full suite
proves. Two new unexported helpers in `ordered.go` support the
sweep: `pileIsEmpty(id)` (queue-aware "pile exists and is empty":
whole queue empty for split piles, not just the top segment) and
`clearOrderedGroup(group)` (deletes a queue incl. tombstone so
`InitOrderedPiles` can rebuild it; see Divine Wind below).

Changed sites (by file / function):

- `cards_adventures.go` — `adventuresBestTreasure`: gold/silver/
  copper prefs and the highest-cost-Treasure fallback enumeration.
- `cards_allies.go` — `alliesCheaperSharingTypeCard` (Barbarian)
  priority + fallback; `alliesGainCheaperNonVictory` eligibility +
  fallback; Swap's gain picker (priority + fallback); Acolyte's
  Augur gain (priority + fallback).
- `cards_cornucopia.go` — Jester's gain-copy-if-available check.
- `cards_empires.go` — Wild Hunt's Estate mode check; Sprawling
  Castle's Duchy check; `empiresCheapestCastle`;
  `empiresBestSupplyAction` eligibility + fallback ID list;
  Salt the Earth's most-expensive-Victory enumeration; Tower's
  empty-pile test (now `pileIsEmpty`).
- `cards_intrigue.go` — Lurker's trash-from-supply pick. Side
  effect: iterating sorted candidates makes the pick deterministic
  (it used to range the Supply map).
- `cards_menagerie_expansion.go` — `menagerieChooseExileFromSupply`
  (silver/gold prefs + fallback), `menagerieChooseActionFromSupply`
  (priority + fallback), Populate (snapshot of candidate piles
  before gaining, so a queue contributes only its front once).
- `cards_nocturne.go` — Locusts Hex's cheaper-sharing-type gain
  enumeration; Exorcist's spirit gain; Tragic Hero's
  gold/silver/copper fallback.
- `cards_plunder.go` — `plunderChooseTreasureGain` and
  `plunderChooseActionGain` (priority + fallback; their explicit
  Loot exclusion is unchanged); Cabin Boy's `durationAvailable` +
  fallback; Search's pile-emptying watcher (now `pileIsEmpty`, so a
  split top-segment emptying does not fire it); Tools' gain check.
- `cards_risingsun.go` — `risingsunGainMoreThanCoin` (Change) fallback
  enumeration; `risingsunGainActionToHand` (Kind Emperor) priority +
  fallback; Kitsune's silver-availability check; Receive Tribute's
  Action candidate enumeration.
- `cards_seaside.go` — Ambassador's return-to-pile write only gained
  a nil-pile guard (see Kept).

New/changed fallback enumerations also gained an `IsCard` guard
where the old code called `MustCard` on raw Supply IDs; identical
on registered piles, panic-safe on manual piles.

Kept sites (raw pile reads/writes are semantically required):

- Return-to-pile writes: Swap (`pile.Count++` / create pile Count
  1), Madman (`cards_darkages.go`), Snake Witch
  (`cards_risingsun.go`), Ambassador (`cards_seaside.go`, now
  nil-guarded — a returned queued card has no pile and the copy
  vanishes rather than panicking). Queue membership still wins
  over any stray pile these create.
- Counter-destination pickers/seeding (counters live on
  `SupplyPile`; queued piles have none, so these pickers must only
  choose real piles): Family of Inventors' token pick
  (`cards_allies.go`), `empiresTaxChosenPile` and both
  `empiresTaxSeed` loops (`cards_empires.go`).
- `plunderGainLoot`'s lazy per-type Loot piles (`cards_plunder.go`):
  only reached when no `"loot"` queue exists (queue path unchanged
  above it); the lazy creation/count logic is its semantics.
- `risingsunDivineWindSeed`'s Count/Counter mixing (now also mixes
  queue group keys + contents, sorted — seed unchanged for
  queue-less kingdoms) and `risingsunDivineWind`'s prune/add
  construction loops.
- `emptyPileCount` (`mechanics.go`): already queue-aware (Supply
  piles at Count ≤ 0 plus empty queues); no `PileCountFor`
  equivalent can distinguish "absent" from "empty".
- `SortedSupplyIDs` (`common.go`): its contract is *every* pile ID
  including empty piles; gainable-candidate enumeration uses
  `candidateSupplyIDs` directly at the rewired sites.
- `player.go`: no `.Supply[` sites existed (`PurchasePhase` and
  `chooseBuyUpToCost` already used `PileAvailable`).
  `PileCount(id) > 0` sites that remain (Baker/Importer setup
  bonuses, `InitializeVariant` heirloom/shelter gains) read
  non-queued piles only and are unchanged.

### 2. Divine Wind queue rebuild (`cards_risingsun.go`)

`risingsunDivineWind` now handles queued kingdoms. On a kingdom
that ever built queues (`len(OrderedQueues) > 0` at activation):

- Before re-init, the affected groups are cleared via
  `clearOrderedGroup`: `"knights"` and every split-pile group
  (tombstones included — clearing is the force-reinit path, since
  `InitOrderedPiles` skips groups already in the map). A cleared
  tombstone restores its `EmptyPilesTo` slot like any deleted
  empty slot.
- The re-deal adds split bottom piles alongside selected tops
  (mirroring Restrict), and re-added Knight piles are then
  collapsed by a re-run of `InitOrderedPiles` seeded
  `dwSeed^0x0dd0` (the RunGame order-seed shape).
- `"ruins"` and `"loot"` queues are *not* cleared: those piles stay
  per the wiki FAQ, so part-drained queues stay part-drained and
  no fresh Ruins piles are added while a ruins queue exists (they
  would be stray shadowed piles). With no ruins queue, the usual
  add-if-missing piles form a fresh queue on re-init.
- The stale `Kingdom.BaneID` is cleared with the pruned Bane pile
  (new piles' printed Setup, Bane included, still not run).

Queue-less kingdoms keep the legacy per-card behaviour bit-for-bit
(opt-in model unchanged). Tests assert full queue/Supply
consistency after activation (fresh and tombstone cases) and
identical deals for identical pre-activation states.

### 3. Heirloom + Shelter setup in RunGame (`game.go`/`setup.go`)

New ID lists in `setup.go`: `NocturneKingdomIDs` (33, incl.
werewolf; heirlooms/extras excluded), `DarkAgeKingdomIDs` (34;
knights/ruins/shelters/spoils/madman/mercenary excluded),
`HeirloomPileIDs` (7), `ShelterPileIDs` (3).

`setupStartingDecks(k, seed, p1, p2)` (called by RunGame after
Restrict → Bane → InitOrderedPiles → landscapes, before play;
tests call it directly) detects presence from the
post-Restrict supply/queues (`PileCountFor > 0`, Bane pile
excluded) and applies the rules. Real Dominion setup choices are
players' choices; here they are randomized in-sim, seeded:

- Any Nocturne pile ∈ kingdom → seeded Heirloom pick
  (`seed^0x48454952` over `HeirloomPileIDs`); its pile is topped
  up to ≥14 copies (2×7; Restrict pruned the NonSupply pile, so it
  is re-added at 14 when missing/short) and both players use
  `InitializeVariant(k, heirloom, shelters)`.
- Any Dark Ages pile ∈ kingdom **and** a seeded flip
  (`seed^0x51E175`, 50%) → all three Shelters replace the starting
  Estates; each shelter pile is topped up to ≥2 copies (2×1) when
  missing/short.
- Neither → plain `Initialize` (unchanged behaviour). Shelters
  without an Heirloom use `InitializeVariant(k, "", shelters)`.

`EmptyPilesTo`/`GameState` are snapshotted around the variant
gains and restored: the setup takes exactly empty the topped-up
piles (14−14, 2−2), and a starting-deck take must not end the game
(plain `Initialize` likewise bypasses the Estate pile). Caveat:
the emptied heirloom/shelter piles then sit at Count 0, so
`emptyPileCount`-based effects (City-style) count them as empty
piles from turn 1. Presence detection caveat: a pile added by
`selectLandscapesForGame` (Approaching Army's fallback Attack
pile) also counts as "in the kingdom" for these heuristics.

### 4. Young Witch Bane (`game.go`, `Kingdom.BaneID` in `supply.go`)

`setupYoungWitchBane(k, seed, selected)` runs in RunGame after
Restrict and before `InitOrderedPiles`. When
`PileCount("young_witch") > 0`, candidates are the
`KingdomPileIDs()` costing $2/$3 outside the selected set (Basics,
potion, NonSupply piles, landscapes and split bottoms already
excluded by the pool), picked seeded (`seed^0xBA3E`, sorted pool);
the pick gets `addSupply(bane, 10)` and `Kingdom.BaneID`
(`json:"bane_id"`) records it. Young Witch's effect is unchanged —
the Bane is only the extra buyable pile + record (the real
"cannot buy the Bane" clause is not enforced). Caveats: a split
top picked as Bane stays a normal pile (bottom pruned, so no
queue); Bane picks whose required extras exist in real setup
(page/peasant stages, hermit→Madman, urchin→Mercenary) do not get
those extras added.

### 5. Split piles occupy one selection slot (`setup.go`)

`KingdomPileIDs()` now excludes the five split bottoms
(`splitBottomPileIDs`: rocks, plunder, fortune, emporium,
bustling_village — synced to `splitPilePairs` in `ordered.go` and
test-checked); only each pair's top card is selectable.
`RestrictToKingdom` keeps the bottom pile as a required extra
(whenever the top is in selected ∪ extras), so `InitOrderedPiles`
forms the `[top×5, bottom×5]` queue. A bottom listed directly
(legacy/manual selections) is still kept as an effective ID and
stays a normal single pile without its top.

### Remaining caveats

- Strategy `CountInSupply` (`internal/strategy/schema.go`, not
  touched here) now reads `Kingdom.PileCountFor` centrally, so it
  is queue-aware: queued cards report copies remaining *anywhere*
  in their queue, buried included (availability is still
  front-only via `PileAvailable`).
- Counter-bearing piles on queued groups (Tax Debt, Family of
  Inventors tokens, return-to-pile writes) remain Supply-only by
  design; see Kept sites above.
- `setup.go`'s Walkthrough header deferrals for split piles/Bane
  are updated to point at the implementations; Knights/Ruins/Loot
  queue notes there predate `ordered.go` and are superseded by the
  Ordered piles section above.

## Wave 6 — Traits, WatchDiscard/WatchPlay, Capitalism, Fleet, States

Shared files only (`card.go`, `player.go`, `supply.go`, `game.go`,
`observers.go`, `mechanics.go`, `landscapes.go`, plus the two
one-line exclusions the spec's own items require: `types.go`
`CardTypeTrait`, `common.go` gain pickers, and `setup.go`
`KingdomPileIDs` landscape exclusion). No `cards_*.go`, strategy, or
cmd edits. Tests: `internal/core/wave6_test.go`.

### Traits (Plunder)

Trait cards are landscape-like setup cards registered by the plug-in
pass with the new `CardTypeTrait` (`types.go`: `CardTypeTrait =
"Trait"`). They are **not** Kingdom cards, never bought/gained, and
never enter `Kingdom.Landscapes`: `Kingdom.Initialize` (supply.go)
and `KingdomPileIDs` (setup.go) both skip Trait-typed cards, so they
get no supply pile and no selection slot. The attachment for a game
is recorded on the kingdom:

```go
Traits map[string]string `json:"traits"` // Kingdom field, pileID -> traitID

func (k *Kingdom) TraitOf(pileID string) (string, bool) // normalized lookup
func (k *Kingdom) EffectiveCost(cardID string) int     // printed Cost + trait mod
```

New `Card` fields live on the **trait** card, not the pile card:

```go
TraitCostMod    int // added to the coin cost of the pile this trait is on
TraitGainEffect func(owner, opponent *Player, kingdom *Kingdom, gainedID string)
TraitBuyEffect  func(owner, opponent *Player, kingdom *Kingdom, boughtID string)
```

**Cost semantics.** `EffectiveCost` = printed `Cost` +
`TraitCostMod` of the pile's trait, clamped at ≥0 (wiki Cheap FAQ:
"Costs can't go below [0]"). No trait (or an unregistered trait ID)
means the printed cost; an unknown card ID returns 0; a nil kingdom
returns the printed cost. The modifier applies to the **coin cost
only** — `PotionCost`/`DebtCost` are never adjusted (Cheap FAQ: "It
doesn't reduce non-[] like [P] and [D]"), and setup-time cost uses
(Young Witch's Bane $2/$3 pick) still read printed `Cost` — traits
are assigned after Bane selection anyway (Cheap FAQ: "does not apply
during setup").

Wired cost paths (all compare against `EffectiveCost` instead of raw
`Cost`; identical behaviour with no traits attached):

- `PurchasePhase` card buys: `cost = max(0, EffectiveCost(id) -
  p.CostReduction)`, potion/debt untouched.
- `chooseBuyUpToCost` (player.go), `ChooseGainUpToCost`
  (common.go; priority phase **and** highest/lowest fallback ranking),
  `ChooseGainExactCost` (common.go), `gainByExactCost` (mechanics.go).
- **Not** wired: cost arithmetic inside `cards_*.go` effects that
  read printed `Cost` directly (e.g. "trash a card, gain one costing
  $X more" limits computed from the trashed card's printed cost).
  The central pickers honour traits; local limit computations remain
  printed-cost based. Plug-in sweep item, not a silent gap.

**Firing.** `fireTraitGain`/`fireTraitBuy` (supply.go) follow the
`fireOnGain`/`fireOnBuy` pattern in hooks.go: `hookDepth`-guarded
(nested trait/on/watch firings suppressed while any such hook runs;
the gain/buy itself still lands), unregistered trait / nil effect
fires nothing.

- `TraitGainEffect`: from `gainInternal` and `GainToHand`/
  `GainToTopDeck`/`GainToExile`, after `OnGainEffect` and
  `WatchGainEffect`, **once per gained copy** (like `OnGainEffect`;
  Rich gaining 2 copies gains 2 Silvers). `opponent` is nil on the
  standalone Gain* paths, real on buys.
- `TraitBuyEffect`: from `PurchasePhase`, after `OnBuyEffect` and
  `WatchBuyEffect`, once per buy. A buy therefore fires both
  TraitGain (via its gain) and TraitBuy — distinct events. Note for
  the plug-in: none of the 15 current Plunder traits is buy-triggered
  by its printed text in the wiki cache (Pious is gain-triggered);
  `TraitBuyEffect` is spec'd API for completeness/future traits.

**Assignment** (`selectTraitsForGame(k, seed)` in game.go; RunGame
order: `RestrictToKingdom` → Bane → `InitOrderedPiles` →
**selectTraitsForGame** → `selectLandscapesForGame`).

> Deviation from the Wave-6 spec's fallback assignment
> (trait-per-pile): the wiki cache **was** available
> (`.wiki-cache/modules/Module_Trait.txt` — singular, not
> `Module_Traits.txt`; FAQ verified). The wiki rule is: "pick a
> random Treasure or Action from the dealt-out Kingdom cards... do
> not put two Traits on the same pile", traits only on Kingdom cards
> (not Silver/Ruins), and preparation recommends at most 2 landscape
> cards (Events+Traits+Landmarks+Projects+Ways) per game. Assigning
> one trait to every pile (the fallback) would put all 15 traits in
> play in every game; instead this engine attaches **at most 2**,
> each on a distinct eligible pile (this engine already forces
> landscapes into every game — see `selectLandscapesForGame`).

- Pool: every registered `CardTypeTrait` card (sorted), shuffled
  seeded `seed^0x7a17`. None registered yet → no-op.
- Piles: distinct IDs available at setup (`candidateSupplyIDs` =
  Supply keys ∪ ordered-queue fronts) minus Basics
  (copper/silver/gold/platinum/estate/duchy/province/colony/curse),
  potion, the Bane pile, `NonSupplyPileIDs`, and Ruins/Shelter/Loot
  cards, keeping only Action-or-Treasure cards. Piles are shuffled
  with the same RNG stream (after the trait shuffle) and paired in
  order; deterministic per seed. Calling it on an already-traited
  kingdom is a no-op.
- Split piles: the trait is recorded under **both** halves (wiki:
  "A Trait on a split pile affects all of those different cards"),
  so the bottom half carries it from the start — the spec's
  "top-only" simplification was not needed.
- Shuffled queues (Knights): only the setup-time front card ID can
  be traited (Ruins/Loot fronts are excluded); the trait then applies
  to that one Knight only. Documented approximation.

### WatchDiscard + WatchPlay (observer hooks)

Two new `Card` fields, dispatched by `fireWatchDiscard` /
`fireWatchPlay` in observers.go through the shared `fireWatch`
machinery (same zones — `CardsInPlay`, `DurationMat`, `TavernMat`,
sorted `Hand`, owned `Projects`, for both players when the path knows
both; shared-landscape `owner == other == actor` rule; dedup once per
unique watched ID per watcher per event; candidates snapshotted;
shared `hookDepth` guard):

```go
WatchDiscardEffect func(owner, other *Player, kingdom *Kingdom, discardedID string)
WatchPlayEffect    func(owner, other *Player, kingdom *Kingdom, playedID string)
```

- **WatchDiscard** fires from `discardCardFromHand` (after
  `OnDiscardEffect`, once per discard call — so `discardDownTo` and
  `DiscardJunkUpTo` fire per discarded card) and from `DiscardHand`
  (once per distinct card ID in the discarded hand). `DiscardHand`
  has no opponent parameter, so only the actor's zones are scanned
  there, and its kingdom is `p.lastKingdom` (nil outside Turn-driven
  play → dispatches nothing, like all nil-kingdom watch paths).
  Cleanup's automatic discard does not fire it. It fires **after**
  the copies are in the discard pile: a Trader-style replacement
  ("gain Silvers *instead*") cannot be expressed post-hoc — Trader
  remains a `WatchGainEffect` exchange (see checklist).
- **WatchPlay** fires from `PlayActionFromHand` and shadow-from-deck
  plays via the shared `noteActionPlayed` helper, in this exact
  order: (1) set `Player.FirstActionPlayedID` if still empty,
  (2) fire watchers, (3) `CallReserve("after_action")`. At fire time
  the played card is already in `CardsInPlay` (self-watches on the
  played card work, e.g. Inspiring/Reckless traits), and a `Projects`
  watcher (Citadel) sees the updated `FirstActionPlayedID`. Night
  plays (`PlayNightFromHand`) and Capitalism buy-phase plays do
  **not** fire it and do not set `FirstActionPlayedID` (documented
  deviation from the real Citadel FAQ, which counts a Capitalism
  first play; revisit only if the plug-in wants it).

`FirstActionPlayedID string` (Player) is reset at `Turn` start and
in cleanup (step 5). **Citadel replay guidance:** the watcher should
replay by invoking the played card's `PlayAction` directly, guarded
by `playedID == owner.FirstActionPlayedID` plus its own once-flag —
not via `PlayActionFromHand` (which would consume an Action and
recurse into watchers). Duration replays (a second `DurationMat`
entry) are the played card's own plug-in concern.

### Capitalism

New `Card.HasCoinInText bool` — set by the plug-in per card from the
wiki module text (the Capitalism FAQ: "a card must have a +[]
amount in its text, not just a [] amount").

`PlayTreasures` now: (1) plays normal treasures by priority as
before (now nil-`Priorities`-guarded — previously a nil Priorities
panicked here); (2) if `p.HasProject("capitalism")`, plays every
Action card in hand with `HasCoinInText` **as a Treasure**:
alphabetical by card ID (`SortedHandIDs` snapshot taken at loop
start), every copy, via `playAsTreasure(cardID, n, opponent,
kingdom)`. `playAsTreasure` bypasses the Treasure-type check,
requires `HasCoinInText` + the project + an Action card that is not
already a Treasure, invokes `PlayAction` once per copy (the printed
+$ comes from the card's normal play effect — real Capitalism plays
the card), then moves hand → `CardsInPlay`. No Action is consumed,
no treasure-coin bonus beyond the effect, no WatchPlay /
`FirstActionPlayedID` bookkeeping, and Envious (below) does not
apply (these are not Silver/Gold plays). Cards drawn into hand by an
earlier Capitalism play are not in the snapshot and wait. Real
Capitalism also makes those cards Treasures for *other* interactions
(Treasurer trashing your Improve, etc.) — not modelled; the
buy-phase play path above is the engine support.

### Fleet

`RunGame`: when the main loop ends with `GameState == GameOver`
(normal end conditions, not the 1000-turn safeguard), before the VP
comparison each `fleet` owner takes one extra turn. Order and
eligibility come from the extracted helper:

```go
func fleetExtraTurns(p1, p2, justMoved *Player, fleeted map[*Player]bool) []*Player
```

Candidates are ordered `[player who did NOT just move, just-moved]`
(wiki FAQ: "extra turns go in order starting with the next player
after the one that just took a turn"), filtered by
`HasProject("fleet") && !fleeted[p]`. The taker list is snapshotted
once, before any Fleet turn (buying Fleet during a Fleet turn earns
no Fleet turn — wiki FAQ). Each taker plays their ordinary
`Turn(other, kingdom)`; a pending `SkipNextTurn` consumes (drops)
that Fleet turn; `ExtraTurns` granted during a Fleet turn are taken
immediately after it via `consumeExtraTurn` (FAQ: other extra turns
can happen in-between). `GameState` changes during Fleet turns are
ignored — the game is over and VP decides. Pre-existing behaviour
kept: an `ExtraTurns` queued on the game-ending turn itself is
dropped by the loop's GameOver break before `consumeExtraTurn` is
consulted (unchanged by this wave).

### Nocturne states

New `Player` fields `Deluded`, `Envious`, `Miserable`,
`TwiceMiserable`, `LostInTheWoods bool`, plus a setter for plug-in
Hex/state effects:

```go
func (p *Player) GainState(stateID string) // "deluded" | "envious" | "miserable" | "twice_miserable" | "lost_in_the_woods"
```

`GainState` semantics: Deluded/Envious/LostInTheWoods set their flag
independently (a player can hold several states at once; gaining one
never clears another). Misery: gaining `miserable` while already
Miserable upgrades to Twice Miserable (both flags set; "twice_miserable"
sets both directly). Unknown IDs / nil player: no-op. *Clearing* a
state is the plug-in's job (set fields directly).

Engine read sites (core only reads; plug-in effects set via GainState
or fields):

| State | Read site | Effect |
|---|---|---|
| Deluded | `cleanup` step 5 | Draw 3 instead of 5. Persists across turns until replaced by a plug-in effect. |
| Envious | `playTreasureFromHand` | −$1 per Silver/Gold copy played (floored at $0 coins). Copper/Platinum/Capital/… unaffected. Capitalism Action plays unaffected. |
| Miserable | `VP()` | −2 VP. |
| TwiceMiserable | `VP()` | −4 VP (supersedes the −2, does not stack; applies even if `Miserable` itself is false). |
| LostInTheWoods | — | No core read site this wave. Fool's plug-in effects check `owner.LostInTheWoods` directly (e.g. its draw-to-3 on the *next* turn is Fool's own effect, approximated by the card file). |

### Per-player landmark tokens

```go
LandmarkTokens map[string]int // Player field, landmarkID -> count (nil = none)
func AddLandmarkToken(p *Player, id string, n int) // lazy init, normalized ID, floors at 0
func LandmarkTokenCount(p *Player, id string) int  // 0 for nil player / unknown
```

For landmark pools (Aqueduct pattern): plug-in `WatchGain`/`WatchBuy`
watchers (or `LandmarkScore`) add here on events and read counts at
scoring. Negative adds floor at 0 (reaching 0 deletes the entry).

### Tests

`internal/core/wave6_test.go`: trait cost in PurchasePhase +
`CostReduction` interplay and clamping; `chooseBuyUpToCost` /
`ChooseGainUpToCost` / `ChooseGainExactCost` / `gainByExactCost`
effective-cost matching; TraitGain (per copy, order, nil-opponent
standalone) and TraitBuy firing; seeded assignment determinism
(identical maps for identical seeds, exactly 2 distinct traits, no
basics/Ruins/Loot traited, no trait supply piles, re-assignment
no-op); WatchDiscard (opponent hand watcher + dedup, DiscardHand per
distinct ID); WatchPlay + `FirstActionPlayedID` set-once +
Citadel-style replay counting (hand and shadow plays, cleanup
reset); Capitalism (project gate, no Action cost, `playAsTreasure`
guards, nil Priorities); `fleetExtraTurns` ordering/filtering (the
RunGame path itself is a smoke: players built inside RunGame cannot
own Fleet pre-game in tests); states (Deluded draw 3, Envious
Silver/Gold/Copper, VP misery tiers, GainState transitions); landmark
token add/count/floor/nil safety. Full suite + `go vet` pass.

### Plug-in checklist (next pass — no core changes needed for most)

- **Trait registration** (`cards_plunder.go`): register the 15
  traits (Cheap, Cursed, Fated, Fawning, Friendly, Hasty, Inherited,
  Inspiring, Nearby, Patient, Pious, Reckless, Rich, Shy, Tireless)
  with `CardTypeTrait` only (no supply pile — engine skips them),
  `TraitCostMod`/`TraitGainEffect`/`TraitBuyEffect` per wiki module
  text. Cheap: `TraitCostMod: -1`. Gain-triggered (set
  `TraitGainEffect`, remembering it fires per copy and is
  hookDepth-guarded — nested gains inside it land but their
  trait/on-gain hooks are suppressed): Cursed (+Loot+Curse), Hasty,
  Nearby (+1 Buy), Pious (may trash a hand card — gate with
  `MayDo`), Rich (+Silver). TraitBuyEffect: no current trait needs
  it (texts verified).
- **Traits needing non-gain hooks** (documented patterns/gaps):
  Fawning — implement as `WatchGainEffect` on Province checking
  `TraitOf` values for the fawning trait, then gain that pile
  (trigger is gaining a Province, not the traited pile). Inspiring /
  Reckless — self `WatchPlayEffect` on the traited pile's cards
  (check `TraitOf(playedID)`), incl. Reckless discard-from-play
  return via those cards' `CleanupEffect` checking the trait.
  Tireless — `CleanupEffect` on traited cards (move the copy out of
  play to SetAside/deck-bottom; note cleanup draws after effects).
  Fated (shuffle), Friendly/Patient (cleanup-start hand),
  Shy (turn-start hand), Inherited (setup replacement): **no engine
  dispatch exists** — these need a future wave's hook (trait-shuffle
  step, cleanup-hand step, turn-start-hand step, setup hook) or a
  documented approximation in the card file; do not fake them
  silently.
- **Trader**: keep/implement as `WatchGainEffect` exchange
  (post-hoc: return the gained copy to its pile — normal piles only;
  a queued front's pile cannot be un-popped cleanly, so skip the
  exchange for ordered-queue fronts). `WatchDiscardEffect` does not
  express Trader (discard already happened).
- **Citadel**: project card sets `WatchPlayEffect` replaying via
  direct `PlayAction` re-invocation when
  `playedID == owner.FirstActionPlayedID` (own once-flag per turn;
  engine resets FirstActionPlayedID each Turn/cleanup). Note the
  Capitalism-first-play deviation above.
- **Capitalism**: set `HasCoinInText` per Action card from its wiki
  text (+$ in text only, not bare $). No other wiring — `PlayTreasures`
  handles play order/copies. (Cards that are already Treasures keep
  the normal treasure path.)
- **Fleet**: nothing in card files beyond registering the project
  (engine RunGame flow above). Verify strategy buys it when wanted.
- **Fool / Hexes / states**: Doom/Hex effects call
  `opponent.GainState("deluded"|"envious"|"miserable"|...)`; Fool's
  effects check `LostInTheWoods` directly (turn-start draw-to-3 for
  a LostInTheWoods holder is Fool's own plug-in logic).
- **Landmark pools** (Aqueduct etc.): watchers call
  `AddLandmarkToken(owner, "<landmark_id>", ±n)`; `LandmarkScore`
  reads `LandmarkTokenCount`.
- **Cost sweep (optional)**: card-file effects computing gain limits
  from printed `Cost` (trash-X-gain-X+n) still ignore trait mods;
  sweep them onto `kingdom.EffectiveCost(tra)` opportunistically if
  faithful trait pricing is wanted there.

## Wave 7 — Trait dispatch steps, trait watcher zone, state buy-phase returns, Inherited setup

Shared files only (`card.go`, `player.go`, `observers.go`, `supply.go`,
`game.go`). No `cards_*.go`, strategy, or cmd edits — the per-trait
plug-in (setting the new fields on the registered trait cards in
`cards_plunder.go`, whose Wave-6 "deferred" comments are now stale)
follows. Tests: `internal/core/wave7_test.go`. Module texts verified
in `.wiki-cache/modules/Module_{Fated,Fawning,Friendly,Inherited,
Inspiring,Patient,Reckless,Shy,Tireless,Envious,Deluded,
Lost_in_the_Woods}.txt`.

### Trait watcher zone (`fireWatch`, observers.go)

The landscapes section of `fireWatch` now ALSO queues the unique
trait IDs assigned in this kingdom (`Kingdom.Traits` values, sorted)
as shared-landscape watchers: queued once with `owner == other ==
actor`, through the same per-watcher dedup map (a gain of n copies in
one call is still one watch event). This enables every Watch field on
a trait card (`WatchGainEffect`, `WatchTrashEffect`, `WatchBuyEffect`,
`WatchDiscardEffect`, `WatchPlayEffect`) — trait cards live only in
`Kingdom.Traits`, in no player zone, so without this they could never
fire. `TraitGainEffect`/`TraitBuyEffect` pile-specific dispatch
(supply.go, Wave 6) is unchanged and separate.

### New trait-step fields (`card.go`, dispatch in `supply.go`)

All five live on the **trait** card and share the signature
`func(owner, opponent *Player, kingdom *Kingdom, cardID string)` where
`cardID` is the traited **pile** card's ID and `owner` is the player
who owns that copy (hand/deck/play/gain-er):

| Field | Fires from | When / how often |
|---|---|---|
| `TraitTurnStartHandEffect` | `Turn` | After DurationEffects and landscape TurnStartEffects, before `CallReserve("turn_start")`. Once per traited **copy** in the owner's hand (snapshot: sorted distinct hand IDs + counts taken before any firing; hand mutations by effects do not change the firing list, and cards drawn in by an effect do not fire this turn). |
| `TraitCleanupHandEffect` | `cleanup` step 3b | After CleanupEffects and the `GainedThisTurn`/`BoughtThisTurn` reset, **before** the hand discard. Once per traited copy in hand (same snapshot rule; a card put into hand by a CleanupEffect is included). A copy an effect moves out of Hand survives the discard. |
| `TraitShuffleEffect` | `shuffle()` | After merge/shuffle/Shadow partition and after Projects' `OnShuffleEffects`. Once per **distinct** traited pile ID present in the deck after the shuffle (sorted snapshot). Copies have no identity in the deck slice, so "this copy" is ambiguous with multiple copies: the effect receives `cardID` and may move **one** copy (top/bottom). `opponent` is nil, `kingdom` is `lastKingdom`. |
| `TraitPostDrawEffect` | `cleanup` step 5b | After the cleanup draw (5, or 3 while Deluded). Once per traited copy **discarded from play** in this cleanup (step-4 copies, in discard order). Copies retained by DurationMat and copies moved out of play by a CleanupEffect are excluded. Effects locate their copy in `owner.Discard`. |
| `TraitPlayEffect` | `noteActionPlayed` | When the played card's pile is traited (hand and shadow plays; Night/Capitalism plays excluded). Order: `fireWatchPlay` → trait play effects → caller's `CallReserve("after_action")`. Once per play. The played copy is already in `CardsInPlay`. |

Nil kingdom (or no trait / unregistered trait / nil field) fires
nothing, everywhere — notably the public `Cleanup()` (nil kingdom)
fires no cleanup trait steps, and `shuffle()` outside Turn-driven
play (`lastKingdom == nil`) fires no shuffle step.

**Guard policy (per step, uniform):** every step SKIPS its whole batch
when `kingdom.hookDepth > 0` at entry, but does **not** increment
`hookDepth` while firing. Rationale: these are phase/play steps,
analogous to the existing unguarded `DurationEffect`/`CleanupEffect`/
`PlayAction` hooks — gains, draws and discards made inside them fire
their own On*/Watch*/TraitGain hooks normally (contrast
`TraitGainEffect`/`TraitBuyEffect`, which increment like the On*
hooks). Re-entry into the same step is structurally bounded: once per
Turn/cleanup/shuffle, or once per play (a plug-in that plays another
card via `PlayActionFromHand` inside `TraitPlayEffect` gets a nested
firing for that play — intended chaining, bounded by hand/actions; a
`PlayAction`-direct re-invocation or `PlayCardFromHandFree` does not
re-enter).

### Per-trait dispatch mapping (from the module texts) — plug-in checklist

| Trait (wiki text, condensed) | Wave-7 dispatch | Plug-in implementation sketch / caveats |
|---|---|---|
| **Fated** — "When shuffling, you may look through the cards and reveal Fated cards to put them on the top or bottom" (FAQ: any number, split top/bottom; Patron reveal) | `TraitShuffleEffect` on `fated` | Per distinct pile ID: find one copy in `owner.Deck`, move it to top (or bottom — top/bottom choice is plug-in heuristic/policy; default top). Copies beyond the first stay shuffled. Multiple piles traited Fated (split halves) each fire once. |
| **Fawning** — "When you gain a Province, gain a Fawning card" (mandatory) | `WatchGainEffect` on `fawning` (trait watcher zone) | When `gainedID == "province"`, find the pile(s) with `Traits[pile] == "fawning"` (scan `k.Traits` values) and `Gain` one copy. `owner == other == actor`, so the gainer gains it. No `MayDo` gate (mandatory). Alternative route (Wave-6 checklist): a `WatchGainEffect` on Province itself — no longer needed. |
| **Friendly** — "At the start of your Clean-up phase, you may discard a Friendly card to gain a Friendly card" (FAQ: one per turn) | `TraitCleanupHandEffect` on `friendly` | Per-copy firing, so the **once-per-turn limit is the plug-in's**: gate with a per-turn marker, e.g. `AddLandmarkToken(owner, "friendly_used_<TurnNumber>", 1)` checked/reset by turn — there is no other per-player scratch field. Then discard one Friendly hand copy (via `discardCardFromHand` if discard hooks should fire, else a manual Hand→Discard move) and gain one Friendly card (any pile traited Friendly, incl. the other split half; to discard). Note the gain happens after the tracking reset, so its `GainedThisTurn` entry lands in the NEXT turn's tracking list (addToDiscard behaviour) — trim it in the effect if strict Hermit-style checks matter. |
| **Inherited** — "Setup: You start the game with an Inherited card in place of a starting card you choose" (FAQ: replaced Estates to the box; split pile dealt in turn order; never "gained") | Setup in `setupStartingDecks` (`game.go`); no hook field | Engine-side (below). Nothing for the plug-in except verifying the trait card stays registered. |
| **Inspiring** — "After playing an Inspiring card on your turn, you may play an Action from your hand that you don't have a copy of in play" (FAQ: played free after resolving; can chain a different-named Inspiring on a split pile) | `TraitPlayEffect` on `inspiring` | Pick a hand Action with no copy in `CardsInPlay` (the just-played card is in play, so same-name is excluded automatically) and play it free (`PlayCardFromHandFree`). `PlayCardFromHandFree` does NOT re-enter `noteActionPlayed`: to chain a second, differently-named Inspiring card, call `owner.noteActionPlayed(pick, opponent, kingdom)` after the free play (same package) — that re-fires WatchPlay + TraitPlay for the chained play. Gate the free play with `MayDo("inspiring", ...)` per Wave 5. |
| **Patient** — "At the start of your Clean-up phase, you may set aside Patient cards from your hand, to play them at the start of your next turn" (FAQ: any number at once, played together as one start-of-turn effect before other start-of-turn effects; includes cards put in hand at cleanup start) | `TraitCleanupHandEffect` on `patient` (set-aside half) + next-turn play via the Hasty pattern | Per-copy firing suits "any number": for each firing, `SetAsideFromHand(cardID)` + append one `"patient"` token to `DurationMat` (mirroring Hasty's `DurationEffect` on the trait card, which at next Turn start — DurationEffects run before everything else at turn start — removes tokens and plays all set-aside Patient cards free, together). Cleanup-start hand arrivals (Improve trash) are included by construction (snapshot is taken at step 3b). |
| **Reckless** — "Follow the instructions of played Reckless cards twice. When discarding one from play, return it to its pile" (FAQ: entirely, then again; still 1 card played; after-play abilities resolve once after both iterations) | `TraitPlayEffect` on `reckless` (double instructions) + `TraitPostDrawEffect` on `reckless` (return-to-pile half) | Double half: re-invoke the played card's `PlayAction(owner, opponent, kingdom)` directly inside the effect (NOT `PlayActionFromHand` — no extra Action, no re-entry, still 1 played; both iterations see "first play" state as the card file computes it). Known ordering deviation: WatchPlay watchers already fired before this second iteration (spec-mandated order), so Frigate-style after-play watchers see the play between iterations — the FAQ wants them after both. Return half via PostDraw: find the copy in `Discard`, remove it, `pile.Count++` on its supply pile. Caveats: skipped for ordered-queue piles (a queued front cannot be un-popped; a stray pile would be shadowed by the queue); if the copy was drawn into the new hand during the cleanup draw (deck emptied + discard shuffled in mid-draw), it is not in Discard and the return is missed — the alternative `CleanupEffect`-on-traited-cards route (pre-Wave-6 checklist) has no such hole but needs fields on every traitable card file, so PostDraw is the in-file route. |
| **Shy** — "At the start of your turn, you may discard one Shy card for +2 Cards" (FAQ: one per turn) | `TraitTurnStartHandEffect` on `shy` | Per-copy firing: same once-per-turn gating problem as Friendly (plug-in marker, e.g. a LandmarkTokens key per TurnNumber). On the allowed firing: discard one Shy hand copy, `owner.Draw(2)` (a resulting shuffle fires TraitShuffle nested — entry hookDepth is 0 during this batch by design). Gate with `MayDo("shy", ...)` per Wave 5. |
| **Tireless** — "When you discard a Tireless card from play, set it aside, and put it onto your deck at end of turn" (FAQ: mandatory; draw your next hand BEFORE putting it on your deck) | `TraitPostDrawEffect` on `tireless` | Per discarded-from-play copy: remove one copy of `cardID` (most recent) from `owner.Discard`, prepend to `owner.Deck`. FAQ satisfied by construction (step 5b is after the draw). If a CleanupEffect already moved the copy (Scheme topdeck etc.) it is excluded from the step entirely, matching the FAQ. Multiple copies topdeck in discard order (last one ends on top — split-pile ordering is the player's choice in real rules; plug-in may reorder). |

### Nocturne state buy-phase returns (`player.go`)

Module texts: Deluded (Module_Deluded) — "At the start of your Buy
phase, return this, and you can't buy Actions this turn" (FAQ: a
Deluded gained before your Buy phase applies that turn; gaining
Actions in the Buy phase is unaffected, it is not buying). Envious
(Module_Envious) — "At the start of your Buy phase, return this, and
Silver and Gold make [1] this turn" (FAQ: Silver/Gold played *before*
your Buy phase, e.g. by Storyteller, are not affected; the discount
then applies for the rest of the turn).

- **Deluded:** `PurchasePhase` entry captures
  `deludedActive := p.Deluded; if deludedActive { p.Deluded = false }`
  before anything else. The card-buy loop skips priorities whose card
  `HasType(CardTypeAction)` while `deludedActive` (treasures/victory
  buys, landscape Event/Project buys, and all *gains* are unaffected —
  buying is the only restriction). Because the clear happens at
  entry, Deluded is returned even on the debt-blocked / no-buy /
  nil-priorities exits (their loop never runs, so nothing is blocked
  that phase — the state is still returned, as printed).
  **Interaction with the cleanup draw-3 (pre-existing Wave-6
  approximation, retained):** the draw-3 read at cleanup step 5 sees
  the flag only when Deluded is still held at cleanup (gained after
  this turn's buy phase, e.g. in the Night phase). The normal
  sequence — Deluded gained during the opponent's turn or your Action
  phase — is: cleanup draw-3 at the end of the *gaining* turn, then
  the Deluded hand is played on your next turn, whose buy phase
  returns Deluded and blocks Action buys. The printed Deluded text
  has no draw-3 component; that read site remains the Wave-6
  approximation and is unchanged this wave.
- **Envious:** the discount in `playTreasureFromHand` (−$1 per
  Silver/Gold copy, floored at $0) is unchanged; the flag now clears
  at the **end of `endOfBuyPhase`** (`if p.Envious { p.Envious =
  false }`, which runs exactly once per `PurchasePhase` on every exit
  path). Clearing at the end rather than at entry is deliberate for
  this engine's phase model: `PlayTreasures` runs *before*
  `PurchasePhase` in `Turn()`, so treasures played this turn — and
  any Silver/Gold played through `playTreasureFromHand` during the
  buy phase itself — are still discounted, mapping the printed
  "[Buy-phase start .. end of turn]" window onto "[PlayTreasures ..
  endOfBuyPhase]". Accepted deviation: a Silver/Gold played from a
  post-buy-phase effect (Night phase, an EndOfBuy project effect
  after the clear) is undiscounted, and a Storyteller-style
  Action-phase treasure play IS discounted here (in real rules it
  would not be, since Envious has not been returned yet) — both are
  phase-model artifacts, documented rather than modelled.
- **Lost in the Woods** (Module_Lost_in_the_Woods): unchanged — no
  engine read site; the start-of-turn discard-for-Boon remains Fool's
  plug-in logic (`owner.LostInTheWoods` checked directly). It stays
  held turn after turn until another player takes it with Fool, per
  its FAQ; the engine neither returns nor clears it.

### Inherited setup (`setupStartingDecks`, `game.go`)

RunGame order verified unchanged: `RestrictToKingdom` → Bane →
`InitOrderedPiles` → **`selectTraitsForGame`** → landscapes →
`setupStartingDecks`, so inherited-traited piles are known when
starting decks are built (no reordering needed). After both players'
`Initialize`/`InitializeVariant` completes, `applyInheritedTraitSetup`
runs for each pile traited `"inherited"` (sorted pile IDs;
`inheritedTraitedPiles`): for each player with `Cards["estate"] > 0`,
remove one Estate (Discard most-recent → Deck front-first → Hand;
`Cards["estate"]--` only on a successful removal), then take one copy
of the traited card: `Gain` (to discard, supply decremented) when
`PileAvailable`, else `addToDiscard` (no supply change). The replaced
Estate goes to the box (Estate pile untouched — starting Estates
bypass it in `Initialize` anyway). Split piles: the trait is recorded
under both halves, so the bottom half is skipped when the top is also
inherited-traited — one Estate replaced per player total (both
2-player copies come from the top half, matching real turn-order
dealing). Setup bookkeeping mirrors the Heirloom/Shelter path:
`EmptyPilesTo`/`GameState` are snapshotted and restored (a setup take
never ends the game). Documented deviations from the real
pre-shuffle replacement: (1) the Estate is removed from wherever it
sits AFTER Initialize's shuffle + draw, and the replacement lands in
the discard pile (real: chosen starting card swapped before shuffle,
so position is uniform-random); (2) only Estates are replaced — a
Shelter starting deck (no Estate) is skipped, though real Inherited
may replace any starting card; (3) the take is not a gain: the `Gain`
is made under `hookDepth` (OnGain/WatchGain/TraitGain suppressed,
matching the FAQ "never gained") and its `GainedThisTurn` entry is
rolled back, though `addToDiscard` delivery matches a Gain's zone.

### Tests

`internal/core/wave7_test.go`: trait watcher zone (WatchGain dedup +
`owner == other == actor` on both standalone and opponent-known
gains, WatchTrash through the zone, untraited kingdom silent);
TraitTurnStartHand per-copy at Turn (Duration → trait → Reserve
order); TraitCleanupHand before discard (moved copies survive and
are drawn; discard pile still empty at fire time); TraitShuffle
distinct-sorted once per pile ID with the copy moved to deck top, and
nil-kingdom silence; TraitPostDraw after the draw (hand already 5 at
fire time, copy topdecked from discard, DurationMat-retained copies
excluded); TraitPlay order (WatchPlay → trait → Reserve) and
traited-only firing; the hookDepth entry-skip guard + no-leak;
Deluded buy-phase return (Action buys blocked one phase, treasures
fine, cleared even on the debt exit); Envious discount through
PlayTreasures then clear at end of buy phase; Inherited replacement
via a direct `setupStartingDecks` call (Estates 3→2, inherited copy
in discard, supply −2, no GainedThisTurn pollution, game-end counters
untouched).
