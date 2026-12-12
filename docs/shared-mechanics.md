# Shared mechanics for expansion cards

This document describes the shared engine API in `internal/core` that the
per-expansion files (`cards_<expansion>.go`) are written against. It is the
contract between the shared-mechanics work and the expansion card files.
Existing card effects are simplified heuristics (see
`docs/card-coverage.md`); this layer matches that level and does not attempt
a faithful full Dominion rules engine.

## Card struct additions (`card.go`)

```go
type Card struct {
    // ... existing fields unchanged ...
    PotionCost    int // potion cost, paid (deducted from Player.Potions) on buy
    DebtCost      int // debt tokens taken (added to Player.Debt) on buy
    OverpayEffect func(owner, opponent *Player, kingdom *Kingdom, overpaid int)
}
```

- `PotionCost` / `DebtCost` default to 0 for all pre-existing cards.
- `OverpayEffect` is called only from `PurchasePhase` (see below).

## Card types (`types.go`)

Existing: `CardTypeTreasure`, `CardTypeAction`, `CardTypeVictory`,
`CardTypeReaction`. Added, same naming pattern / string values:

`CardTypeAttack`, `CardTypeDuration`, `CardTypeNight`, `CardTypeReserve`,
`CardTypeTraveller`, `CardTypeLooter`, `CardTypeKnight`, `CardTypeRuins`,
`CardTypeShelter`, `CardTypeFate`, `CardTypeDoom`, `CardTypeHeirloom`,
`CardTypeHorse`, `CardTypeShadow`.

## Player additions (`player.go`)

New fields on `Player`:

```go
Potions         int      // spendable potion pool, deducted on buy
Debt            int      // outstanding debt tokens owed
Coffers         int      // coffers tokens (Merchant Guild etc.)
Villagers       int      // villager tokens, converted to Actions in Turn()
Favors          int      // favor tokens (Allies); no engine spending yet
Exile           []string // card IDs on the player's Exile mat
TavernMat       []string // card IDs on the player's Tavern mat (Reserve)
GainedThisTurn  []string // every card gained this turn, n copies per gain
BoughtThisTurn  []string // every card bought this turn, 1 per buy
JourneyFaceUp   bool     // Journey token face; NewPlayer sets it true
```

`NewPlayer` sets `JourneyFaceUp = true`. All other fields start at their Go
zero values (0 / nil), matching pre-existing fields.

### Gain tracking (faithful)

`GainedThisTurn` is appended with n copies of the card ID in **every** gain
path:

- `Gain(k, id, n)` — via `addToDiscard`, which records the gain (this also
  records the few pre-existing card effects that gain a trashed card via
  `addToDiscard` directly, e.g. Thief / Noble Brigand / Lurker heuristics).
- `GainToHand(k, id, n)`
- `GainToTopDeck(k, id, n)`
- `GainToExile(k, id, n)` (new, below)

Failed gains (empty/insufficient supply) record nothing.
`Cleanup()` resets both `GainedThisTurn` and `BoughtThisTurn` to nil at the
start of cleanup, so tracking is per-turn. (Note: `Player.Initialize` gains
the starting copper/estates and then calls `Cleanup()`, so a fresh player
starts with empty tracking.)

### Exile methods

```go
// ExileFromHand moves one copy from Hand to Exile. Cards (owned total)
// is unchanged. Returns false if the card is not in hand.
func (p *Player) ExileFromHand(cardID string) bool

// GainToExile removes n copies from the supply, adds n to Cards, and
// appends n copies to Exile (and GainedThisTurn).
func (p *Player) GainToExile(k *Kingdom, cardID string, n int) bool
```

Exiled cards are **not** returned to the deck/discard by `Cleanup()`; they
stay in `Exile` until a card effect moves them (effects may manipulate the
slice directly).

### Traveller exchange in `Cleanup()` (faithful)

At the start of `Cleanup()`, **before** hand/cards-in-play are discarded,
each traveller in `CardsInPlay` is exchanged along this chain:

```
page -> treasure_hunter -> warrior -> hero -> champion
peasant -> soldier -> fugitive -> disciple -> teacher
```

For each exchanged traveller: `Cards[old]--`, `Cards[new]++`, and the entry
in `CardsInPlay` is replaced with the new ID, so the upgraded card reaches
`Discard` exactly once via the normal discard of `CardsInPlay` (a separate
append to `Discard` would duplicate the card). `champion` and `teacher` are
terminal and never exchanged. The exchange is a plain string-map lookup with
no `MustCard` call, so unknown/unregistered IDs in `CardsInPlay` cannot
panic. Travellers not in play (in hand/deck/discard) are not exchanged.

### Turn start: Villagers (faithful phase)

In `Turn()`, after the `NextTurn*` fields are applied and cleared:

