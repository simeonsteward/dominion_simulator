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
OverpayCap  int      // 0 = unlimited (legacy); >0 caps overpayment at this many coins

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
