# Common mechanics extraction (common.go)

Status: **additive wave**. `internal/core/common.go` now defines the canonical
common helpers below; every old prefixed helper is still present and untouched.
Sweep waves rewire call sites file by file (see §5) and delete an old helper only
once `grep` shows no remaining callers (tests included).

Counting method: 245 `func` declarations exist in the non-test `cards_*.go` files;
12 are `init`, 25 are `register*` registration functions (including
`alchemyRegisterCards`), leaving **208 prefixed helpers** inventoried in §2.
Verdicts: **46 COMMON** (implemented in common.go this wave), **72 GENERIC-DEFERRED** (generic pattern, no common implementation yet — do not delete), **90 CONTENT** (stays prefixed). COMMON + GENERIC-DEFERRED + CONTENT = 208.
For the report's common-vs-content split: common-track = COMMON + GENERIC-DEFERRED,
content-track = CONTENT (118 vs 90).

## 1. Canonical API (common.go)

Pre-existing common helpers in `mechanics.go` are unchanged: `totalInHand`,
`chooseDiscardCard`, `revealTopNCards`, `gainByExactCost` (alphabetical exact-cost,
no priority phase), `mostCommonCard`, `emptyPileCount`, `countInPlay`,
`distinctInPlayCount`, `discardDownTo`, `topDeckFromDiscard`, `AttackBlocked`,
`DrawBoon`/`DrawHex`. New in `common.go`:

```go
type GainOptions struct { TreasureOnly, ActionOnly bool; ExcludeID string; Accept func(*Card) bool; Cheapest bool }
type GainDestination int // GainToDiscard (zero), GainToHandDest, GainToTopDeckDest
func ChooseGainUpToCost(owner, opponent *Player, kingdom *Kingdom, maxCost int, opts GainOptions) string
func GainUpToCost(owner, opponent *Player, kingdom *Kingdom, maxCost int, opts GainOptions, dest GainDestination) bool
func ChooseGainExactCost(owner, opponent *Player, kingdom *Kingdom, cost int, actionOnly bool) string
func RemoveOneFromPlay(p *Player, cardID string) bool
func RemoveDurationEntry(p *Player, cardID string)
func PopSetAside(p *Player, pred func(string) bool) (string, bool)
func SortedHandIDs(p *Player) []string
func SortedSupplyIDs(k *Kingdom) []string
func TopdeckGainedCard(p *Player, gainedID string) bool
func PlayCardFromHandFree(owner, opponent *Player, kingdom *Kingdom, cardID string) bool
func PlayCardFromDiscardFree(owner, opponent *Player, kingdom *Kingdom, cardID string) bool
func JunkRank(id string) int
func IsJunkTrash(id string) bool
func JunkCountInHand(p *Player) int
func DiscardJunkUpTo(owner, opponent *Player, kingdom *Kingdom, n int) int
func WeakestInHand(p *Player) string
```

Canonical gain semantics (both pickers): skip absent/empty piles, `Cost` over the
limit, `PotionCost>0`/`DebtCost>0` (gaining is not buying, cf. `chooseBuyUpToCost`),
`ExcludeID`, type filters, and `Accept`. Phase 1 is the owner's `BuyPriority` order;
phase 2 (fallback) is highest cost (lowest with `Cheapest`; `Cheapest` never affects
phase 1), alphabetical tie-break. Nil kingdom picks nothing; nil owner skips phase 1;
nil priority `Condition` counts as true and unknown priority IDs are skipped
(`chooseBuyUpToCost` itself panics on both — canonical is deliberately nil-safe).
`GainUpToCost` destinations use the public `Gain`/`GainToHand`/`GainToTopDeck`, whose
`OnGainEffect` opponent is nil — identical to every old prefixed gain helper.

`TopdeckGainedCard` order: most-recent Discard copy -> deck top; else Hand -> top
(`TopDeckFromHand`); else already deck-top returns true unchanged; else first Exile
copy -> top; else first SetAside copy -> top; else false. Steps for Exile/SetAside
extend the extraction spec's shorthand chain to cover
`risingsunTopDeckGained`/`plunderMoveGainedToDeckTop` landing spots (risingsun order kept).

`PlayCardFromHandFree` (Action only): Hand--, append `CardsInPlay`, then invoke
`PlayAction`; no Action cost, no `CallReserve`. `PlayCardFromDiscardFree` removes the
most recent discard copy, appends to `CardsInPlay`, then invokes `PlayAction` or the
treasure hooks (Action/Treasure only, rejected before any mutation otherwise).

### Junk predicates — one canonical predicate, three old variants

| Predicate | Definition |
|---|---|
| `darkagesIsJunk` | `darkagesJunkRank<=1`: curse, Ruins, any Victory, Shelter. Copper is **not** junk; cheap Actions are not junk. |
| `darkagesIsLowValueTrash` | curse, estate, copper, Ruins, Shelter, **or any card costing <=$2** (any type). |
| Chapel inline (`cards_base.go` Chapel `PlayAction`) | curse, estate, copper, Ruins, Shelter, or Victory costing <=$2. |
| `IsJunkTrash` (canonical union) | curse/copper by ID, or Ruins/Shelter/Victory (any cost), or any card costing <=$2. |

Deviations of the canonical union from each old variant: vs `darkagesIsJunk` it adds
Copper and every <=$2 non-Victory card (pawn, chapel, moat...). Vs
`darkagesIsLowValueTrash` it adds Victory cards costing >$2 (duchy, province, gardens
become junk). Vs the Chapel predicate it adds expensive Victory cards and cheap
non-Victory/non-Copper cards. Note `JunkRank<=1` is **not** `IsJunkTrash` (copper
ranks 2 but is junk; pawn ranks 2 but is junk): `JunkRank` stays verbatim Dark Ages,
so sweep sites that need Dark-Ages-exact semantics must use `JunkRank(id)<=1`, and
sites that need low-value-exact semantics currently have no exact common equivalent
(flag at sweep). `WeakestInHand` copies `renaissanceWeakestInHand` scoring verbatim
(Cost*10; curse -1000, Victory -100, copper -50; alphabetical ties) — it is a ranking,
not the junk predicate (a lone Gold is the weakest card in hand without being junk).

## 2. Full inventory of prefixed helpers (208)

Verdict key: **COMMON** = implemented in common.go this wave (sweep may delete after
rewiring, subject to §4 deviations); **GENERIC-DEFERRED** = generic duplicated pattern
with no common implementation yet (do not delete; future wave); **CONTENT** = stays
prefixed (card/pool/landscape-specific logic, composition, or scoring). The
`init`/`register*` functions (37) are all CONTENT by definition and are not listed.

### `cards_adventures.go`

| Helper | Line | Purpose | Verdict |
|---|---:|---|---|
| `adventuresOnTavernMat` | 1308 | Is cardID on the TavernMat? | GENERIC-DEFERRED — generic slice-membership pattern (cf. alliesOnDurationMat, plunderSetAsideContains); no exported slice-contains this wave |
| `adventuresRemoveOneCopy` | 1319 | Remove first copy from an arbitrary []string, returning the slice | GENERIC-DEFERRED — generic slice removal (cf. risingsunRemoveOneFromSlice); future RemoveOneFromSlice |
| `adventuresCountInPlay` | 1328 | Count in-play copies of a card type | GENERIC-DEFERRED — cf. risingsunCountActionsInPlay; mechanics.go countInPlay counts by ID, distinctInPlayCount counts distinct IDs by type — neither is copies-by-type |
| `adventuresBestTreasure` | 1340 | Best Treasure pile: prefer gold, then silver, then copper, else highest cost | CONTENT — hardcoded basic-treasure preference differs from canonical highest-cost fallback (e.g. Platinum $9 would win canonically) |
| `adventuresPickTrash` | 1366 | Trash pick: beneficial trash priorities, else curse/estate/copper, else cheapest in hand | GENERIC-DEFERRED — trash-picker family (nocturneChooseTrash, alliesTrashExcluding, empiresTrashChosenCard); WeakestInHand scoring is similar but not identical |
| `adventuresAmuletChoice` | 1401 | Amulet mode resolution (coins/trash/silver) with trash-dependent default mode | CONTENT — mode strings/defaults are Amulet card content |
| `adventuresDungeonEffect` | 1422 | Dungeon: draw 2, discard 2 | CONTENT — card effect composition (uses the generic-deferred discardIfAble) |
| `adventuresGainUpTo` | 1433 | Gain pick up to cost, optional Action-only, priority-then-highest fallback | COMMON → `ChooseGainUpToCost (ActionOnly=actionOnly)` |
| `adventuresHasTreasureInPlay` | 1481 | Does in-play contain a Treasure? | GENERIC-DEFERRED — one-liner over the copies-by-type count; stays until a by-type count helper lands |
| `adventuresPickAttackInHand` | 1492 | Alphabetically first Attack in hand | GENERIC-DEFERRED — hand type-pick family (cf. plunderPickAttackFromHand) |
| `adventuresMessengerResolve` | 1514 | Messenger: both players gain the same up-to-$4 card | CONTENT — two-player gain composition is Messenger content; inner pick rewires to ChooseGainUpToCost |
| `adventuresPickSaveCard` | 1530 | Highest-cost card in hand (Save) | GENERIC-DEFERRED — cf. alliesHighestCostInHand (adds an exclusion) |