```go
p.Actions += p.Villagers
p.Villagers = 0
```

### Buy phase: debt, coffers, potions, overpay, Merchant Guild

`PurchasePhase(opponent, kingdom)` now, in order:

1. **Pay debt:** while `Debt > 0 && Coins > 0`, decrement both.
2. **Spend coffers:** `Coins += Coffers; Coffers = 0`.
3. If `Debt > 0` still, buy nothing and return.
4. For each buy (existing priority loop), then re-check/pay any debt
   incurred by the previous buy in the same phase before further buys
   (faithful: debt taken on a buy is payable before buying again; if it
   cannot be paid off, buying stops).
5. Affordability: coin cost is `Cost - CostReduction` clamped at 0 (existing
   behaviour), **and** `card.PotionCost <= p.Potions` is required.
6. On a successful buy:
   - `Coins -= cost`, `Potions -= card.PotionCost`, `Buys--`.
   - Gain the card (records `GainedThisTurn` via `Gain`).
   - If `card.DebtCost > 0`: `Debt += card.DebtCost` (full debt cost;
     cost reduction does not reduce debt or potion).
   - Append the card ID to `BoughtThisTurn`.
   - Merchant Guild heuristic: `Coffers +=` (number of `"merchant_guild"`
     copies in `CardsInPlay`) for this buy. These new coffers are *not*
     converted to coins until the next `PurchasePhase` start (step 2 runs
     once per phase), so they are effectively next-turn spending.
   - If `card.OverpayEffect != nil`: **heuristic — overpaying spends ALL
     coins remaining after the base cost.** `overpaid = Coins`,
     `Coins -= overpaid` (i.e. 0), then
     `OverpayEffect(owner=p, opponent, kingdom, overpaid)` is called.
     Effects may add coins/buys etc. from there.

`chooseBuyUpToCost` (used by "gain a card up to $X" effects) now skips any
card with `PotionCost > 0` or `DebtCost > 0` entirely — gaining is not
buying, so those costs are never required/paid by a gain. The existing
`treasureOnly` filter is unchanged.

## Mechanics helpers (`mechanics.go`)

Pre-existing helpers are unchanged except `gainByExactCost`, which now also
skips potion/debt cards (same gaining-is-not-buying rule).

New/generic helpers available to expansion cards:

```go
// Number of supply piles with Count <= 0.
func emptyPileCount(k *Kingdom) int

// Cards in play for p. With no IDs: total cards in play (len).
// With IDs: total copies of those IDs in play.
//   countInPlay(p)                // total
//   countInPlay(p, "merchant_guild") // copies of one card
//   countInPlay(p, "a", "b")         // copies of several cards combined
func countInPlay(p *Player, cardIDs ...string) int

// Distinct card IDs in play for p. Optional CardType filters restrict to
// cards of those types (unknown IDs skipped, never MustCard-panics).
func distinctInPlayCount(p *Player, types ...CardType) int

// Discards from hand (mandatory discard priorities, via
// chooseDiscardCard) until hand size is n or hand cannot shrink further.
// Returns the number of cards discarded. Safe to call as a statement.
func discardDownTo(p *Player, opponent *Player, kingdom *Kingdom, n int) int

// Moves one copy (the most recently discarded) of cardID from Discard to
// the top of Deck. Cards (owned total) is unchanged. False if absent.
func topDeckFromDiscard(p *Player, cardID string) bool
```

Notes on the two variadic helpers: they are intentionally call-compatible
with both the no-argument form (`countInPlay(p)`, `distinctInPlayCount(p)`)
and the filtered form (`countInPlay(p, id)`,
`distinctInPlayCount(p, CardTypeAction)`). See "Deviations / additions"
below. There are no overloaded functions in Go, so this is the widest
compatible signature.

## Supply auto-add (`supply.go`)

`Kingdom.Initialize` keeps its explicit pile list unchanged, then, after it,
auto-adds a pile for every card in `cardRegistry` not already present
(iterating registry keys in sorted order):

- default: 10 copies
- `CardTypeVictory` cards: `numVictoryCards` (8 for 2 players, 12 for more)
- overrides: `potion: 20`, `spoils: 30`, `madman: 20`, `mercenary: 20`,
  `horse: 30` (overrides win over the Victory/default rules)

This means expansion cards registered via `init()` are gainable from a
fresh `NewKingdom` without editing `supply.go`. Cards registered *after* a
kingdom is created are not retroactively added.

## Faithful vs approximated

### Faithful (exact within this engine's model)

- Potion payment: required on buy, deducted on buy; cost reduction never
  applies to potion.
- Debt: added in full on buy (`DebtCost`); payable with coins before any
  buy (at `PurchasePhase` start and between buys in the same phase);
  while debt remains, no (further) buys happen.
- Coffers: converted to coins once at buy-phase start, then zeroed.
- Villagers: converted to Actions at turn start, then zeroed.
- `GainedThisTurn` in all gain paths (discard/hand/top-of-deck/exile) and
  `BoughtThisTurn` on every buy; both reset in `Cleanup()`.
- Traveller exchange at cleanup for travellers in play (see above).
- `JourneyFaceUp` starts `true` for every new player.
- Exile moves/gains: hand->exile and supply->exile keep `Cards` ownership
  accounting and gain tracking correct.

### Approximated / not modelled (precisely what is missing)

- **Overpay:** spends *all* leftover coins after the base cost; there is no
  choice of overpayment amount and no "overpay at least $X" checks beyond
  what the effect does with the lump sum.
- **Events / Projects / Landmarks / Ways / Boons / Hexes / Loot traits /
  Prophecies:** no engine support at all. There is no event/project/landmark
  supply, no `buyEvent` path, no Boon/Hex deck, no Loot trait assignment, no
  prophecy tracking. Expansion cards must approximate their effects inside
  ordinary `PlayAction`/`PlayTreasure` effects (using `NextTurn*`,
  `VPTokens`, `Favors`, `JourneyFaceUp`, `Exile`, `TavernMat`, etc. as
  scratch state) or leave them unimplemented.
- **Night phase:** there is no Night phase in `Turn()` — actions, treasures,
  buys, cleanup only. `CardTypeNight` cards cannot be played by the normal
  action/treasure priority machinery (`PlayActionFromHand` requires
  `CardTypeAction`); approximate night effects as actions/durations or via
  `NextTurn*` if a card file chooses to.
- **Reserve / Tavern mat:** `TavernMat` is just a `[]string` on the player.
  There is no "call from reserve" step in any phase, no Action-phase hook
  that plays Reserve cards from the mat, and `PlayActionFromHand` only plays
  from Hand. Cards must move cards to/from `TavernMat` themselves inside
  their own effects.
- **Shadow:** `CardTypeShadow` exists as a type only. There is no shadow
  mat/reveal step at turn start; approximate with `Exile`/`TavernMat`-style
  slices manipulated by the card's own effect, if at all.
- **On-trash / on-buy / on-gain triggers:** there are no trigger hooks.
  `TrashCardFromHand`, `Gain*`, and `PurchasePhase` do not notify other
  cards (e.g. Watchtower-style reactions, gain-buy interactions, trash
  synergies tracked mid-effect). Effects that care must check state
  snapshots (`GainedThisTurn`, `BoughtThisTurn`, `Cards`, supply counts)
  at the point they run. Attacks likewise ignore Moat/Lighthouse blocking,
  as before.
- **Durations / Set-aside:** durations remain `NextTurnCards/Actions/Buys/
  Coins` plus cards left in `CardsInPlay` until cleanup; there is no
  duration mat and no start-of-turn pre-action step beyond `Turn()`'s
  `NextTurn*` application. Set-aside cards have no dedicated zone (use
  `Exile`/`TavernMat` slices as scratch space).
- **Favors (Allies):** `Favors` is a counter only; there is no Ally card
  supply, no favor-spending route in `PurchasePhase`, and no
  "call favor / gain favor" phase hook. Card effects may increment/decrement
  it directly as a heuristic.
- **Debt/coffers mid-phase nuance:** coffers earned during a buy phase
  (Merchant Guild) are not spendable until the next buy phase; debt is
  re-checked between buys using the coin pool as converted at phase start
  (plus any coins added by effects).
- **Piles ending the game:** auto-added expansion piles participate in the
  existing empty-piles counter (`EmptyPilesTo`), including special piles
  like `spoils`/`horse`/`madman` if they empty — matching the engine's
  existing simplification for all piles.

## Deviations / additions beyond the original shared-mechanics spec

1. `countInPlay(p, cardIDs ...string)` and
   `distinctInPlayCount(p, types ...CardType)` are variadic so both the
   plain form and the filtered form compile (see notes above). Documented
   here so integration can reconcile card files against it.
2. `discardDownTo` returns `int` (number discarded). Calling it as a
   statement (discarding the value) is valid Go, so statement-style card
   code is unaffected.
3. Debt is re-checked/re-paid between buys within one `PurchasePhase`
   (in addition to the specified start-of-phase payment) — the faithful
   reading of "debt is payable before further buys".
4. Traveller exchange replaces the `CardsInPlay` entry (the upgraded card
   then reaches `Discard` once via the normal discard) instead of also
   appending it to `Discard` directly, which would duplicate the card.
5. `addToDiscard` itself records `GainedThisTurn`, so `Gain` is covered
   through it and the pre-existing `addToDiscard`-based heuristic gains
   (Thief etc.) are recorded too. `Gain` does not record twice.