### `cards_alchemy.go`

| Helper | Line | Purpose | Verdict |
|---|---:|---|---|
| `alchemyHasInPlay` | 394 | Is cardID in CardsInPlay? | GENERIC-DEFERRED — generic-deferred slice-membership pattern |
| `alchemyBestTreasureInPlay` | 405 | Index of the best Treasure in play (Coin, then Cost) | GENERIC-DEFERRED — generic in-play treasure search returning an index; single implementation, no duplicate to merge this wave |
| `alchemyGainActionUpTo` | 428 | Gain an Action up to cost, priority-then-highest fallback | COMMON → `ChooseGainUpToCost (ActionOnly=true); deviations: old code never skipped Debt cards and panicked on nil Priorities/unknown priority IDs` |

### `cards_allies.go`

| Helper | Line | Purpose | Verdict |
|---|---:|---|---|
| `alliesEffectiveHand` | 116 | Hand size excluding one copy of selfID when present | GENERIC-DEFERRED — small generic count adjustment (totalInHand minus self) |
| `alliesSortedHandIDs` | 124 | Distinct in-hand IDs with positive count, sorted | COMMON → `SortedHandIDs` |
| `alliesRemoveFromDiscard` | 135 | Remove the most recently discarded copy | GENERIC-DEFERRED — identical to plunderRemoveFromDiscard; mechanics.go topDeckFromDiscard is the move-to-deck variant; future exported RemoveFromDiscard |
| `alliesPlayFree` | 147 | Play a card free from hand or discard (Action or Treasure effects) | COMMON → `PlayCardFromHandFree (hand, Action only) + PlayCardFromDiscardFree (discard, Action/Treasure); hand-Treasure callsites are NOT covered — see mapping table` |
| `alliesPickHandAction` | 180 | Pick an Action in hand: ActionPlayPriority, else highest cost (optional Duration exclusion) | GENERIC-DEFERRED — hand-action pick family (empiresBestActionInHand, menagerieChooseActionInHand, plunderPickActionFromHand) |
| `alliesPickHandTreasure` | 217 | Pick a Treasure in hand: TreasurePlayPriority, else highest cost | GENERIC-DEFERRED — hand-treasure pick family |
| `alliesPickFromDiscard` | 241 | Pick Action/Treasure from discard via play priorities, else highest cost | GENERIC-DEFERRED — discard-pick family |
| `alliesPickTreasureFromDiscard` | 275 | Pick a Treasure from discard via treasure priorities, else highest cost | GENERIC-DEFERRED — discard-pick family |
| `alliesTrashExcluding` | 306 | Trash pick excluding one ID (priorities, else curse/estate/copper, else sorted first) | GENERIC-DEFERRED — trash-picker family |
| `alliesTrashByType` | 327 | Trash pick restricted to card types (trash priorities, else lowest cost match) | GENERIC-DEFERRED — type-filtered trash pick; no common equivalent this wave |
| `alliesSharesType` | 363 | Do two cards share any type from a hardcoded type list? | CONTENT — the type list (which types count as sharing) is this card family's heuristic; a common version would change the set |
| `alliesCheaperSharingTypeCard` | 381 | Gain a card cheaper than limit sharing a type with the trashed card | CONTENT — composition over alliesSharesType with attacker/defender chooser split; inner pick could use Accept=shares-type in a later wave |
| `alliesDiscardExcluding` | 419 | Discard one card avoiding excludeID (discard priorities, else curse/estate/copper, else sorted first) | GENERIC-DEFERRED — discard-picker family |
| `alliesHighestCostInHand` | 446 | Highest-cost card in hand, excluding one ID | GENERIC-DEFERRED — cf. adventuresPickSaveCard; future HighestCostInHand |
| `alliesRemoveOneFromPlay` | 463 | Remove first copy from CardsInPlay | COMMON → `RemoveOneFromPlay` |
| `alliesRemoveOneFromDurationMat` | 476 | Remove first copy from DurationMat (returns bool) | COMMON → `RemoveDurationEntry (void — sweep drops the bool)` |
| `alliesTopdeckFromPlay` | 493 | Remove from play and put on deck top, unconditionally | GENERIC-DEFERRED — source zone is CardsInPlay (not a gained card), so TopdeckGainedCard does not cover it; sweep can inline RemoveOneFromPlay + prepend, or a future TopdeckFromPlay |
| `alliesOnDurationMat` | 504 | Is cardID on the DurationMat? | GENERIC-DEFERRED — generic-deferred slice-membership pattern |
| `alliesEffectiveCoinCost` | 517 | Printed cost minus CostReduction, -1 for potion/debt/unknown | CONTENT — allies-specific effective-cost basis; canonical gain picking deliberately uses printed Cost |
| `alliesLastGained` | 537 | Most recently gained card this turn | GENERIC-DEFERRED — trivial tracking accessor (cf. empiresGroundskeeperGainCheck reads it inline) |
| `alliesFavorPreSpend` | 549 | Favors+1 snapshot for pre-spend favor checks | CONTENT — ally favor-timing heuristic |
| `alliesFavorMayDo` | 569 | May-do check that refunds a favor on denial | CONTENT — ally favor-timing/refund content |
| `alliesGainCheaperNonVictory` | 580 | Gain non-Victory card cheaper (effective cost) than an anchor card | CONTENT — effective-cost + anchor semantics cannot be expressed by the printed-cost canonical picker identically |
| `alliesTakeRoyalGalleyTarget` | 618 | Pop first non-Duration Action from SetAside | COMMON → `PopSetAside with pred = IsCard && Action && !Duration` |
| `alliesPickCheaperFromTrash` | 636 | Pick a trash-pile card costing < limit (BuyPriority, else highest cost) | GENERIC-DEFERRED — trash-pile pick family (cf. darkagesTrashPilePick) |
| `alliesPickSunkenAction` | 679 | Supply Action not already in play (BuyPriority, else highest cost) | GENERIC-DEFERRED — Sunken Treasure eligibility (not-in-play) is card content, but the pick shape is the generic priority/Accept family; deferred, sweepable later via an Accept closure capturing the in-play set |

### `cards_cornucopia.go`

| Helper | Line | Purpose | Verdict |
|---|---:|---|---|
| `discardIfAble` | 194 | Discard one card via mandatory discard priorities if able | GENERIC-DEFERRED — single-discard primitive used by cornucopia/adventures effects; future DiscardOneIfAble |
| `hasAllUniqueInHand` | 202 | Every hand card count is <= 1 | CONTENT — hand-shape condition is the Cornucopia/Fairgrounds-family cards' rule, not a reusable mechanic |

### `cards_darkages.go`

| Helper | Line | Purpose | Verdict |
|---|---:|---|---|
| `darkagesNonSupply` | 122 | Is this ID a Dark Ages non-supply/pool card? (spoils, madman, mercenary, hovel, necropolis, overgrown_estate) | CONTENT — content list (kept prefixed per extraction spec; documented as an Accept predicate at sweep sites) |
| `darkagesSortedSupplyIDs` | 130 | All supply IDs sorted | COMMON → `SortedSupplyIDs` |
| `darkagesSortedHandIDs` | 139 | Distinct in-hand IDs with positive count, sorted | COMMON → `SortedHandIDs` |
| `darkagesRemoveFromPlay` | 150 | Remove first copy from CardsInPlay | COMMON → `RemoveOneFromPlay` |
| `darkagesPickUpToFallback` | 165 | Fallback-only gain pick: highest cost <= max, excluding non-supply, potion/debt skipped | COMMON → `ChooseGainUpToCost with Accept = not-darkagesNonSupply (fallback phase identical under that Accept)` |
| `darkagesPickUpTo` | 187 | Gain pick up to cost (BuyPriority via chooseBuyUpToCost, else fallback), excluding non-supply | COMMON → `ChooseGainUpToCost with Accept = not-darkagesNonSupply; deviation: old code discards the whole priority phase if its first hit is non-supply, canonical continues to the next priority entry` |
| `darkagesGainUpTo` | 196 | Gain up to cost into discard | COMMON → `GainUpToCost (GainToDiscard, Accept = not-darkagesNonSupply)` |
| `darkagesGainUpToTopDeck` | 204 | Gain up to cost onto deck | COMMON → `GainUpToCost (GainToTopDeckDest, Accept = not-darkagesNonSupply)` |
| `darkagesGainActionExact` | 212 | Gain an Action costing exactly N (alphabetical; non-supply excluded) | COMMON → `ChooseGainExactCost (actionOnly=true) then Gain; deviations: no priority phase in old code, canonical has no non-supply exclusion (madman $0 Action is eligible canonically)` |
| `darkagesGainVictoryUpTo` | 226 | Gain highest Victory <= max (curse excluded), then Hovel check | CONTENT — no-priority pick + Hovel rider composition; keep prefixed |
| `darkagesGainAttack` | 255 | Gain the cheapest Attack in supply | CONTENT — no priority phase, no potion/debt filter in old code; canonical Cheapest still has a priority phase and skips potion/debt — not identical |
| `darkagesGainRuins` | 274 | Gain Ruins from the Ruins pool | CONTENT — pool content (kept prefixed per spec) |
| `darkagesGainSpoils` | 295 | Gain Spoils | CONTENT — pool content (kept prefixed per spec) |
| `darkagesChooseTrash` | 303 | Beneficial trash-priority pick (nil Priorities => empty) | GENERIC-DEFERRED — thin wrapper over chooseTrashFromHand; trash-picker family deferred |
| `darkagesIsLowValueTrash` | 313 | Curse/estate/copper/Ruins/Shelter or any card costing <=$2 | COMMON → `IsJunkTrash (union) — strictly broader: canonical also counts Victory cards costing >$2 (duchy, province, gardens); see junk deviation table` |
| `darkagesChooseForagerTrash` | 346 | Forager trash pick: low-value gate, or an explicitly-chosen Treasure | CONTENT — Forager-specific gate + TrashPickIsExplicit exception; keep prefixed (its low-value test must stay darkagesIsLowValueTrash-exact or be an approved deviation) |
| `darkagesJunkRank` | 371 | Junk rank 0/1/2 (curse+Ruins / Victory+Shelter / else) | COMMON → `JunkRank (verbatim for known IDs; unknown IDs return 2 instead of panicking)` |
| `darkagesIsJunk` | 385 | JunkRank<=1 | COMMON → `JunkRank(id) <= 1 (verbatim — NOT IsJunkTrash; see junk deviation table)` |
| `darkagesDiscardJunkUpTo` | 389 | Discard up to n junk cards, alphabetically first junk first | COMMON → `DiscardJunkUpTo; deviations: broader union predicate (copper/cheap cards now junk) and OnDiscard hook now sees real opponent/kingdom` |
| `darkagesJunkCountInHand` | 409 | Count junk cards in hand (darkagesIsJunk) | COMMON → `JunkCountInHand; deviation: union predicate counts copper, cheap Actions, and expensive Victory cards that darkagesIsJunk did not (copper/cheap) — approval needed at sweep` |
| `darkagesDiscardUpTo` | 428 | Discard up to n: junk first, then beneficial discard priorities | CONTENT — composition policy for Dark Ages discard cards; inner junk phase may rewire to DiscardJunkUpTo, wrapper stays |
| `darkagesChooseActionToTrash` | 447 | Cheapest-by-JunkRank Action to trash, excluding one ID | GENERIC-DEFERRED — JunkRank-ordered hand-trash pick family |
| `darkagesChooseNonRatsTrash` | 467 | Trash pick excluding rats | CONTENT — rats exclusion is Rats-card content |
| `darkagesChooseNonTreasureTrash` | 487 | JunkRank-ordered non-Treasure trash pick from hand | GENERIC-DEFERRED — hand-trash pick family (used by darkagesHermitTrash) |
| `darkagesTrashHand` | 504 | Trash the whole hand in sorted order, firing Market Square reactions | CONTENT — Dark Ages reaction wiring composition |
| `darkagesTrashPlayed` | 532 | Trash an in-play copy, fire OnTrash, run Market Square reaction | CONTENT — Dark Ages trash-recording composition |
| `darkagesTrashFromHand` | 552 | TrashCardFromHand, plus Market Square reaction mid-hook | CONTENT — Dark Ages reaction content |
| `darkagesHovelAfterVictoryGain` | 562 | Trash a Hovel in hand after a Victory gain | CONTENT — Hovel card content |
| `darkagesGainDuchyOrEstates` | 568 | Gain Duchy, else up to 3 Estates, then Hovel check | CONTENT — card-specific gain sequence + Hovel rider |
| `darkagesMarketSquareReaction` | 595 | Market Square reaction: discard it to gain Gold | CONTENT — Market Square card content |
| `darkagesAfterRecordedTrash` | 613 | Fire OnTrash for a manually-recorded trash, then Market Square reaction | CONTENT — Dark Ages hook composition |
| `darkagesBeggarReaction` | 630 | Beggar reaction: discard to gain Silver to hand and topdeck | CONTENT — Beggar card content |
| `darkagesUrchinMercenary` | 649 | Exchange an in-play Urchin for Mercenary | CONTENT — Urchin/Mercenary card content |
| `darkagesKnightAttack` | 666 | Knight attack: reveal 2, trash $3-$6, Knight-vs-Knight rider | CONTENT — kept content per spec (attack composition with three Dark Ages reactions) |
| `darkagesHermitTrash` | 718 | Hermit: trash best JunkRank non-Treasure (discard pile first, then hand) | CONTENT — Hermit-specific zone order + recorded-trash firing; keep prefixed |
| `darkagesTrashPilePick` | 750 | Highest-cost trash-pile card costing $3-$6 | CONTENT — the $3-$6 window is Graverobber's rule; keep prefixed |

### `cards_empires.go`

| Helper | Line | Purpose | Verdict |
|---|---:|---|---|
| `empiresCastleCount` | 873 | Count owned Castle cards | CONTENT — Castle content list (empiresCastleIDs var stays) |
| `empiresCastleInHand` | 883 | Highest-cost Castle in hand, excluding one ID | CONTENT — Castle content list |
| `empiresCheapestCastle` | 899 | First Castle ID (list order = ascending cost) with a non-empty pile | CONTENT — Castle content list/order |
| `empiresCostsMore` | 914 | Cost/debt/potion comparison for reveal chains | CONTENT — debt-aware comparison order is Empires content |
| `empiresActionCountInHand` | 921 | Count Action cards in hand | GENERIC-DEFERRED — hand-shape counting family (cf. risingsunCountActionsInPlay for in-play) |
| `empiresGroundskeeperGainCheck` | 938 | Groundskeeper: +1 VP token per copy when a Victory was gained | CONTENT — Groundskeeper card content |
| `empiresVictoryHandAndPlay` | 954 | Count Victory cards in hand plus in play | CONTENT — Grand Castle's scoring condition; single-card counter stays |
| `empiresOpponentPutsOnDeck` | 973 | Attack: opponent with >=5 in hand puts 2 discard-choice cards on deck | CONTENT — card-specific attack composition |
| `empiresArchiveDuration` | 995 | Archive duration step: take set-aside card to hand, trim DurationMat | CONTENT — Archive card composition (inner removal rewires to RemoveDurationEntry) |
| `empiresRemoveDurationEntry` | 1016 | Remove first DurationMat entry | COMMON → `RemoveDurationEntry` |
| `empiresMoveZoneToHand` | 1029 | Move a named card to hand from discard (most recent) else deck (first match) | GENERIC-DEFERRED — gained/owned zone-search family (cf. menagerieExileGainedCard); future MoveToHandFromZones |
| `empiresTrashChosenCard` | 1052 | Trash one card: trash priorities, else cheapest distinct hand card | GENERIC-DEFERRED — trash-picker family |
| `empiresTempleTrash` | 1082 | Temple: trash up to 3 distinct cards (ChooseAmount temple) | CONTENT — distinctness + amount mode string are Temple content |
| `empiresDistinctHandCard` | 1113 | Cheapest (then alphabetical) hand card not in seen set | GENERIC-DEFERRED — generic cheapest-distinct pick (Temple's inner fallback) |
| `empiresMoveDiscardToHand` | 1135 | Move most recent discard copy to hand | GENERIC-DEFERRED — zone-move primitive family |
| `empiresGladiatorReveal` | 1149 | Gladiator reveal: cheapest own card the opponent lacks | CONTENT — Gladiator/Fortune card content |
| `empiresBestActionInHand` | 1177 | Best Action in hand: ActionPlayPriority, else alphabetically first Action | GENERIC-DEFERRED — hand-action pick family — note fallback is alphabetical-first, unlike allies/plunder highest-cost fallbacks |
| `empiresBestTreasureInHand` | 1201 | Best Treasure in hand by Coin, excluding Crown | CONTENT — Crown exclusion is Crown card content |
| `empiresBestSupplyAction` | 1230 | Supply Action <=$5 for Overlord (overlord itself excluded) | CONTENT — Overlord content (exclusion + cap) |
| `empiresTaxIgnoresPile` | 1857 | Piles Tax ignores (farmers_market, temple, wild_hunt) | CONTENT — Tax landscape content list |
| `empiresTaxSeed` | 1878 | Seed every non-ignored pile counter to 1 (once) | CONTENT — Tax landscape state seeding |
| `empiresTaxChosenPile` | 1899 | Highest-cost non-ignored supply pile (Tax setup pick) | CONTENT — Tax landscape content |
| `empiresGainUpTo` | 1921 | Gain highest-cost card <= max satisfying accept (no priority phase) | COMMON → `GainUpToCost with Accept=accept; MAJOR deviation: canonical is BuyPriority-first, old code had no priority phase — sweep needs approval or an owner=nil choose + manual Gain` |
| `empiresActionToTrash` | 1950 | Cheapest Action to trash via trash priorities | GENERIC-DEFERRED — trash-picker family |
| `empiresDonateResolve` | 1986 | Donate event: gather deck+discard to hand, trash curse/copper/Victory, redraw | CONTENT — Donate event composition (inner removal rewires to RemoveDurationEntry) |
| `empiresOwnedTotal` | 2035 | Total owned cards (sum of Cards counts > 0) | GENERIC-DEFERRED — generic owned-count accessor |
| `empiresDistinctOwned` | 2050 | Distinct owned IDs satisfying an optional predicate | GENERIC-DEFERRED — generic owned-count accessor with Accept-style predicate |

### `cards_guilds.go`

| Helper | Line | Purpose | Verdict |
|---|---:|---|---|
| `guildsExactCostAction` | 402 | Exact-cost Action pick (BuyPriority scan, else alphabetical) | COMMON → `ChooseGainExactCost (actionOnly=true); deviations: old code ignored priority Conditions and allowed potion/debt cards` |
| `guildsDoctorNamedCard` | 429 | Doctor named-card pick: trash priorities over owned cards, else most common owned | CONTENT — named-card heuristic content (cf. mechanics.go mostCommonCard) |
| `guildsAdvisorDiscardIndex` | 445 | Advisor: index of card to discard from revealed (curse, Victory, copper, cheapest) | CONTENT — Advisor reveal ordering content |
| `guildsPlazaTreasure` | 472 | Plaza: Treasure worth <$2 in hand, excluding bank | CONTENT — Plaza card text threshold + bank exclusion |
| `guildsTaxmanTreasure` | 490 | Taxman Treasure trash pick: trash priorities, else lowest-Coin Treasure | GENERIC-DEFERRED — hand-trash pick family |

### `cards_menagerie_expansion.go`

| Helper | Line | Purpose | Verdict |
|---|---:|---|---|
| `menagerieGainHorses` | 60 | Gain Horses | CONTENT — Horse pool content (kept prefixed per spec) |
| `menagerieExileCount` | 67 | Count copies of an ID in Exile | GENERIC-DEFERRED — slice-count pattern family |
| `menagerieChooseExileFromSupply` | 80 | Exile-gain supply pick: prefer silver, then gold, else alphabetical non-Victory | CONTENT — preference list is card content |
| `menagerieGainUpToDifferent` | 102 | Gain up to cost excluding one ID (BuyPriority, else silver) | COMMON → `GainUpToCost (ExcludeID=exclude); deviations: old code had no potion/debt filter and its fallback gains silver only, canonical fallback is highest-cost` |
| `menageriePopSetAside` | 131 | Pop first SetAside card matching a predicate (nil = any) | COMMON → `PopSetAside` |
| `menagerieExileGainedCard` | 149 | Move a just-gained copy to Exile from discard/hand/deck (already-exiled = true) | GENERIC-DEFERRED — zone-search gained-card family (mirror of TopdeckGainedCard for the Exile destination); future MoveGainedCardToExile |
| `menagerieRemoveDurationEntry` | 179 | Remove first DurationMat entry | COMMON → `RemoveDurationEntry` |
| `menageriePlayReactionFromHand` | 192 | Play a reaction from hand free (Hand--, append, PlayAction) | COMMON → `PlayCardFromHandFree (order matches); caveat: canonical requires the Action type — current callers (black_cat, sheepdog, village_green) are Actions; sweep must verify per callsite` |
| `menagerieDefenderReactions` | 228 | Play defender reactions (black_cat, sheepdog, village_green) with MayDo gating | CONTENT — reaction composition + card list content |
| `menagerieChooseActionFromSupply` | 261 | Supply Action pick excluding horse (BuyPriority, else alphabetical first) | CONTENT — horse exclusion is pool content |
| `menagerieGainNonVictoryUpTo` | 290 | Gain up to cost, non-Victory (BuyPriority, else silver) | COMMON → `GainUpToCost with Accept = not-Victory; deviations: old code had no potion/debt filter and silver-only fallback, canonical fallback is highest-cost non-Victory` |
| `menagerieChooseActionInHand` | 317 | Action in hand: ActionPlayPriority, else highest cost | GENERIC-DEFERRED — hand-action pick family |

### `cards_nocturne.go`

| Helper | Line | Purpose | Verdict |
|---|---:|---|---|
| `nocturneApplyBoonID` | 205 | Dispatch a Boon ID through the local Boon effect registry | CONTENT — Nocturne local registry content (kept per spec) |
| `nocturneBoon` | 214 | Draw and apply a Boon | CONTENT — Nocturne Boon composition |
| `nocturneApplyHexID` | 411 | Dispatch a Hex ID through the local Hex effect registry | CONTENT — Nocturne local registry content |
| `nocturneHex` | 418 | Draw and apply a Hex to a target | CONTENT — Nocturne Hex composition |
| `nocturneHexOpponent` | 430 | Hex the opponent unless AttackBlocked | CONTENT — attack-gating composition |
| `nocturneRemoveDurationMat` | 442 | Remove first DurationMat entry | COMMON → `RemoveDurationEntry` |
| `nocturneChooseGainUpTo` | 453 | Gain pick up to cost with optional Treasure-only (priority, else fallback) | COMMON → `ChooseGainUpToCost (TreasureOnly=treasureOnly); deviation: old fallback (nocturneGainUpToID) did not skip potion/debt cards, canonical does` |
| `nocturneChooseTrash` | 467 | Trash pick: beneficial priorities, else curse/estate/copper, else sorted first in hand | GENERIC-DEFERRED — trash-picker family |
| `nocturneRevealTopDiscardUnwanted` | 487 | Reveal top n: discard curse/estate, restack keepers on top in order | CONTENT — card-effect deck manipulation composition |
| `nocturneGainUpToID` | 504 | Fallback-only gain pick: highest cost <= max, optional Treasure-only/exclusion, alphabetical tie-break | COMMON → `ChooseGainUpToCost(nil owner, …) preserves the no-priority shape; deviation: canonical skips potion/debt cards, old fallback did not` |
| `nocturneCountInPlay` | 522 | Count copies of an ID in play | COMMON → `countInPlay (pre-existing in mechanics.go)` |
| `nocturnePlayUnplayedAction` | 536 | Play an Action from hand that is not already in play (excludeID honored) | CONTENT — the not-yet-in-play condition is the calling cards' rule; inner free-play order matches PlayCardFromHandFree but the search stays |
| `nocturneSortedHandIDs` | 573 | Distinct in-hand IDs with positive count, sorted | COMMON → `SortedHandIDs` |

### `cards_plunder.go`

| Helper | Line | Purpose | Verdict |
|---|---:|---|---|
| `plunderIsLoot` | 123 | Is this ID in the Loot set? | CONTENT — Loot set content (use as Accept predicate at gain sites) |
| `plunderGainLoot` | 134 | Gain a random available Loot (pile-empty accounting neutralized) | CONTENT — Loot pool content (kept prefixed per spec) |
| `plunderTrashFromHand` | 182 | TrashCardFromHand, or manual Hand/Cards decrement when kingdom is nil | CONTENT — nil-kingdom manual-trash fallback is plunder hook-avoidance content |
| `plunderAppendDurationMat` | 191 | Append qty copies of an ID to DurationMat | GENERIC-DEFERRED — trivial zone-append primitive |
| `plunderRemoveDurationMat` | 200 | Remove first DurationMat entry | COMMON → `RemoveDurationEntry` |
| `plunderCountDurationMat` | 210 | Count copies of an ID on DurationMat | GENERIC-DEFERRED — slice-count pattern family |
| `plunderRemoveAllDurationMat` | 221 | Remove every copy of an ID from DurationMat | GENERIC-DEFERRED — distinct from RemoveDurationEntry (first copy only) |
| `plunderRemoveFromCardsInPlay` | 233 | Remove first copy from CardsInPlay | COMMON → `RemoveOneFromPlay` |
| `plunderTrashInPlayCopy` | 250 | Remove from play, decrement owned, record in trash (no hooks) | GENERIC-DEFERRED — trash-in-play primitive (Dark Ages variant adds hook firing + reaction) |
| `plunderSetAsideContains` | 262 | Is ID in SetAside? | GENERIC-DEFERRED — generic-deferred slice-membership pattern |
| `plunderPickSetAsideCard` | 277 | Pick a hand card to set aside: discard-choice, else curse/estate/duchy/copper, else alphabetical | GENERIC-DEFERRED — set-aside pick family (picks from hand despite the name) |
| `plunderDefaultSetAsideAmount` | 306 | Hand count excluding one ID, capped at max (max<0 => 0) | GENERIC-DEFERRED — amount-default computation family |
| `plunderSetAsideUpTo` | 325 | Set aside up to n picked hand cards, excluding one ID | GENERIC-DEFERRED — loop composition over plunderPickSetAsideCard |
| `plunderEnlargeOnce` | 340 | Enlarge: trash mandatory pick, gain up to trashed cost+$2 | CONTENT — Enlarge card composition; inner gain pick rewires to GainUpToCost (Accept=not-Loot) subject to the priority-only deviation |
| `plunderMoveGainedToDeckTop` | 357 | Move a just-gained copy to deck top from discard/hand/exile, or already-top | COMMON → `TopdeckGainedCard; deviations: old code checked Exile before the deck-top test and never touched SetAside (canonical adds SetAside and keeps risingsun order)` |
| `plunderPlayGainedTreasure` | 386 | Play a just-gained Treasure found in discard/hand/exile/deck-top | GENERIC-DEFERRED — zone-search gained-treasure primitive; not covered by PlayCardFromDiscardFree (more source zones, treasure-specific) |
| `plunderRemoveFromDiscard` | 415 | Remove most recent discard copy | GENERIC-DEFERRED — identical to alliesRemoveFromDiscard |
| `plunderPlayActionFree` | 432 | Play a card from hand free without type checks | COMMON → `PlayCardFromHandFree; deviation: old code played any in-hand card with a PlayAction (no Action-type requirement) — sweep must verify callsites are Actions` |
| `plunderSpellScrollEffect` | 459 | Spell Scroll: trash self, gain $6 to hand, play it free | CONTENT — card composition; inner gain/play rewires subject to deviations |
| `plunderPickActionFromHand` | 483 | Action in hand: ActionPlayPriority, else highest cost | GENERIC-DEFERRED — hand-action pick family |
| `plunderPickAttackFromHand` | 512 | Attack in hand: ActionPlayPriority (Action+Attack), else highest-cost Attack | GENERIC-DEFERRED — hand-action pick family; note its fallback requires Attack only, not Action |
| `plunderChooseTreasureGain` | 544 | Treasure gain below an exclusive cost bound, Loot excluded, fallback by Coin value | CONTENT — Coin-value (not cost) fallback + exclusive bound + Loot exclusion are not expressible in the canonical picker |
| `plunderChooseActionGain` | 590 | Action gain with no cost bound: BuyPriority, else highest-cost Action | GENERIC-DEFERRED — unbounded-cost variant of the gain-pick family; deferred (canonical needs a huge maxCost to approximate) |
| `plunderManualTrash` | 636 | Decrement Hand and Cards without recording trash or firing hooks | CONTENT — plunder nil-kingdom trash fallback content |
| `plunderPickHandCard` | 648 | Hand discard pick: curse/estate/duchy/copper, else alphabetical first | GENERIC-DEFERRED — hand discard-pick family |
| `plunderDiscardUpToOwner` | 667 | Discard up to n via plunderPickHandCard | GENERIC-DEFERRED — loop composition over the deferred hand pick |
| `plunderChooseGainUpToCost` | 681 | Priority-only gain pick up to cost, Loot excluded | COMMON → `ChooseGainUpToCost with Accept = not-Loot; MAJOR deviation: old code has NO fallback (returns empty without a priority hit) and panics on unknown/nil-condition priorities` |
| `plunderCardScore` | 704 | Heuristic card score: Coin*10+Cost, Action/Victory/curse adjustments | CONTENT — plunder pick heuristic content |
| `plunderMostCommonAction` | 718 | Most-copied Action in hand, excluding one ID | GENERIC-DEFERRED — most-common-in-hand pick family (cf. mechanics.go mostCommonCard over owned cards) |
| `plunderPutBackOnTop` | 737 | Put a slice back on deck top preserving order | GENERIC-DEFERRED — deck-restack primitive family |

### `cards_renaissance.go`

| Helper | Line | Purpose | Verdict |
|---|---:|---|---|
| `renaissanceTrashMandatory` | 910 | Trash one card via mandatory priorities (WeakestInHand when no priorities), returning it | GENERIC-DEFERRED — trash-picker family; inner weakest fallback rewires to WeakestInHand |
| `renaissanceChooseGainUpTo` | 936 | Gain pick up to cost, optional Treasure-only (chooseBuyUpToCost, else highest fallback) | COMMON → `ChooseGainUpToCost (TreasureOnly=treasureOnly) — closest to verbatim; only nil-Condition/unknown-ID handling is safer` |
| `renaissancePatronCoffers` | 974 | Count patron copies in revealed cards into Coffers | CONTENT — Patron card content |
| `renaissanceBorderGuardKeepIndex` | 987 | Border Guard: index of best revealed card to keep (Action +100, Treasure +50) | CONTENT — card-specific reveal scoring |
| `renaissanceDiscardCardToHand` | 1011 | Move best discard-pile card (Action +100 / Treasure +50 + Cost) to hand | CONTENT — scoring weights are card content |
| `renaissanceVillainDiscardChoice` | 1053 | Villain discard choice: discard-priority pick if it costs >=$2, else cheapest >=$2 | CONTENT — cost>=2 threshold is Villain attack content |
| `renaissanceImproveCleanup` | 1087 | Improve cleanup: trash highest-cost Action in play, gain exact+1 | CONTENT — Improve composition (inner exact pick already uses mechanics.go gainByExactCost) |
| `renaissanceRemoveDurationMatEntry` | 1125 | Remove first DurationMat entry | COMMON → `RemoveDurationEntry` |
| `renaissanceScepterReplayTarget` | 1138 | Scepter: last non-Command Action in play with an effect | CONTENT — Scepter target rule content |
| `renaissanceSilkMerchantTokens` | 1154 | Silk Merchant: +1 Coffer, +1 Villager | CONTENT — +1/+1 effect stub is card content |
| `renaissanceTreasurerDefaultMode` | 1163 | Treasurer default mode from trash Treasure presence (mode strings) | CONTENT — mode-string default is card content — preserve exactly at sweep |
| `renaissanceTreasurerGainFromTrash` | 1178 | Gain best Treasure from trash to hand (manual accounting) | CONTENT — Treasurer composition (no trash-hook path) |
| `renaissanceTreasurerTrashHand` | 1212 | Trash a Treasure from hand: trash priorities, else cheapest | CONTENT — Treasurer composition; inner pick is the deferred trash-picker family |
| `renaissanceWeakestInHand` | 1249 | Weakest hand card scoring: Cost*10, curse -1000, Victory -100, copper -50, alphabetical ties | COMMON → `WeakestInHand (verbatim scoring)` |
| `renaissanceWeakestVictoryInHand` | 1280 | Cheapest Victory card in hand (curse excluded), alphabetical ties | GENERIC-DEFERRED — weakest-by-type pick family; WeakestInHand scoring does not reproduce it |
| `renaissancePlayFromHandFree` | 1311 | Play an Action from hand free (via PlayActionFromHand refund, else manual) + reserve | COMMON → `PlayCardFromHandFree; MAJOR deviations: old code fires CallReserve(after_action) and invokes PlayAction before the hand/in-play move — canonical does neither (sweep may wrap with an explicit CallReserve)` |
| `renaissanceIsFirstActionGainThisTurn` | 1345 | Exactly one Action has been gained this turn | CONTENT — Innovation first-gain condition content |
| `renaissancePlayGainedCardFree` | 1368 | Find a just-gained card in discard/deck-top/exile/set-aside, then play it free from hand | GENERIC-DEFERRED — zone-search gained-card primitive (source order differs from plunderPlayGainedTreasure); future PlayGainedCardFree |
| `renaissanceMoveHighestCostToTop` | 1411 | Move highest-cost deck card to the top | GENERIC-DEFERRED — deck-manipulation primitive family |
| `renaissanceSinisterPlotTurnStart` | 1445 | Sinister Plot turn start: accumulate marker tokens, draw at threshold | CONTENT — project content incl. its threshold/marker constants |

### `cards_risingsun.go`

| Helper | Line | Purpose | Verdict |
|---|---:|---|---|
| `risingsunCountInPlayIncludingSelf` | 86 | In-play count of ID, minimum 1 (self not yet appended) | CONTENT — encodes the PlayAction-before-append engine quirk for Rising Sun counters; keep content |
| `risingsunSingletonCount` | 96 | Distinct in-play IDs occurring once, counting self if absent | CONTENT — card-condition counting content |
| `risingsunGainUpTo` | 117 | Gain up to cost via chooseBuyUpToCost only | COMMON → `GainUpToCost (GainToDiscard); deviation: old code is priority-ONLY (no fallback), canonical falls back to highest cost` |
| `risingsunGainMoreThanCoin` | 129 | Gain highest-cost card costing more than a threshold (no priority phase) | CONTENT — threshold + no-priority shape is card content |
| `risingsunHasActionInTrash` | 165 | Does the trash pile contain an Action? | GENERIC-DEFERRED — trash-membership predicate family |
| `risingsunDistinctTypesInPlay` | 177 | Distinct known card types present in play | GENERIC-DEFERRED — type-set counting (mechanics.go distinctInPlayCount counts distinct IDs, not types) |
| `risingsunHandHasDuplicate` | 199 | Does hand contain any duplicated ID? | GENERIC-DEFERRED — hand-shape predicate family (inverse of hasAllUniqueInHand) |
| `risingsunProphecyActivated` | 210 | Is a prophecy ID in ActivatedProphecies? | GENERIC-DEFERRED — prophecy activation membership; future common ProphecyActivated |
| `risingsunAfterAttack` | 226 | Approaching Army: +1 Coin after this file's attacks when activated | CONTENT — prophecy-specific rider |
| `risingsunRemoveOneFromSlice` | 240 | Remove first copy from a *[]string zone | GENERIC-DEFERRED — generic slice removal (cf. adventuresRemoveOneCopy value form) |
| `risingsunTopDeckGained` | 261 | Move just-gained copy to deck top (discard/hand/deck-top/exile/set-aside) | COMMON → `TopdeckGainedCard (returns bool; no IsCard guard canonically)` |
| `risingsunSetAsideGained` | 285 | Move a just-gained copy to SetAside from discard/hand/deck-top/exile | GENERIC-DEFERRED — mirror of TopdeckGainedCard for the SetAside destination; future MoveGainedCardToSetAside |
| `risingsunPlaySetAsideAtTurnStart` | 327 | Play every set-aside Action/Treasure at turn start (snapshot) | CONTENT — Rising Sun set-aside timing composition |
| `risingsunGrowthChain` | 369 | Growth: repeatedly gain a Treasure costing $1 less | CONTENT — prophecy chain composition (inner picks via risingsunGainCardWhere) |
| `risingsunDiscardUpTo` | 392 | Discard up to n via mandatory discard priorities (0 without priorities) | GENERIC-DEFERRED — discard-loop family; stricter nil handling than darkagesDiscardUpTo |
| `risingsunDivineWindSeed` | 412 | FNV-style seed of supply/trash/activated state | CONTENT — Divine Wind determinism content |
| `risingsunDivineWind` | 480 | Divine Wind: re-deal the kingdom from the state seed | CONTENT — prophecy re-setup composition |
| `risingsunChooseCardWhere` | 582 | Gain pick up to cost satisfying a predicate (priority, else highest fallback) | COMMON → `ChooseGainUpToCost (Accept=where) — closest to verbatim canonical (deviation: old code panics on a nil predicate, canonical nil Accept = any)` |
| `risingsunGainCardWhere` | 630 | ChooseCardWhere pick, gained to discard, returning the ID | COMMON → `GainUpToCost (Accept=where) loses the returned ID — sweep callers that need the ID must use ChooseGainUpToCost + Gain` |
| `risingsunGainActionToHand` | 644 | Gain highest Action to hand using ActionPlayPriority (not BuyPriority) | CONTENT — priority-list choice and to-hand destination are this heuristic's content; canonical BuyPriority picker would change picks |
| `risingsunCountActionsInPlay` | 690 | Count Action cards in play | GENERIC-DEFERRED — copies-by-type counting family (adventuresCountInPlay) |
| `risingsunHasGainedThisTurn` | 701 | Was ID gained this turn? | GENERIC-DEFERRED — GainedThisTurn membership accessor family |

## 3. Old -> new mapping (per call-site family)

| Old helper (family) | New call | Option combo / notes |
|---|---|---|
| darkagesPickUpTo / darkagesGainUpTo / darkagesGainUpToTopDeck / darkagesPickUpToFallback | ChooseGainUpToCost / GainUpToCost | `Accept: func(c *Card) bool { return !darkagesNonSupply(c.ID) }`; dest Discard or TopDeckDest. Deviation: old priority phase is abandoned entirely when its first hit is non-supply; canonical continues down BuyPriority. Fallback-only sites may pass a priorities-free owner to ChooseGainUpToCost. |
| darkagesGainActionExact | ChooseGainExactCost + Gain | `actionOnly=true`, then `owner.Gain`. Deviations: old code is alphabetical-only with a non-supply exclusion; canonical is priority-first with no non-supply exclusion. |
| darkagesJunkRank / darkagesIsJunk | JunkRank | verbatim; unknown IDs return 2 (old panicked via MustCard). `darkagesIsJunk` sweeps to `JunkRank(id) <= 1`, NOT IsJunkTrash. |
| darkagesIsLowValueTrash | IsJunkTrash | union is strictly broader (adds expensive Victory). Sites needing exact low-value semantics (darkagesChooseForagerTrash) must keep the old predicate or get an approved deviation. |
| darkagesDiscardJunkUpTo / darkagesJunkCountInHand | DiscardJunkUpTo / JunkCountInHand | union predicate (copper + <=$2 cards + expensive Victory now count/discard) and DiscardJunkUpTo forwards opponent/kingdom to discard hooks (old used nil). Approval needed; DA tests may pin old counts. |
| adventuresGainUpTo | ChooseGainUpToCost | `ActionOnly=actionOnly`. Near-verbatim (old already nil-Condition-tolerant). |
| alchemyGainActionUpTo | ChooseGainUpToCost | `ActionOnly=true`. Deviations: canonical also skips Debt cards (old checked Potion only) and is nil-safe. |
| nocturneChooseGainUpTo / renaissanceChooseGainUpTo | ChooseGainUpToCost | `TreasureOnly=treasureOnly`. Renaissance is near-verbatim; nocturne fallback gains potion/debt exclusion (old nocturneGainUpToID had none). |
| nocturneGainUpToID | ChooseGainUpToCost (owner=nil) | `TreasureOnly`, `ExcludeID` as before. Passing a nil owner preserves the no-priority shape; potion/debt exclusion is the only deviation. Callers then Gain the returned ID themselves as today. |
| plunderChooseGainUpToCost | ChooseGainUpToCost | `Accept: func(c *Card) bool { return !plunderIsLoot(c.ID) }`. MAJOR: old code is priority-only with no fallback; canonical adds a fallback. Enlarge/SpellScroll gain more often after sweep — needs test review/approval. |
| risingsunGainUpTo | GainUpToCost | `GainToDiscard`, no options. MAJOR: old code is priority-only; canonical adds fallback. |
| risingsunChooseCardWhere / risingsunGainCardWhere | ChooseGainUpToCost / GainUpToCost | `Accept=where`. Near-verbatim. GainCardWhere callers needing the gained ID must choose-then-Gain (GainUpToCost returns only bool). |
| empiresGainUpTo | GainUpToCost | `Accept=accept`, `GainToDiscard`. MAJOR: old code has no priority phase; canonical is priority-first. To preserve exactly, sweep as ChooseGainUpToCost(nil-owner, Accept) + Gain, accepting only the (already identical) potion/debt skip. |
| menagerieGainUpToDifferent | GainUpToCost | `ExcludeID=exclude`, `GainToDiscard`. Deviations: silver-only fallback becomes highest-cost; potion/debt cards become ineligible. |
| menagerieGainNonVictoryUpTo | GainUpToCost | `Accept: not Victory`, `GainToDiscard`. Deviations: silver-only fallback becomes highest-cost non-Victory; potion/debt become ineligible; unknown priority IDs no longer panic. |
| guildsExactCostAction | ChooseGainExactCost | `actionOnly=true`; caller Gains the ID (old returned a string). Deviations: Conditions now honored, potion/debt now skipped. |
| alliesSortedHandIDs / darkagesSortedHandIDs / nocturneSortedHandIDs | SortedHandIDs | exact. |
| darkagesSortedSupplyIDs | SortedSupplyIDs | exact (empty piles included). |
| alliesRemoveOneFromPlay / darkagesRemoveFromPlay / plunderRemoveFromCardsInPlay | RemoveOneFromPlay | exact (first copy). |
| empiresRemoveDurationEntry / menagerieRemoveDurationEntry / nocturneRemoveDurationMat / plunderRemoveDurationMat / renaissanceRemoveDurationMatEntry / alliesRemoveOneFromDurationMat | RemoveDurationEntry | exact for the void variants; allies variant returned bool — sweep drops it. |
| menageriePopSetAside (+ alliesTakeRoyalGalleyTarget) | PopSetAside | exact for menageriePopSetAside (nil pred = any). RoyalGalley: pred = IsCard && Action && !Duration. |
| risingsunTopDeckGained / plunderMoveGainedToDeckTop | TopdeckGainedCard | risingsun: near-exact (bool instead of void; no IsCard guard). Plunder: Exile is now checked after the deck-top test (risingsun order) and SetAside copies will also move — deviation, likely unobservable at current callsites, verify. |
| alliesPlayFree (hand, Action callsites) | PlayCardFromHandFree | Action callsites only. Hand-Treasure callsites (e.g. Sunken Treasure) are NOT covered and must stay/content-wrap. Old code did not require the Action type. |
| alliesPlayFree (fromDiscard=true callsites) | PlayCardFromDiscardFree | Action/Treasure from most-recent discard copy. Deviation: non-Action/non-Treasure cards are now rejected before mutation (old appended and returned true). |
| renaissancePlayFromHandFree | PlayCardFromHandFree | MAJOR deviations: old fires CallReserve(after_action) once on success and invokes PlayAction before the hand/in-play move; canonical does neither. Sweep may wrap: PlayCardFromHandFree + explicit CallReserve(after_action,...) — Piazza/Innovation tests must confirm. |
| plunderPlayActionFree | PlayCardFromHandFree | order matches (Hand--, append, PlayAction); old had no Action-type check — verify callsites are Actions. |
| menageriePlayReactionFromHand | PlayCardFromHandFree | order matches; canonical requires Action type (current reaction cards qualify — verify). |
| renaissanceWeakestInHand | WeakestInHand | verbatim scoring. |
| nocturneCountInPlay | countInPlay (mechanics.go) | exact; pre-existing common helper, no new code. |

Families with a MAJOR deviation (empiresGainUpTo, plunderChooseGainUpToCost,
risingsunGainUpTo, renaissancePlayFromHandFree) must not be swept silently: either
preserve the old shape with the choose+Gain two-step noted above, or land the
deviation with updated tests and coordinator approval in the same wave.

## 4. Semantic differences between old variants (decision log)

- **Priority phase presence varies**: priority-then-fallback (adventures, alchemy,
  nocturne, renaissance, risingsunChooseCardWhere), priority-only (plunderChooseGainUpToCost,
  risingsunGainUpTo, menagerieGainUpToDifferent, menagerieGainNonVictoryUpTo,
  guildsExactCostAction), no-priority fallback-only (empiresGainUpTo, nocturneGainUpToID,
  darkagesGainActionExact, darkagesGainVictoryUpTo, darkagesGainAttack, plunderChooseTreasureGain's
  fallback ranking by Coin). Canonical is always priority-then-fallback.
- **Fallback varies**: highest cost (most), silver-only (menagerie pair), alphabetical-first
  (darkagesGainActionExact, guildsExactCostAction), cheapest (darkagesGainAttack),
  Coin-then-Cost (plunderChooseTreasureGain). Canonical fallback is highest cost,
  alphabetical ties (`Cheapest` flips to lowest).
- **Potion/debt filtering varies**: skipped by most, ignored by nocturneGainUpToID's
  fallback, guildsExactCostAction, both menagerie gain helpers, darkagesGainAttack,
  and (debt only) alchemyGainActionUpTo. Canonical always skips both.
- **Condition/nil handling varies**: several old helpers call `priority.Condition` or
  `MustCard(priority.CardID)` unguarded (panic on nil Condition, unknown ID, or nil
  Priorities); adventures/empires-style helpers treat nil Condition as true. Canonical
  treats nil Condition as true and skips unknown IDs.
- **Free-play order/reserve varies**: PlayActionFromHand and renaissancePlayFromHandFree
  invoke the effect before the move and fire reserve hooks; allies/plunder/nocturne
  helpers move first and fire no reserve. Canonical PlayCardFromHandFree moves first,
  no reserve. Effect code that counts hand/in-play (shanty_town, conspirator) observes
  the difference — pinned by ordering tests in common_test.go.
- **Junk definitions vary** (see §1 table): DA rank, DA low-value, Chapel inline. The
  canonical union is broader than all three; JunkRank is kept verbatim.
`TestCommonDeviationsFromOldVariants` in common_test.go pins the load-bearing
differences against the still-present old helpers; the final sweep wave must rewrite
that test lane-by-lane as each old helper is deleted.

## 5. Sweep instructions (per file)

General rules for every sweep wave:

1. Rewire call sites to the §3 mapping, then delete the old helper. Delete only
   when `grep` finds zero callers left in non-test **and** test files (update tests
   in the same wave; the deviation test in common_test.go references old helpers by
   design and must be rewritten as helpers disappear).
2. **Preserve mode strings and defaults exactly**: `ChooseMode`/`ChooseAmount`/`MayDo`
   mode strings, default modes, and amount defaults at every call site are untouched
   by common.go and must not change spelling or default during a sweep. In
   particular Treasurer (`gain_from_trash`/`trash_treasure`), Temple (`temple` amount),
   and Amulet (`coins`/`trash`/`silver`) defaults.
3. **Behavior-identical requirement**: a sweep commit must not change observable
   behavior except where §3/§4 explicitly flags an APPROVED deviation with its test
   updated in the same commit. MAJOR-deviation families need coordinator sign-off
   recorded in the commit/PR description; otherwise use the preserve-shape tricks
   (owner=nil choose + Gain, Accept closures, explicit CallReserve wrap).
4. Mind sound-alike names: canonical `RemoveDurationEntry` returns nothing (the allies
   variant returned bool); `TopdeckGainedCard` returns bool (risingsun's returned void);
   `GainDestination` constants (`GainToHandDest`, `GainToTopDeckDest`) differ from the
   `GainToHand`/`GainToTopDeck` methods.
5. After each file: `gofmt -w` the touched files, `go vet ./...`,
   `go test ./... -count=1`. Remove now-unused imports in the swept file (compiler
   will flag them).

- **`cards_adventures.go`**: Delete `adventuresGainUpTo` after rewiring to ChooseGainUpToCost (ActionOnly passthrough). `adventuresMessengerResolve` keeps its two-player composition but its inner pick should call ChooseGainUpToCost. Deferred/content helpers untouched this wave.
- **`cards_alchemy.go`**: Delete `alchemyGainActionUpTo` after rewiring to ChooseGainUpToCost (ActionOnly=true); flag the new Debt-skip in the commit (Overlord was previously gainable there).
- **`cards_allies.go`**: Delete `alliesSortedHandIDs`, `alliesRemoveOneFromPlay`, `alliesRemoveOneFromDurationMat` (drop bool), `alliesTakeRoyalGalleyTarget` (PopSetAside with Action&&!Duration pred). `alliesPlayFree`: rewire Action-from-hand callsites to PlayCardFromHandFree and discard callsites to PlayCardFromDiscardFree; hand-Treasure callsites (Sunken Treasure family) stay on a content wrapper — do not delete alliesPlayFree until those are accounted for. RoyalGalley's set-aside pop must keep skipping unknown IDs (pred returns false for !IsCard).
- **`cards_base.go`**: Chapel's inline junk count may rewire to JunkCountInHand only with the union deviation approved (it would then count expensive Victory and cheap Actions as junk-default trashes) — otherwise leave Chapel untouched this wave. Recommend deferring; Chapel tests pin junk-only default amount.
- **`cards_cornucopia.go`**: No COMMON deletions this wave (`discardIfAble` is GENERIC-DEFERRED). No change expected; listed for completeness.
- **`cards_darkages.go`**: Delete `darkagesSortedSupplyIDs`, `darkagesSortedHandIDs`, `darkagesRemoveFromPlay`, `darkagesJunkRank`, `darkagesIsJunk` (→ JunkRank<=1), `darkagesGainUpTo`, `darkagesGainUpToTopDeck`, `darkagesPickUpTo`, `darkagesPickUpToFallback` (all with not-darkagesNonSupply Accept; note the priority early-exit deviation), `darkagesGainActionExact` (deviation-flagged). `darkagesIsLowValueTrash`/`darkagesJunkCountInHand`/`darkagesDiscardJunkUpTo`: only sweep with the union-predicate deviation approved and DA tests updated; Forager must keep exact low-value semantics. Keep all CONTENT items (KnightAttack, Ruins/Spoils, reactions, Hermit).
- **`cards_empires.go`**: Delete `empiresRemoveDurationEntry`. `empiresGainUpTo` is MAJOR-deviation (no priority phase): sweep only as owner=nil choose + Gain with Accept, or with approved deviation + updated Charm/Advance tests. Keep Castle/Tax/Gladiator/Donate content; Archive/Donate inner removals rewire to RemoveDurationEntry.
- **`cards_guilds.go`**: Delete `guildsExactCostAction` after rewiring to ChooseGainExactCost (actionOnly=true) + Gain; flag Condition-honoring and potion/debt-skip deviations (Guildhall/Advisor gain tests).
- **`cards_menagerie_expansion.go`**: Delete `menageriePopSetAside`, `menagerieRemoveDurationEntry`. `menagerieGainUpToDifferent`/`menagerieGainNonVictoryUpTo`: deviation-flagged (silver fallback + potion/debt) — needs test review. `menageriePlayReactionFromHand`: PlayCardFromHandFree only after verifying each reaction card is an Action. Keep horse/exile content.
- **`cards_nocturne.go`**: Delete `nocturneSortedHandIDs`, `nocturneRemoveDurationMat`, `nocturneCountInPlay` (→ countInPlay). `nocturneChooseGainUpTo` → ChooseGainUpToCost (TreasureOnly passthrough). `nocturneGainUpToID` → ChooseGainUpToCost with nil owner at its callsites (preserve no-priority shape; potion/debt deviation flagged). Keep Boon/Hex registries and effects content.
- **`cards_plunder.go`**: Delete `plunderRemoveDurationMat`, `plunderRemoveFromCardsInPlay`. `plunderPlayActionFree` → PlayCardFromHandFree after verifying Action callsites. `plunderMoveGainedToDeckTop` → TopdeckGainedCard (verify the Court/Litter gain destination tests; Exile-order deviation). `plunderChooseGainUpToCost` is MAJOR-deviation (priority-only + Loot exclusion): sweep only with approved fallback change and updated Enlarge/SpellScroll tests. Keep Loot content and the Coin-ranked treasure gain.
- **`cards_renaissance.go`**: Delete `renaissanceRemoveDurationMatEntry`, `renaissanceWeakestInHand` (→ WeakestInHand; renaissanceTrashMandatory's fallback rewires to it), `renaissanceChooseGainUpTo` (near-verbatim). `renaissancePlayFromHandFree` is MAJOR-deviation (reserve firing + effect order): sweep only as PlayCardFromHandFree + explicit CallReserve(after_action) wrap with Piazza/Innovation tests confirming, or keep the wrapper. Keep Treasurer mode strings/defaults byte-identical.
- **`cards_risingsun.go`**: Delete `risingsunRemoveOneFromSlice` only when its remaining callsites are rewired (it is GENERIC-DEFERRED, not this wave — leave it). `risingsunTopDeckGained` → TopdeckGainedCard (void→bool call sites drop the result). `risingsunChooseCardWhere` → ChooseGainUpToCost (Accept=where); `risingsunGainCardWhere` callers needing the ID use choose+Gain. `risingsunGainUpTo` is MAJOR-deviation (priority-only) — sweep only with approved fallback + updated tests. Keep DivineWind/Growth/sun-threshold constants content.

Files with no helpers to sweep this wave: `cards_arcana.go`, `cards_hinterlands.go`,
`cards_intrigue.go`, `cards_prosperity.go`, `cards_seaside.go` (registration only),
plus `cards_cornucopia.go` above.

## 6. Verification for this additive wave

- `gofmt` clean on `common.go`/`common_test.go`; `go vet ./...` clean.
- `go test ./... -count=1` passes with all pre-existing tests untouched.
- `common_test.go` covers: priority-first vs fallback, alphabetical ties, Cheapest
  (fallback-only), TreasureOnly/ActionOnly, ExcludeID, Accept in both phases,
  potion/debt exclusion, empty/absent piles, unknown priority IDs, nil safety, exact-cost
  priority vs alphabetical fallback, all three gain destinations, zone helpers
  (first-copy, most-recent, predicates, nil), TopdeckGainedCard precedence incl.
  already-on-top, free-play hand/discard ordering proofs (shanty_town Hand-- first,
  conspirator CardsInPlay first), junk rank/predicate/count, DiscardJunkUpTo junk-first
  alphabetical order ignoring discard priorities, WeakestInHand scoring, and pinned
  deviations vs the old helpers.
