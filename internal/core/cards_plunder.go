package core

import (
	"sort"
	"strconv"
)

// Dominion: Plunder (2022) — 40 Kingdom cards + 15 Loot treasures.
// Texts/costs/types verified against the Dominion Wiki card data
// (dominionstrategy.miraheze.org, Module:<Card> data pages and the
// Plunder (expansion) / Loot contents lists; contents cross-checked
// against the official rulebook).
//
// Phase 3 plug-in (this wave):
//   - Treasures use PlayTreasureFull (owner, opponent, kingdom, qty);
//     PlayTreasure is left nil on every Plunder treasure here.
//     PlayTreasureFromHand prefers PlayTreasureFull and only falls back
//     to PlayTreasure when Full is nil (see player.go), so no
//     double-counting occurs on the engine path; the legacy field is
//     simply never set. Implementations nil-check opponent/kingdom:
//     direct PlayTreasureFromHand calls pass nil for both, in which
//     case kingdom/opponent-dependent clauses (gains, attacks, playing
//     cards with those parameters) are skipped and only the coin/buy
//     part lands. The Coin field is kept consistent with the coins the
//     Full effect itself adds (this engine does not auto-add Coin).
//   - Durations named below use DurationMat + DurationEffect: the
//     play effect appends one mat entry per copy, Cleanup retains the
//     in-play copy, and DurationEffect fires once per entry at the
//     start of the owner's next Turn, removing its own entry when the
//     duration ends (persistent Endless Chalice never removes its).
//   - Jewelled Egg's when-you-trash clause is a real OnTrashEffect and
//     Doubloons' when-gain clause a real OnGainEffect; trashes routed
//     through TrashCardFromHand fire them.
//   - Attacks (Cutthroat, Siren, Trickster, Sword, Frigate's entry)
//     consult AttackBlocked(opponent) before the attack part.
//   - Events (15) are registered as CardTypeEvent cards with
//     EventEffect (see the Events section at the bottom).
//
// Traits (15) — registered (Wave 6; texts verified against
// .wiki-cache/modules/Module_<Trait>.txt, roster Module_Trait.txt):
//   Cheap, Cursed, Fated, Fawning, Friendly, Hasty, Inherited,
//   Inspiring, Nearby, Patient, Pious, Reckless, Rich, Shy, Tireless.
//   All cost $0 and carry CardTypeTrait only: Kingdom.Initialize
//   (supply.go) and KingdomPileIDs (setup.go) both skip Trait cards,
//   so they get no supply pile and no selection slot, and
//   selectTraitsForGame (game.go) attaches at most 2 to distinct
//   Action/Treasure Kingdom piles via Kingdom.Traits. Implemented
//   here: Cheap (TraitCostMod -1), TraitGainEffect for Cursed,
//   Hasty, Nearby, Pious (MayDo-gated) and Rich, and — via the
//   Wave-7 dispatch (trait watcher zone + TraitTurnStartHand /
//   TraitCleanupHand / TraitShuffle / TraitPostDraw / TraitPlay
//   steps; see docs/mechanics-hooks.md "Wave 7") — Fated
//   (TraitShuffleEffect), Fawning (WatchGainEffect on the trait
//   card), Friendly + Patient (TraitCleanupHandEffect; Patient
//   also DurationEffect), Inspiring + Reckless (TraitPlayEffect;
//   Reckless also TraitPostDrawEffect), Shy
//   (TraitTurnStartHandEffect) and Tireless (TraitPostDrawEffect).
//   Inherited stays field-less: it is core setup
//   (applyInheritedTraitSetup in game.go, verified against its
//   module text; see its registration below). TraitBuyEffect is
//   nil on all 15 (no Plunder trait text is buy-triggered;
//   module-verified).
//
// HasCoinInText (Wave 6 / Capitalism): set inline on the 34 Plunder
// Kingdom/Loot cards whose module text.en contains a +$ amount
// (|+|[$] or |+[$]|) or a worth-$ value ([!$]) — the exact ID list
// is pinned by TestPlunderHasCoinInTextList. Capitalism's
// play-as-Treasure path only consumes the flag on non-Treasure
// Actions (player.go playAsTreasure / PlayTreasures), so the
// Treasure/Loot flags are inert there; they record the printed-text
// coin grant the flag names.
//
// Engine approximations (card text itself is implemented as exactly as the
// available API allows; see per-card comments):
//   - CardTypeLoot and CardTypeCommand now exist (Phase-2 types.go):
//     Loot cards carry CardTypeLoot (which also makes Maroon's type
//     count correct for Loot) in addition to being tracked by
//     plunderLootIDs, and Flagship carries CardTypeCommand. All wiki
//     types are recorded.
//   - Wave-3 WatchGainEffect (see docs/mechanics-hooks.md) now fires
//     for watcher cards in CardsInPlay/DurationMat/Hand: Abundance,
//     Cutthroat, Cage, Mining Road, Insignia, Secluded Shrine, Search
//     (pile-empty detection) and Taskmaster's $5-gain flag are wired
//     to it below, each guarded so a copy merely in hand does not fire
//     (see per-card comments). Still no per-Action-play hook exists,
//     so Flagship's replay, Frigate's per-Action attack, Harbor
//     Village's next-Action bonus and Trickster's discard-from-play
//     clause remain documented omissions, as do the Deliver/Mirror/
//     Rush event riders (events are one-shot landscapes with no
//     per-player pending state to key a watcher off).
//   - Gaining Loot: per the wiki Loot rules, gained Loot is revealed and
//     put into your discard pile as usual, which is exactly what
//     plunderGainLoot does via Gain/GainToHand. (It is NOT set aside and
//     returned at cleanup.) Supply approximation: auto-supply gives each
//     Loot its own pile of 10 (see setup.go's NonSupplyPileIDs note);
//     real Loot is one grouped pile of 2 copies of each of the 15 types
//     (wiki-verified: 15 types x2, not 12). plunderGainLoot picks a
//     random available Loot (the real pile is shuffled) and undoes the
//     engine's empty-pile/game-end accounting when a Loot pile empties.
//     Grouped-pile setup remains deferred in setup.go.
//   - Reactions (Mapmaker, Stowaway, Shield) are passive: this engine
//     never invokes reactions. Shield in particular is NOT consulted
//     by mechanics.AttackBlocked (shared file, out of scope here), so
//     Sword/Cutthroat/etc. attacks are guarded by AttackBlocked
//     (Moat in hand / guardian/lighthouse/champion) only.
//   - Wave-5 choice policy: Cage and Grotto set-aside amounts now go
//     through ChooseAmount (defaults reproduce the old up-to-4
//     heuristic; see their per-card comments). Deliberately left
//     unmigrated: Abundance, Cutthroat, Search, Mining Road and
//     Secluded Shrine WatchGain triggers (and Cage's Victory-gain
//     return) are mandatory when triggered — there is no "may" to
//     gate with MayDo; Maroon's trash pick is chooseTrashFromHand-
//     driven (priority-shaped) and Pilgrim's topdeck pick is
//     chooseDiscardCard-driven (priority-shaped which-card pick);
//     Mapmaker's keep-2 and Foray's discard-3-distinct are multi-pick
//     heuristics with no multi-pick policy encoding yet (Mapmaker's
//     kept IDs could in principle be modes, but two picks cannot be
//     expressed with one ChooseMode call); Figurine's duplicate-
//     discard heuristic is left as-is; Quartermaster's alternation
//     is forced by its store state ("choose one" each turn, but the
//     take branch only exists when a card is stored); Prosper's
//     gains are priority-shaped Treasure picks (Gold/Silver).

func init() { registerPlunderCards() }

// plunderLootIDs lists the 15 Loot treasures (wiki-verified).
var plunderLootIDs = []string{
	"amphora", "doubloons", "endless_chalice", "figurehead", "hammer",
	"insignia", "jewels", "orb", "prize_goat", "puzzle_box", "sextant",
	"shield", "spell_scroll", "staff", "sword",
}

var plunderLootSet = func() map[string]bool {
	m := make(map[string]bool, len(plunderLootIDs))
	for _, id := range plunderLootIDs {
		m[id] = true
	}
	return m
}()

func plunderIsLoot(id string) bool { return plunderLootSet[id] }

// plunderGainLoot gains the top card of the (simulated) Loot pile: a
// random Loot with copies remaining, to the discard pile (or hand when
// toHand is set). Returns the gained ID or "". Doubloons' when-gain
// clause (gain a Gold) now fires through Doubloons' real OnGainEffect
// (Gain/GainToHand dispatch it); it is not applied manually here, or
// it would double. Edge case: when plunderGainLoot is called from
// inside another hook (e.g. Jewelled Egg's OnTrashEffect gaining a
// Doubloons), the hookDepth guard suppresses the nested OnGainEffect,
// so that Gold is missed — see docs/mechanics-hooks.md re-entrancy.
func plunderGainLoot(owner *Player, kingdom *Kingdom, toHand bool) string {
	// Ordered Loot queue (see ordered.go): when InitOrderedPiles built
	// the grouped Loot pile, gaining Loot takes the queue front. An
	// exhausted (empty) queue gains nothing — it must NOT fall through
	// to the lazy per-type piles below, or they would resurrect a
	// second Loot pile. Emptying the queue counts as one pile for the
	// 3-pile end condition (RemoveFromSupply), unlike a single lazy
	// per-type pile emptying, which the legacy path still neutralizes.
	if kingdom != nil {
		if queue, queued := kingdom.OrderedQueues["loot"]; queued {
			if len(queue) == 0 {
				return ""
			}
			id := queue[0]
			ok := false
			if toHand {
				ok = owner.GainToHand(kingdom, id, 1)
			} else {
				ok = owner.Gain(kingdom, id, 1)
			}
			if !ok {
				return ""
			}
			return id
		}
	}
	var available []string
	for _, id := range plunderLootIDs {
		pile := kingdom.Supply[id]
		if pile == nil {
			kingdom.Supply[id] = &SupplyPile{CardID: id, Count: 2}
			pile = kingdom.Supply[id]
		}
		if pile.Count > 0 {
			available = append(available, id)
		}
	}
	if len(available) == 0 {
		return ""
	}
	id := available[0]
	if owner.Rng != nil {
		id = available[owner.Rng.Intn(len(available))]
	}
	pileBefore := kingdom.Supply[id].Count
	emptyBefore := kingdom.EmptyPilesTo
	stateBefore := kingdom.GameState
	ok := false
	if toHand {
		ok = owner.GainToHand(kingdom, id, 1)
	} else {
		ok = owner.Gain(kingdom, id, 1)
	}
	if !ok {
		return ""
	}
	if pileBefore == 1 && kingdom.Supply[id].Count == 0 {
		// Emptying a Loot pile must not count as emptying a Supply pile.
		if kingdom.EmptyPilesTo < emptyBefore {
			kingdom.EmptyPilesTo = emptyBefore
		}
		kingdom.GameState = stateBefore
	}
	return id
}

// plunderAppendDurationMat puts qty copies of id on the owner's
// DurationMat (one entry per copy kept in play across Cleanup).
func plunderAppendDurationMat(owner *Player, id string, qty int) {
	for i := 0; i < qty; i++ {
		owner.DurationMat = append(owner.DurationMat, id)
	}
}

// plunderCountDurationMat counts entries equal to id on the mat.
func plunderCountDurationMat(owner *Player, id string) int {
	n := 0
	for _, mid := range owner.DurationMat {
		if mid == id {
			n++
		}
	}
	return n
}

// plunderRemoveAllDurationMat removes every entry equal to id.
func plunderRemoveAllDurationMat(owner *Player, id string) {
	kept := owner.DurationMat[:0]
	for _, mid := range owner.DurationMat {
		if mid != id {
			kept = append(kept, mid)
		}
	}
	owner.DurationMat = kept
}

// plunderTrashInPlayCopy trashes one copy of id that is in play (its
// DurationMat entry, if any, is the caller's to remove or retain as a
// pending marker): the copy leaves CardsInPlay, ownership (Cards)
// drops by one, and the copy lands in the kingdom Trash pile when a
// kingdom is available. Used for Cage/Search (WatchGain triggers) and
// Cabin Boy (DurationEffect), where the card being trashed is in play,
// not in hand, so TrashCardFromHand cannot be used.
func plunderTrashInPlayCopy(owner *Player, kingdom *Kingdom, id string) bool {
	RemoveOneFromPlay(owner, id)
	if owner.Cards[id] < 1 {
		return false
	}
	owner.Cards[id]--
	if kingdom != nil {
		kingdom.AddTrash(id, 1)
	}
	return true
}

func plunderSetAsideContains(owner *Player, id string) bool {
	for _, sid := range owner.SetAside {
		if sid == id {
			return true
		}
	}
	return false
}

// plunderPickSetAsideCard picks a heuristic card to set aside: the
// normal discard choice (chooseDiscardCard) when it is not the excluded
// card, else curse/estate/duchy/copper, else the alphabetically first
// remaining card. exclude matters because PlayAction/PlayTreasureFull
// run before the engine removes the played copy from hand, so the
// played card itself is still sitting in Hand during its own effect.
func plunderPickSetAsideCard(owner, opponent *Player, kingdom *Kingdom, exclude string) string {
	if pick := chooseDiscardCard(owner, opponent, kingdom, false); pick != "" && pick != exclude && owner.Hand[pick] > 0 {
		return pick
	}
	for _, pref := range []string{"curse", "estate", "duchy", "copper"} {
		if pref != exclude && owner.Hand[pref] > 0 {
			return pref
		}
	}
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 && id != exclude {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	sort.Strings(ids)
	return ids[0]
}

// plunderDefaultSetAsideAmount is the Wave-5 default amount for the
// Cage/Grotto "set aside up to 4" choices: the pre-Wave-5 heuristic
// always set aside as many cards as possible (up to 4), using
// plunderPickSetAsideCard and excluding the played card's ID (copies
// of it still in hand during its own effect). Counting hand cards
// other than exclude reproduces exactly how many picks
// plunderSetAsideUpTo could make before Wave 5.
func plunderDefaultSetAsideAmount(owner *Player, exclude string, max int) int {
	if max < 0 {
		max = 0
	}
	n := 0
	for id, count := range owner.Hand {
		if count > 0 && id != exclude {
			n += count
		}
	}
	if n > max {
		return max
	}
	return n
}

// plunderSetAsideUpTo moves up to n cards from hand to the SetAside
// zone (the real cards, not discard stand-ins) and returns how many
// were set aside.
func plunderSetAsideUpTo(owner, opponent *Player, kingdom *Kingdom, n int, exclude string) int {
	setAside := 0
	for i := 0; i < n; i++ {
		pick := plunderPickSetAsideCard(owner, opponent, kingdom, exclude)
		if pick == "" || !owner.SetAsideFromHand(pick) {
			break
		}
		setAside++
	}
	return setAside
}

// plunderEnlargeOnce resolves one Enlarge iteration: trash a card from
// hand and gain one costing up to $2 more than it (the choice/gain
// heuristics are the card's documented ones).
func plunderEnlargeOnce(owner, opponent *Player, kingdom *Kingdom) {
	trash := owner.chooseTrashFromHand(opponent, kingdom, true)
	if trash == "" {
		return
	}
	trashed := false
	if kingdom != nil {
		trashed = owner.TrashCardFromHand(kingdom, trash, 1)
	} else {
		trashed = plunderManualTrash(owner, trash)
	}
	if !trashed {
		return
	}
	if gain := ChooseGainUpToCost(owner, opponent, kingdom, MustCard(trash).Cost+2, GainOptions{Accept: func(c *Card) bool { return !plunderIsLoot(c.ID) }}); gain != "" {
		_ = owner.Gain(kingdom, gain, 1)
	}
}

// plunderPlayGainedTreasure plays a just-gained Treasure for Mining
// Road: the gained copy is located in discard (usual Gain), hand
// (GainToHand), Exile (GainToExile), or on top of the deck
// (GainToTopDeck), moved into hand, and played via
// playTreasureFromHand. The WatchGain signature carries no opponent
// (other is the gainer), so the gained Treasure's PlayTreasureFull
// receives a nil opponent: opponent-dependent clauses (e.g. Sword's
// attack) are skipped, coin/buy parts still land. Nested gains made
// by the played Treasure do not fire watchers (hookDepth guard).
func plunderPlayGainedTreasure(owner *Player, kingdom *Kingdom, gainedID string) bool {
	if owner.Hand == nil {
		owner.Hand = map[string]int{}
	}
	if plunderRemoveFromDiscard(owner, gainedID) {
		owner.Hand[gainedID]++
		return owner.playTreasureFromHand(gainedID, 1, nil, kingdom)
	}
	if owner.Hand[gainedID] > 0 {
		return owner.playTreasureFromHand(gainedID, 1, nil, kingdom)
	}
	for i, id := range owner.Exile {
		if id == gainedID {
			owner.Exile = append(owner.Exile[:i], owner.Exile[i+1:]...)
			owner.Hand[gainedID]++
			return owner.playTreasureFromHand(gainedID, 1, nil, kingdom)
		}
	}
	if len(owner.Deck) > 0 && owner.Deck[0] == gainedID {
		owner.Deck = owner.Deck[1:]
		owner.Hand[gainedID]++
		return owner.playTreasureFromHand(gainedID, 1, nil, kingdom)
	}
	return false
}

// plunderRemoveFromDiscard removes one copy of id from the discard
// pile slice. Returns false when absent. Ownership (Cards) is
// unchanged, as when a card is taken out of discard to be played.
func plunderRemoveFromDiscard(owner *Player, id string) bool {
	for i := len(owner.Discard) - 1; i >= 0; i-- {
		if owner.Discard[i] == id {
			owner.Discard = append(owner.Discard[:i], owner.Discard[i+1:]...)
			return true
		}
	}
	return false
}

// plunderSpellScrollEffect resolves one Spell Scroll: trash this
// copy, gain a card costing up to $6 (cheaper than $7*; Loot
// excluded as non-Supply) to hand, and play it free if it is an
// Action or Treasure. The gained card goes to hand instead of
// discard (documented approximation) so it can be played
// immediately; playing it costs no Action, as in the real game.
// Self-trash timing: the engine runs this effect before moving the
// played copy hand -> CardsInPlay (PlayActionFromHand and
// playTreasureFromHand both decrement Hand and append to
// CardsInPlay afterwards), so the trash here records ownership /
// Trash-pile bookkeeping (Cards--, AddTrash) and leaves the Hand
// decrement to the caller — the trashed copy briefly reappears in
// CardsInPlay (shared artifact of self-trashing played cards).
// A nil kingdom (direct PlayTreasureFromHand) cannot gain, so the
// whole effect is skipped.
func plunderSpellScrollEffect(owner, opponent *Player, kingdom *Kingdom) {
	if kingdom == nil {
		return
	}
	kingdom.AddTrash("spell_scroll", 1)
	owner.Cards["spell_scroll"]--
	gain := ChooseGainUpToCost(owner, opponent, kingdom, 6, GainOptions{Accept: func(c *Card) bool { return !plunderIsLoot(c.ID) }})
	if gain == "" {
		return
	}
	if !owner.GainToHand(kingdom, gain, 1) {
		return
	}
	gained := MustCard(gain)
	if gained.HasType(CardTypeTreasure) {
		_ = owner.playTreasureFromHand(gain, 1, opponent, kingdom)
	} else if gained.HasType(CardTypeAction) {
		PlayCardFromHandFree(owner, opponent, kingdom, gain)
	}
}

// plunderSetAsideGained moves one just-gained copy of gainedID into
// the owner's SetAside zone (Hasty's "set it aside"). Destination
// heuristic mirrors TopdeckGainedCard / risingsunSetAsideGained: the
// gained copy is located in discard (usual Gain), hand (GainToHand),
// on top of the deck (GainToTopDeck or a watcher topdecking it), or
// Exile (GainToExile), in that order; if it is already in SetAside
// (a watcher moved it there) it counts as set aside without a second
// copy. Cards ownership is unchanged. Returns false when no copy
// can be located (e.g. a watcher returned it to its pile), in which
// case Hasty sets nothing aside.
func plunderSetAsideGained(owner *Player, gainedID string) bool {
	if owner == nil || !IsCard(gainedID) {
		return false
	}
	for i := len(owner.Discard) - 1; i >= 0; i-- {
		if owner.Discard[i] == gainedID {
			owner.Discard = append(owner.Discard[:i], owner.Discard[i+1:]...)
			owner.SetAside = append(owner.SetAside, gainedID)
			return true
		}
	}
	if owner.Hand[gainedID] > 0 {
		return owner.SetAsideFromHand(gainedID)
	}
	if len(owner.Deck) > 0 && owner.Deck[0] == gainedID {
		owner.Deck = owner.Deck[1:]
		owner.SetAside = append(owner.SetAside, gainedID)
		return true
	}
	for i, id := range owner.Exile {
		if id == gainedID {
			owner.Exile = append(owner.Exile[:i], owner.Exile[i+1:]...)
			owner.SetAside = append(owner.SetAside, gainedID)
			return true
		}
	}
	for _, id := range owner.SetAside {
		if id == gainedID {
			return true // already set aside by a watcher
		}
	}
	return false
}

// plunderPopHastySetAside removes and returns the first SetAside
// entry belonging to a pending Hasty play: a card whose pile is
// traited Hasty in this kingdom. With a nil kingdom the trait
// cannot be checked, so the first Action/Treasure set-aside entry
// is taken instead (documented fallback for direct calls). The
// shared, ungrouped SetAside remains a collision risk with the
// Cage/Grotto/Quartermaster stores in this file (see their
// comments): a Hasty card consumed by one of those effects before
// its turn start simply fails to pop here.
func plunderPopHastySetAside(owner *Player, kingdom *Kingdom) (string, bool) {
	if owner == nil {
		return "", false
	}
	for i, id := range owner.SetAside {
		matched := false
		if kingdom == nil {
			matched = IsCard(id) && (MustCard(id).HasType(CardTypeAction) || MustCard(id).HasType(CardTypeTreasure))
		} else if traitID, ok := kingdom.TraitOf(id); ok && traitID == "hasty" {
			matched = true
		}
		if matched {
			owner.SetAside = append(owner.SetAside[:i], owner.SetAside[i+1:]...)
			return id, true
		}
	}
	return "", false
}

// --- Wave-7 trait helpers (Phase 7B plug-in) ---

// plunderTraitTurnMarker is the per-turn scratch key Friendly/Shy
// use to enforce their once-per-turn FAQ limits: the TraitCleanupHand /
// TraitTurnStartHand steps fire PER COPY, so the limit lives here.
// The marker sits in owner.LandmarkTokens ("<trait>:<turn>") and is
// checked-and-set (see plunderTraitTurnUsed/plunderMarkTraitTurnUsed)
// before any mutation, so a re-entrant firing in the same turn cannot
// take the effect twice. Keys accumulate one per turn per player
// (a few dozen entries per game; LandmarkTokens has no other
// per-player scratch use for traits).
func plunderTraitTurnMarker(owner *Player, traitID string) string {
	turn := 0
	if owner != nil {
		turn = owner.TurnNumber
	}
	return traitID + ":" + strconv.Itoa(turn)
}

func plunderTraitTurnUsed(owner *Player, traitID string) bool {
	return LandmarkTokenCount(owner, plunderTraitTurnMarker(owner, traitID)) > 0
}

func plunderMarkTraitTurnUsed(owner *Player, traitID string) {
	AddLandmarkToken(owner, plunderTraitTurnMarker(owner, traitID), 1)
}

// plunderPilesWithTrait returns the sorted, de-duplicated pile IDs
// whose Kingdom.Traits value is traitID (IDs normalized like
// TraitOf / inheritedTraitedPiles). A split pile records its trait
// under BOTH halves, so both pile IDs appear here.
func plunderPilesWithTrait(kingdom *Kingdom, traitID string) []string {
	if kingdom == nil || len(kingdom.Traits) == 0 {
		return nil
	}
	seen := map[string]bool{}
	var piles []string
	for pileID, tid := range kingdom.Traits {
		if normalizeSetupID(tid) != traitID {
			continue
		}
		pileID = normalizeSetupID(pileID)
		if pileID == "" || seen[pileID] {
			continue
		}
		seen[pileID] = true
		piles = append(piles, pileID)
	}
	sort.Strings(piles)
	return piles
}

// plunderHasCopyInPlay reports whether owner has a copy of id in
// CardsInPlay (Inspiring's "don't have a copy of in play" test;
// DurationMat-retained copies are in CardsInPlay too, so they count).
func plunderHasCopyInPlay(owner *Player, id string) bool {
	if owner == nil {
		return false
	}
	for _, cid := range owner.CardsInPlay {
		if cid == id {
			return true
		}
	}
	return false
}

// plunderPickFriendlyGain picks the pile Friendly gains from: a
// Friendly-traited pile the owner's BuyPriority ranks first
// (PileAvailable + condition), else the first available
// Friendly pile with a DIFFERENT name than the discarded copy
// (the split-pile trade-up the module FAQ allows), else the first
// available Friendly pile (sorted). "" when nothing can be gained.
func plunderPickFriendlyGain(owner, opponent *Player, kingdom *Kingdom, discardedID string) string {
	piles := plunderPilesWithTrait(kingdom, "friendly")
	if len(piles) == 0 {
		return ""
	}
	isFriendly := make(map[string]bool, len(piles))
	for _, id := range piles {
		isFriendly[id] = true
	}
	if owner != nil && owner.Priorities != nil {
		for _, priority := range owner.Priorities.BuyPriority {
			id := normalizeSetupID(priority.CardID)
			if isFriendly[id] && kingdom.PileAvailable(id) && choiceCondition(priority.Condition, owner, opponent, kingdom) {
				return id
			}
		}
	}
	for _, id := range piles {
		if id != discardedID && kingdom.PileAvailable(id) {
			return id
		}
	}
	for _, id := range piles {
		if kingdom.PileAvailable(id) {
			return id
		}
	}
	return ""
}

// plunderPickInspiringAction picks the Action Inspiring plays free:
// an Action in hand with no copy in CardsInPlay (the just-played
// Inspiring copy is already in play, so a same-name copy in hand is
// excluded automatically). ActionPlayPriority order first, else the
// highest-cost eligible Action (ties by ID).
func plunderPickInspiringAction(owner, opponent *Player, kingdom *Kingdom) string {
	if owner == nil {
		return ""
	}
	eligible := func(id string) bool {
		return owner.Hand[id] > 0 && IsCard(id) && MustCard(id).HasType(CardTypeAction) && !plunderHasCopyInPlay(owner, id)
	}
	if owner.Priorities != nil {
		for _, priority := range owner.Priorities.ActionPlayPriority {
			if eligible(priority.CardID) && choiceCondition(priority.Condition, owner, opponent, kingdom) {
				return priority.CardID
			}
		}
	}
	best := ""
	bestCost := -1
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 && eligible(id) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		if c := MustCard(id).Cost; c > bestCost {
			bestCost = c
			best = id
		}
	}
	return best
}

// plunderPopPatientSetAside removes and returns the first SetAside
// entry belonging to a pending Patient play: a card whose pile is
// traited Patient in this kingdom (PopSetAside predicate on
// TraitOf). With a nil kingdom the trait cannot be checked, so the
// first Action/Treasure set-aside entry is taken instead (the
// Hasty fallback; direct calls outside Turn have no kingdom).
// Caveat (shared flat zone, as with Hasty): SetAside is ungrouped,
// so a Patient-traited card stored by Cage/Grotto/Quartermaster
// ahead of the Patient cards can be popped by mistake, and a
// Patient card consumed by one of those effects before its turn
// start simply fails to pop here.
func plunderPopPatientSetAside(owner *Player, kingdom *Kingdom) (string, bool) {
	if owner == nil {
		return "", false
	}
	return PopSetAside(owner, func(id string) bool {
		if kingdom == nil {
			return IsCard(id) && (MustCard(id).HasType(CardTypeAction) || MustCard(id).HasType(CardTypeTreasure))
		}
		traitID, ok := kingdom.TraitOf(id)
		return ok && normalizeSetupID(traitID) == "patient"
	})
}

// plunderReturnCopyToPile returns one just-discarded copy of cardID
// to its supply pile (Reckless's return half): the most recent copy
// leaves owner's Discard, ownership (Cards) drops by one, and the
// copy goes back — Supply Count++ for a normal pile (creating a
// Count-1 pile when absent), or unshifted onto the front of its
// ordered queue for a queued pile. This mirrors Trader's return
// logic (cards_hinterlands.go). Returns false without touching
// ownership when no copy is in Discard (e.g. the copy was drawn
// into the cleanup hand during a mid-draw reshuffle).
// Caveat (Trader-shared): neither path restores EmptyPilesTo /
// GameState if the pile/queue had just emptied — the returned copy
// revives the stock without un-counting the empty pile.
func plunderReturnCopyToPile(owner *Player, kingdom *Kingdom, cardID string) bool {
	if owner == nil || kingdom == nil || cardID == "" {
		return false
	}
	if !plunderRemoveFromDiscard(owner, cardID) {
		return false
	}
	if owner.Cards != nil && owner.Cards[cardID] > 0 {
		owner.Cards[cardID]--
	}
	if group, queued := kingdom.orderedGroupOf(cardID); queued {
		kingdom.OrderedQueues[group] = append([]string{cardID}, kingdom.OrderedQueues[group]...)
		return true
	}
	if pile := kingdom.Supply[cardID]; pile != nil {
		pile.Count++
		return true
	}
	if kingdom.Supply == nil {
		kingdom.Supply = map[string]*SupplyPile{}
	}
	kingdom.Supply[cardID] = &SupplyPile{CardID: cardID, Count: 1}
	return true
}

// plunderPickActionFromHand picks a heuristic Action from hand:
// first ActionPlayPriority entry held whose condition holds, else
// the highest-cost Action in hand (ties by ID).
func plunderPickActionFromHand(owner, opponent *Player, kingdom *Kingdom) string {
	if owner.Priorities != nil {
		for _, priority := range owner.Priorities.ActionPlayPriority {
			id := priority.CardID
			if owner.Hand[id] > 0 && IsCard(id) && MustCard(id).HasType(CardTypeAction) && priority.Condition(owner, opponent, kingdom) {
				return id
			}
		}
	}
	best := ""
	bestCost := -1
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 && IsCard(id) && MustCard(id).HasType(CardTypeAction) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		if c := MustCard(id).Cost; c > bestCost {
			bestCost = c
			best = id
		}
	}
	return best
}

// plunderPickAttackFromHand is plunderPickActionFromHand restricted
// to Attack-typed Actions (for Invasion).
func plunderPickAttackFromHand(owner, opponent *Player, kingdom *Kingdom) string {
	if owner.Priorities != nil {
		for _, priority := range owner.Priorities.ActionPlayPriority {
			id := priority.CardID
			if owner.Hand[id] > 0 && IsCard(id) && MustCard(id).HasType(CardTypeAction) && MustCard(id).HasType(CardTypeAttack) && priority.Condition(owner, opponent, kingdom) {
				return id
			}
		}
	}
	best := ""
	bestCost := -1
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 && IsCard(id) && MustCard(id).HasType(CardTypeAttack) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		if c := MustCard(id).Cost; c > bestCost {
			bestCost = c
			best = id
		}
	}
	return best
}

// plunderChooseTreasureGain picks a Treasure costing less than
// maxCostExclusive with copies in the Supply (for Silver Mine):
// BuyPriority order first, else the highest-Coin such Treasure
// (ties by cost, then ID). Loot and Potion/Debt cards are excluded
// (Loot costs $7* anyway, but is not a Supply gain).
func plunderChooseTreasureGain(owner, opponent *Player, kingdom *Kingdom, maxCostExclusive int) string {
	if kingdom == nil {
		return ""
	}
	if owner.Priorities != nil {
		for _, priority := range owner.Priorities.BuyPriority {
			id := priority.CardID
			if !IsCard(id) || plunderIsLoot(id) {
				continue
			}
			card := MustCard(id)
			if !kingdom.PileAvailable(id) || !card.HasType(CardTypeTreasure) || card.Cost >= maxCostExclusive || card.PotionCost > 0 || card.DebtCost > 0 {
				continue
			}
			if priority.Condition(owner, opponent, kingdom) {
				return id
			}
		}
	}
	best := ""
	bestCoin, bestCost := -1, -1
	for _, id := range kingdom.candidateSupplyIDs() {
		if plunderIsLoot(id) || !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if !kingdom.PileAvailable(id) || !card.HasType(CardTypeTreasure) || card.Cost >= maxCostExclusive || card.PotionCost > 0 || card.DebtCost > 0 {
			continue
		}
		if card.Coin > bestCoin || (card.Coin == bestCoin && card.Cost > bestCost) {
			best, bestCoin, bestCost = id, card.Coin, card.Cost
		}
	}
	return best
}

// plunderChooseActionGain picks any Action in the Supply (for
// Invasion's "gain an Action onto your deck"): BuyPriority order
// first, else the highest-cost Action in the Supply (ties by ID).
func plunderChooseActionGain(owner, opponent *Player, kingdom *Kingdom) string {
	if kingdom == nil {
		return ""
	}
	if owner.Priorities != nil {
		for _, priority := range owner.Priorities.BuyPriority {
			id := priority.CardID
			if !IsCard(id) {
				continue
			}
			card := MustCard(id)
			if !kingdom.PileAvailable(id) || !card.HasType(CardTypeAction) || card.PotionCost > 0 || card.DebtCost > 0 {
				continue
			}
			if priority.Condition(owner, opponent, kingdom) {
				return id
			}
		}
	}
	best := ""
	bestCost := -1
	for _, id := range kingdom.candidateSupplyIDs() {
		if !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if !kingdom.PileAvailable(id) || !card.HasType(CardTypeAction) || card.PotionCost > 0 || card.DebtCost > 0 {
			continue
		}
		if card.Cost > bestCost {
			bestCost = card.Cost
			best = id
		}
	}
	return best
}

// plunderManualTrash removes a card from hand/ownership without a
// Kingdom (PlayTreasure has none), so the Trash pile is not updated.
func plunderManualTrash(owner *Player, cardID string) bool {
	if owner.Hand[cardID] < 1 || owner.Cards[cardID] < 1 {
		return false
	}
	owner.Hand[cardID]--
	owner.Cards[cardID]--
	return true
}

// plunderPickHandCard is a deterministic owner-only pick (no priorities
// available without a Kingdom): curse, then estate/duchy, then copper,
// then the alphabetically first remaining card.
func plunderPickHandCard(owner *Player) string {
	for _, pref := range []string{"curse", "estate", "duchy", "copper"} {
		if owner.Hand[pref] > 0 {
			return pref
		}
	}
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	sort.Strings(ids)
	return ids[0]
}

func plunderDiscardUpToOwner(owner *Player, n int) int {
	discarded := 0
	for i := 0; i < n; i++ {
		cardID := plunderPickHandCard(owner)
		if cardID == "" || !owner.DiscardCardFromHand(cardID, 1) {
			break
		}
		discarded++
	}
	return discarded
}

// plunderCardScore is a simple keep-value heuristic for Mapmaker:
// coins are worth most, then Actions, then other cards; Curse is worst.
func plunderCardScore(id string) int {
	card := MustCard(id)
	score := card.Coin*10 + card.Cost
	if card.HasType(CardTypeAction) {
		score += 6
	} else if card.HasType(CardTypeVictory) {
		score += 1
	}
	if id == "curse" {
		score -= 100
	}
	return score
}

func plunderMostCommonAction(owner *Player, exclude string) string {
	ids := make([]string, 0, len(owner.Hand))
	for id, n := range owner.Hand {
		if n > 0 && id != exclude && MustCard(id).HasType(CardTypeAction) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	best := ""
	bestN := 0
	for _, id := range ids {
		if owner.Hand[id] > bestN {
			bestN = owner.Hand[id]
			best = id
		}
	}
	return best
}

func plunderPutBackOnTop(owner *Player, cards []string) {
	for i := len(cards) - 1; i >= 0; i-- {
		owner.Deck = append([]string{cards[i]}, owner.Deck...)
	}
}

func registerPlunderCards() {
	// --- Kingdom Actions ---

	// Cabin Boy $4, Action-Duration (wiki-verified): +1 Card, +1 Action.
	// At the start of your next turn, choose one: +$2; or trash this to
	// gain a Duration card (no cost limit in the text; Cabin Boy itself
	// is a legal gain). DurationMat/DurationEffect (entry removed after
	// firing, replacing the former NextTurnCoins stand-in). Choice
	// heuristic: always take the trash-to-gain branch when a Duration
	// card is available in the Supply (BuyPriority order first, else
	// the highest-cost available Duration, ties by ID); the +$2 branch
	// is taken only when no Duration card can be gained (or with a nil
	// kingdom), and then Cabin Boy is not trashed.
	RegisterCard(&Card{ID: "cabin_boy", Name: "Cabin Boy", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeDuration), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions++
		plunderAppendDurationMat(owner, "cabin_boy", 1)
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		gain := ""
		if kingdom != nil {
			durationAvailable := func(id string) bool {
				if !IsCard(id) || plunderIsLoot(id) || !MustCard(id).HasType(CardTypeDuration) {
					return false
				}
				return kingdom.PileAvailable(id)
			}
			if owner.Priorities != nil {
				for _, priority := range owner.Priorities.BuyPriority {
					if durationAvailable(priority.CardID) && priority.Condition(owner, opponent, kingdom) {
						gain = priority.CardID
						break
					}
				}
			}
			if gain == "" {
				bestCost := -1
				for _, id := range kingdom.candidateSupplyIDs() {
					if durationAvailable(id) && MustCard(id).Cost > bestCost {
						bestCost = MustCard(id).Cost
						gain = id
					}
				}
			}
		}
		RemoveDurationEntry(owner, "cabin_boy")
		if gain != "" && plunderTrashInPlayCopy(owner, kingdom, "cabin_boy") {
			_ = owner.Gain(kingdom, gain, 1)
			return
		}
		owner.Coins += 2
	}})

	// Crew $5, Action-Duration (wiki-verified): +3 Cards. At the start
	// of your next turn, put this onto your deck (the top; Deck[0] is
	// the top). DurationMat/DurationEffect: the entry keeps the copy
	// in play across Cleanup, then DurationEffect moves the retained
	// in-play copy to the top of the deck and removes the entry, so
	// the copy is on top as the next turn begins (after the normal
	// draw-5 at the previous Cleanup) rather than discarded.
	RegisterCard(&Card{ID: "crew", Name: "Crew", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(3)
		plunderAppendDurationMat(owner, "crew", 1)
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		RemoveDurationEntry(owner, "crew")
		if RemoveOneFromPlay(owner, "crew") {
			owner.Deck = append([]string{"crew"}, owner.Deck...)
		}
	}})

	// Cutthroat $5, Action-Duration-Attack (wiki-verified): each other
	// player discards down to 3 cards in hand (AttackBlocked-guarded).
	// The next time anyone gains a Treasure costing $5 or more, gain a
	// Loot (Loot itself costs $7*, so gaining Loot qualifies — wiki
	// FAQ). This is a WatchGainEffect on the player who played
	// Cutthroat: "anyone" means the gainer may be either player
	// (other is not required to equal owner), and the DurationMat
	// entry is the consumption token — a Cutthroat merely in hand
	// does not fire, and once the entry is removed the copy, though
	// still in CardsInPlay until Cleanup, does not fire again. There
	// is deliberately no DurationEffect expiry: a "next time" Duration
	// stays in play until its trigger happens, which may be turns
	// later. Observer dedup fires once per gain event per watcher, so
	// two Cutthroats in play trigger on two successive qualifying
	// gains rather than both on the first (documented approximation);
	// the Loot gained inside the watcher cannot chain another
	// Cutthroat trigger (hookDepth guard).
	RegisterCard(&Card{ID: "cutthroat", Name: "Cutthroat", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if opponent != nil && kingdom != nil && !AttackBlocked(opponent) {
			discardDownTo(opponent, owner, kingdom, 3)
		}
		plunderAppendDurationMat(owner, "cutthroat", 1)
	}, WatchGainEffect: func(owner, _ *Player, kingdom *Kingdom, gainedID string) {
		if kingdom == nil || !IsCard(gainedID) {
			return
		}
		gained := MustCard(gainedID)
		if !gained.HasType(CardTypeTreasure) || gained.Cost < 5 {
			return
		}
		if plunderCountDurationMat(owner, "cutthroat") == 0 {
			return
		}
		RemoveDurationEntry(owner, "cutthroat")
		plunderGainLoot(owner, kingdom, false)
	}})

	// Enlarge $5, Action-Duration (wiki-verified): now and at the
	// start of your next turn, trash a card from your hand, and gain
	// one costing up to $2 more than it. DurationMat/DurationEffect:
	// the "now" iteration runs as before, a mat entry is appended
	// unconditionally (the repeat happens even if nothing could be
	// trashed now), and DurationEffect runs the same iteration once
	// at the start of the next turn and removes the entry (replacing
	// the former omitted-repeat approximation).
	RegisterCard(&Card{ID: "enlarge", Name: "Enlarge", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		plunderEnlargeOnce(owner, opponent, kingdom)
		plunderAppendDurationMat(owner, "enlarge", 1)
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		plunderEnlargeOnce(owner, opponent, kingdom)
		RemoveDurationEntry(owner, "enlarge")
	}})

	// First Mate $5, Action: play any number of Action cards with the
	// same name from your hand, then draw until you have 6 cards in hand.
	// Approximation: the name is the most common Action in hand at
	// resolution time (ties broken by ID), excluding First Mate itself
	// (playing further First Mates would recurse); Actions drawn while
	// playing them are not played. The played Actions cost no Actions,
	// as in the real game (direct PlayAction calls, King's Court style).
	RegisterCard(&Card{ID: "first_mate", Name: "First Mate", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		name := plunderMostCommonAction(owner, "first_mate")
		for name != "" && owner.Hand[name] > 0 {
			owner.Hand[name]--
			owner.CardsInPlay = append(owner.CardsInPlay, name)
			if fn := MustCard(name).PlayAction; fn != nil {
				fn(owner, opponent, kingdom)
			}
		}
		for totalInHand(owner) < 6 {
			before := totalInHand(owner)
			owner.Draw(1)
			if totalInHand(owner) == before {
				break
			}
		}
	}})

	// Flagship $4, Action-Duration-Command: +$2. The next time you
	// play a non-Command Action card, replay it. Approximation
	// (documented, remains): there is no ActionPhase "after you play
	// an Action" hook, so the replay never fires; the copy is put on
	// the DurationMat (its real position while awaiting the trigger)
	// and DurationEffect simply expires it at the start of the next
	// turn. Command type is now recorded (CardTypeCommand exists).
	RegisterCard(&Card{ID: "flagship", Name: "Flagship", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeDuration, CardTypeCommand), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
		plunderAppendDurationMat(owner, "flagship", 1)
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		RemoveDurationEntry(owner, "flagship")
	}})

	// Fortune Hunter $4, Action: +$2. Look at the top 3 cards of your
	// deck. You may play a Treasure from them. Put the rest back in any
	// order. Choice: play the revealed Treasure worth the most coins,
	// if any; the rest go back on top in reveal order.
	RegisterCard(&Card{ID: "fortune_hunter", Name: "Fortune Hunter", Cost: 4, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		revealed := revealTopNCards(owner, 3)
		playIdx := -1
		bestCoin := -1
		for i, id := range revealed {
			if coin := MustCard(id).Coin; MustCard(id).HasType(CardTypeTreasure) && coin > bestCoin {
				bestCoin = coin
				playIdx = i
			}
		}
		rest := make([]string, 0, len(revealed))
		for i, id := range revealed {
			if i == playIdx {
				owner.Hand[id]++
				// Thread opponent/kingdom so PlayTreasureFull
				// treasures (Hammer, Sword, ...) resolve fully.
				_ = owner.playTreasureFromHand(id, 1, opponent, kingdom)
			} else {
				rest = append(rest, id)
			}
		}
		plunderPutBackOnTop(owner, rest)
	}})

	// Frigate $5, Action-Duration-Attack: +$3. Until the start of your
	// next turn, each time another player plays an Action card, they
	// discard down to 4 cards afterwards. Approximation (documented,
	// remains): the ongoing attack needs a per-Action-play hook on
	// other players' turns, which does not exist; the draw reduction
	// is therefore not applied. The copy IS put on the DurationMat
	// until the start of the owner's next turn (its real in-play
	// window), so a future per-play hook or AttackBlocked-style check
	// can key off DurationMat presence; DurationEffect just expires
	// the entry (wiki FAQ: Frigate does nothing at start of next turn).
	RegisterCard(&Card{ID: "frigate", Name: "Frigate", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration, CardTypeAttack), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 3
		plunderAppendDurationMat(owner, "frigate", 1)
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		RemoveDurationEntry(owner, "frigate")
	}})

	// Grotto $2, Action-Duration (wiki-verified): +1 Action. Set aside
	// up to 4 cards from your hand face down (on this). At the start
	// of your next turn, discard them, then draw as many (the
	// discarded cards can be shuffled back in if the draw needs a
	// reshuffle — Draw does that). SetAside remodel: the actual cards
	// move Hand -> SetAside now (heuristic pick as before, excluding
	// the played Grotto copy still in hand during its own effect),
	// and one DurationMat entry per set-aside card stores the count
	// (Research pattern). DurationEffect fires once per snapshot
	// entry: the first firing removes all grotto entries, moves that
	// many cards from the front of SetAside into the discard pile,
	// then draws that many; later snapshot firings see zero entries
	// and do nothing. Caveat: SetAside is a shared zone with no
	// per-card grouping, so cards set aside by other effects (Cage,
	// Quartermaster) queue in the same pile and can be consumed by
	// the wrong DurationEffect if several are pending at once.
	// Wave-5 choice policy: the set-aside amount is
	// ChooseAmount("grotto", max=4, default=plunderDefaultSetAsideAmount)
	// — with no AmountPriority entry the default reproduces the old
	// always-set-aside-up-to-4 heuristic exactly. An override of 0
	// sets aside nothing and appends no DurationMat entries, so the
	// DurationEffect is a no-op (count 0). Which cards are picked
	// remains the plunderPickSetAsideCard heuristic (pick-shaped;
	// no Wave-5 policy API for set-aside picks).
	RegisterCard(&Card{ID: "grotto", Name: "Grotto", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions++
		amount := owner.ChooseAmount("grotto", opponent, kingdom, 4, plunderDefaultSetAsideAmount(owner, "grotto", 4))
		n := plunderSetAsideUpTo(owner, opponent, kingdom, amount, "grotto")
		plunderAppendDurationMat(owner, "grotto", n)
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		count := plunderCountDurationMat(owner, "grotto")
		if count == 0 {
			return
		}
		plunderRemoveAllDurationMat(owner, "grotto")
		for i := 0; i < count; i++ {
			// Skip any Cage trigger sentinel ("cage") sitting in the
			// shared SetAside: it belongs to a pending Cage return.
			id, ok := PopSetAside(owner, func(id string) bool { return id != "cage" })
			if !ok {
				break
			}
			owner.Discard = append(owner.Discard, id)
		}
		owner.Draw(count)
	}})

	// Harbor Village $4, Action: +1 Card, +2 Actions. After the next
	// Action you play this turn, if it gave you +$, +$1. Approximation:
	// the conditional bonus depends on the next Action played and has
	// no hook; omitted.
	RegisterCard(&Card{ID: "harbor_village", Name: "Harbor Village", Cost: 4, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
	}})

	// Landing Party $4, Action-Duration: +2 Cards, +2 Actions. The next
	// time the first card you play on a turn is a Treasure, put this
	// onto your deck afterwards. Approximation: the putting-onto-deck
	// clause is not tracked (Cleanup discards it).
	RegisterCard(&Card{ID: "landing_party", Name: "Landing Party", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		owner.Actions += 2
	}})

	// Longship $5, Action-Duration: +2 Actions. At the start of your
	// next turn, +2 Cards (DurationMat/DurationEffect; entry removed
	// after firing, replacing the former NextTurnCards stand-in).
	RegisterCard(&Card{ID: "longship", Name: "Longship", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 2
		plunderAppendDurationMat(owner, "longship", 1)
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		RemoveDurationEntry(owner, "longship")
	}})

	// Mapmaker $4, Action-Reaction: look at the top 4 cards of your
	// deck; put 2 into your hand and discard the rest. Choice: keep the
	// 2 highest plunderCardScore cards, discard the rest. The reaction
	// (when any player gains a Victory card, you may play this from
	// your hand) is passive: no gain hook invokes it.
	// Wave-5: the keep-2 pick is intentionally left on the score
	// heuristic — it is a two-pick choice, and one ChooseMode call
	// cannot encode both kept card IDs (multi-pick encoding deferred).
	RegisterCard(&Card{ID: "mapmaker", Name: "Mapmaker", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		revealed := revealTopNCards(owner, 4)
		idx := make([]int, len(revealed))
		for i := range idx {
			idx[i] = i
		}
		sort.SliceStable(idx, func(a, b int) bool {
			return plunderCardScore(revealed[idx[a]]) > plunderCardScore(revealed[idx[b]])
		})
		for rank, i := range idx {
			if rank < 2 {
				owner.Hand[revealed[i]]++
			} else {
				owner.Discard = append(owner.Discard, revealed[i])
			}
		}
	}})

	// Maroon $4, Action: trash a card from your hand; +2 Cards per type
	// it has. Type count uses engine Types (Action/Treasure/Victory/
	// Reaction/Attack/Duration/Loot/... as registered); cards whose
	// real text types are not registered by other files may
	// undercount. The trash goes through TrashCardFromHand, so a
	// trashed Jewelled Egg gains a Loot via its OnTrashEffect (and a
	// Doubloons gained that way misses its Gold under the hookDepth
	// guard — see plunderGainLoot). Wave-5: left unmigrated — the
	// trash pick is already strategy-driven via chooseTrashFromHand
	// (priority-shaped which-card choice), and trashing is mandatory
	// once Maroon is played, so there is no MayDo/amount gate to add.
	RegisterCard(&Card{ID: "maroon", Name: "Maroon", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" {
			return
		}
		trashed := false
		if kingdom != nil {
			trashed = owner.TrashCardFromHand(kingdom, trash, 1)
		} else {
			trashed = plunderManualTrash(owner, trash)
		}
		if !trashed {
			return
		}
		owner.Draw(2 * len(MustCard(trash).Types.ToSlice()))
	}})

	// Mining Road $5, Action (wiki-verified): +1 Action, +1 Buy, +$2.
	// Once this turn, when you gain a Treasure, you may play it (the
	// played copy joins CardsInPlay that turn; if several Mining Roads
	// are in play, each applies once, but never twice to the same
	// gained Treasure). WatchGainEffect, self-only (other == owner):
	// the gained Treasure is played immediately (see
	// plunderPlayGainedTreasure for the destination-location heuristic
	// and the nil-opponent limitation), and one Mining Road copy is
	// consumed by moving it from CardsInPlay to the discard pile
	// (discarded early, ownership unchanged). Observer
	// dedup means two Mining Roads still play a single gained
	// Treasure once, correctly; without the consumption move a second
	// Treasure gain this turn would also be played by the same copy,
	// which the move prevents (per-copy once-per-turn). The watcher
	// is only in CardsInPlay during the turn it was played, so the
	// "this turn" window is automatic. Treasures gained by the played
	// Treasure's own effect do not chain (hookDepth guard).
	RegisterCard(&Card{ID: "mining_road", Name: "Mining Road", Cost: 5, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions++
		owner.Buys++
		owner.Coins += 2
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if other != owner || kingdom == nil || !IsCard(gainedID) {
			return
		}
		if !MustCard(gainedID).HasType(CardTypeTreasure) {
			return
		}
		if !RemoveOneFromPlay(owner, "mining_road") {
			return
		}
		owner.Discard = append(owner.Discard, "mining_road")
		plunderPlayGainedTreasure(owner, kingdom, gainedID)
	}})

	// Pilgrim $5, Action: +4 Cards. Put a card from your hand onto your
	// deck. Choice: the least useful card by discard priorities.
	// Wave-5: left unmigrated — the topdeck pick is pick-shaped and
	// already driven by chooseDiscardCard priorities; there is no
	// Wave-5 policy API for a which-card topdeck pick.
	RegisterCard(&Card{ID: "pilgrim", Name: "Pilgrim", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(4)
		if cardID := chooseDiscardCard(owner, opponent, kingdom, false); cardID != "" {
			_ = owner.TopDeckFromHand(cardID, 1)
		}
	}})

	// Quartermaster $5, Action-Duration (wiki-verified): at the start
	// of each of your turns for the rest of the game, choose one: gain
	// a card costing up to $4, setting it aside on this; or put a card
	// from this into your hand. Persistent DurationMat/DurationEffect:
	// PlayAction only appends the mat entry (no immediate gain), and
	// DurationEffect never removes it, so the copy stays in play for
	// the rest of the game and fires every turn. Choice heuristic:
	// if SetAside holds any card (other than a pending Cage sentinel),
	// take the first stored card into hand; otherwise gain up to $4
	// (BuyPriority choice as before) and
	// move it Discard -> SetAside (it never visits hand). This
	// alternates gain/store and take, banking one card ahead.
	// Wave-5: left unmigrated — the alternation is forced by the
	// stored-card state (take only when a card is stored, otherwise
	// gain-and-store), not a free ChooseMode branch; the gain pick
	// itself stays BuyPriority-driven. Caveat:
	// SetAside is shared and ungrouped, so "stored" cards may belong
	// to a Cage/Grotto pending at the same time, and with several
	// Quartermasters the per-entry firings share one pool (the real
	// game keeps a separate store per copy).
	RegisterCard(&Card{ID: "quartermaster", Name: "Quartermaster", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		plunderAppendDurationMat(owner, "quartermaster", 1)
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		// Take branch: first stored card, skipping any Cage trigger
		// sentinel ("cage") in the shared SetAside.
		if id, ok := PopSetAside(owner, func(id string) bool { return id != "cage" }); ok {
			if owner.Hand == nil {
				owner.Hand = map[string]int{}
			}
			owner.Hand[id]++
			return
		}
		if kingdom == nil {
			return
		}
		if gain := ChooseGainUpToCost(owner, opponent, kingdom, 4, GainOptions{Accept: func(c *Card) bool { return !plunderIsLoot(c.ID) }}); gain != "" {
			if owner.Gain(kingdom, gain, 1) && plunderRemoveFromDiscard(owner, gain) {
				owner.SetAside = append(owner.SetAside, gain)
			}
		}
		// Persistent: no RemoveDurationEntry here.
	}})

	// Search $2, Action-Duration (wiki-verified): +$2. The next time a
	// Supply pile empties, trash this and gain a Loot. There is no
	// pile-emptying hook, so this keys off WatchGainEffect: a Supply
	// pile's count only reaches 0 as the result of a gain, so when a
	// gain leaves the gained card's pile at 0, that gain emptied the
	// pile. The watcher may be either player (whoever empties the
	// pile triggers every pending Search); the DurationMat entry is
	// the consumption token / hand guard, and triggering trashes this
	// copy (from play) and gains a Loot to discard. Loot pseudo-piles
	// are excluded (they are not Supply piles). There is deliberately
	// no DurationEffect expiry: a "next time" Duration stays in play
	// until its trigger happens. Observer dedup fires once per
	// pile-emptying gain per watcher, so multiple pending Searches
	// gain one Loot each on successive pile-emptyings rather than all
	// on the first (documented approximation).
	RegisterCard(&Card{ID: "search", Name: "Search", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeDuration), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
		plunderAppendDurationMat(owner, "search", 1)
	}, WatchGainEffect: func(owner, _ *Player, kingdom *Kingdom, gainedID string) {
		if kingdom == nil || plunderIsLoot(gainedID) || !IsCard(gainedID) {
			return
		}
		if !kingdom.pileIsEmpty(gainedID) {
			return
		}
		if plunderCountDurationMat(owner, "search") == 0 {
			return
		}
		RemoveDurationEntry(owner, "search")
		plunderTrashInPlayCopy(owner, kingdom, "search")
		plunderGainLoot(owner, kingdom, false)
	}})

	// Secluded Shrine $3, Action-Duration (wiki-verified): +$1. The
	// next time you gain a Treasure, trash up to 2 cards from your
	// hand (the trigger is consumed even if fewer than 2 are trashed).
	// WatchGainEffect, self-only (other == owner), with the
	// DurationMat entry as consumption token / hand guard; there is
	// deliberately no DurationEffect expiry, so the Shrine waits in
	// play across turns until the first Treasure gain, as a "next
	// time" Duration does. Trash choice heuristic: weakest first
	// (curse, estate, copper, duchy, then lowest cost), through
	// TrashCardFromHand. Note trashing a Jewelled Egg this way misses
	// its Loot under the hookDepth guard (we are inside a watcher).
	RegisterCard(&Card{ID: "secluded_shrine", Name: "Secluded Shrine", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins++
		plunderAppendDurationMat(owner, "secluded_shrine", 1)
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if other != owner || kingdom == nil || !IsCard(gainedID) {
			return
		}
		if !MustCard(gainedID).HasType(CardTypeTreasure) {
			return
		}
		if plunderCountDurationMat(owner, "secluded_shrine") == 0 {
			return
		}
		RemoveDurationEntry(owner, "secluded_shrine")
		for i := 0; i < 2; i++ {
			pick := ""
			for _, pref := range []string{"curse", "estate", "copper", "duchy"} {
				if owner.Hand[pref] > 0 {
					pick = pref
					break
				}
			}
			if pick == "" {
				bestCost := -1
				ids := make([]string, 0, len(owner.Hand))
				for id, n := range owner.Hand {
					if n > 0 {
						ids = append(ids, id)
					}
				}
				sort.Strings(ids)
				for _, id := range ids {
					if c := MustCard(id).Cost; pick == "" || c < bestCost {
						bestCost = c
						pick = id
					}
				}
			}
			if pick == "" || !owner.TrashCardFromHand(kingdom, pick, 1) {
				break
			}
		}
	}})

	// Shaman $2, Action: +1 Action, +$1. You may trash a card from your
	// hand. Approximation: trashes only a Curse or Estate if held
	// (trashing anything else is usually worse than the +$1 alone);
	// other optional trashes are skipped. The game-level "at the start
	// of your turn, gain a card from the trash costing up to $6" (which
	// applies while Shaman is in the game, not per copy in play) has no
	// start-of-turn hook and is not modelled.
	RegisterCard(&Card{ID: "shaman", Name: "Shaman", Cost: 2, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Actions++
		owner.Coins++
		for _, id := range []string{"curse", "estate"} {
			if owner.Hand[id] == 0 {
				continue
			}
			trashed := false
			if kingdom != nil {
				trashed = owner.TrashCardFromHand(kingdom, id, 1)
			} else {
				trashed = plunderManualTrash(owner, id)
			}
			if trashed {
				break
			}
		}
	}})

	// Siren $3, Action-Duration-Attack (wiki-verified): each other
	// player gains a Curse (AttackBlocked-guarded). At the start of
	// your next turn, draw until you have 8 cards in hand
	// (DurationMat/DurationEffect: the real "until 8" rule, not the
	// former NextTurnCards += 3 assume-a-draw-5 stand-in; entry
	// removed after firing — Siren does not stay in play past that).
	// The when-you-gain-this clause (trash it unless you trash an
	// Action from your hand) is a self OnGainEffect-shaped trigger:
	// not implemented here because it must also handle gains to
	// hand/deck/exile and declining, and no task requirement covers
	// it — documented as remaining.
	RegisterCard(&Card{ID: "siren", Name: "Siren", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if opponent != nil && kingdom != nil && !AttackBlocked(opponent) {
			_ = opponent.Gain(kingdom, "curse", 1)
		}
		plunderAppendDurationMat(owner, "siren", 1)
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		for totalInHand(owner) < 8 {
			before := totalInHand(owner)
			owner.Draw(1)
			if totalInHand(owner) == before {
				break
			}
		}
		RemoveDurationEntry(owner, "siren")
	}})

	// Stowaway $3, Action-Duration-Reaction: at the start of your next
	// turn, +2 Cards (DurationMat/DurationEffect, replacing the former
	// NextTurnCards stand-in). The reaction (when anyone gains a
	// Duration card, you may play this from your hand) remains
	// passive: no observer gain hook invokes reactions.
	RegisterCard(&Card{ID: "stowaway", Name: "Stowaway", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration, CardTypeReaction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		plunderAppendDurationMat(owner, "stowaway", 1)
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		RemoveDurationEntry(owner, "stowaway")
	}})

	// Swamp Shacks $4, Action: +2 Actions, +1 Card per 3 cards you have
	// in play (rounded down). The played Swamp Shacks itself counts as
	// a card in play (the engine appends it to CardsInPlay only after
	// PlayAction returns, hence the +1).
	RegisterCard(&Card{ID: "swamp_shacks", Name: "Swamp Shacks", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 2
		owner.Draw((countInPlay(owner) + 1) / 3)
	}})

	// Taskmaster $3, Action-Duration (wiki-verified): +1 Action, +$1,
	// and if you gain a card costing exactly $5 this turn, then at the
	// start of your next turn, repeat this. State machine over
	// DurationMat entry count: PlayAction grants +1 Action/+$1 with
	// NO mat entry, so cards gained before it was played cannot count
	// (wiki FAQ). A WatchGainEffect (self-only; watcher in
	// CardsInPlay, or already flagged on the mat for the repeat chain)
	// records a qualifying gain this turn by appending ONE flag entry
	// per $5 gain — the entry both flags the repeat and retains the
	// copy across Cleanup. DurationEffect at the next turn start: if
	// no flag entry, nothing (it is not even called); if flagged, the
	// first snapshot firing removes ALL taskmaster entries and grants
	// +1 Action/+$1 once, later snapshot firings no-op. The copy stays
	// in CardsInPlay that turn, so a $5 gain on the repeat turn
	// re-flags it and the chain continues exactly as the wiki FAQ
	// describes. Approximations documented: printed Cost == 5 is used
	// (no cost-at-gain-time tracking for reductions/Destrier-style
	// changes), observer dedup makes several Taskmasters share one
	// flag/repeat per turn, and a $5 gain on the intervening opponent
	// turn also flags a repeat (the hook cannot tell whose turn it
	// is; such gains are usually Curses, cost 0).
	RegisterCard(&Card{ID: "taskmaster", Name: "Taskmaster", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions++
		owner.Coins++
	}, WatchGainEffect: func(owner, other *Player, _ *Kingdom, gainedID string) {
		if other != owner || !IsCard(gainedID) || MustCard(gainedID).Cost != 5 {
			return
		}
		if countInPlay(owner, "taskmaster") == 0 && plunderCountDurationMat(owner, "taskmaster") == 0 {
			return
		}
		plunderAppendDurationMat(owner, "taskmaster", 1)
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		if plunderCountDurationMat(owner, "taskmaster") == 0 {
			return
		}
		plunderRemoveAllDurationMat(owner, "taskmaster")
		owner.Actions++
		owner.Coins++
	}})

	// Trickster $5, Action-Attack: each other player gains a Curse
	// (AttackBlocked-guarded). Once this turn, when you discard a
	// Treasure from play, you may set it aside and put it in your hand
	// at end of turn. Approximation (remains): the discard-from-play
	// clause has no hook (Cleanup discards from play) and is not tracked.
	RegisterCard(&Card{ID: "trickster", Name: "Trickster", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if opponent != nil && kingdom != nil && !AttackBlocked(opponent) {
			_ = opponent.Gain(kingdom, "curse", 1)
		}
	}})

	// Wealthy Village $5, Action: +1 Card, +2 Actions. When you gain
	// this, if you have at least 3 differently named Treasures in play,
	// gain a Loot. Approximation: no gain hook (and "in play" at gain
	// time is the Buy phase), so the clause is not tracked.
	RegisterCard(&Card{ID: "wealthy_village", Name: "Wealthy Village", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
	}})

	// --- Kingdom Treasures (PlayTreasureFull; see header) ---

	// Abundance $4, Treasure-Duration (wiki-verified text: "The next
	// time you gain an Action card, +1 Buy and +$3" — there is no
	// start-of-turn/set-aside clause). Played: no immediate coins;
	// the copy goes on the DurationMat, which is both the watcher
	// zone that makes the WatchGainEffect fire from the turn it is
	// played and the consumption token: the first Action gain by the
	// owner (other == owner, this turn or a later turn, including on
	// the opponent's turn where the grant is then useless, per wiki
	// FAQ) grants +1 Buy/+$3 and removes one entry, so a consumed
	// copy still sitting in CardsInPlay cannot fire again. There is
	// deliberately no DurationEffect grant/expiry any more: a "next
	// time" Duration waits until its trigger happens. Observer dedup
	// fires once per gain event, so several Abundances played at once
	// trigger on successive Action gains rather than all on the first
	// (documented approximation).
	RegisterCard(&Card{ID: "abundance", Name: "Abundance", Cost: 4, Types: cardTypes(CardTypeTreasure, CardTypeDuration), Coin: 0, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		plunderAppendDurationMat(owner, "abundance", quantity)
	}, WatchGainEffect: func(owner, other *Player, _ *Kingdom, gainedID string) {
		if other != owner || !IsCard(gainedID) || !MustCard(gainedID).HasType(CardTypeAction) {
			return
		}
		if plunderCountDurationMat(owner, "abundance") == 0 {
			return
		}
		RemoveDurationEntry(owner, "abundance")
		owner.Buys++
		owner.Coins += 3
	}})

	// Buried Treasure $5, Treasure-Duration: at the start of your next
	// turn, +1 Buy and +$3 (DurationMat/DurationEffect, entry removed
	// after firing). When you gain this, play it: not tracked (the
	// self OnGainEffect would have to move the copy from wherever it
	// was gained into play; left documented rather than half-done).
	RegisterCard(&Card{ID: "buried_treasure", Name: "Buried Treasure", Cost: 5, Types: cardTypes(CardTypeTreasure, CardTypeDuration), Coin: 0, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		plunderAppendDurationMat(owner, "buried_treasure", quantity)
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys++
		owner.Coins += 3
		RemoveDurationEntry(owner, "buried_treasure")
	}})

	// Cage $2, Treasure-Duration (wiki-verified): set aside up to 4
	// cards from your hand face down (on this). The next time you gain
	// a Victory card, trash this, and put the set aside cards into
	// your hand at end of turn (wiki FAQ: they join your hand after
	// drawing the regular 5 for next turn).
	// SetAside remodel: played copies move the actual cards
	// Hand -> SetAside (heuristic pick as before, excluding Cage
	// copies still in hand during the treasure effect) and take one
	// DurationMat entry per copy that sets aside cards (see the
	// Wave-5 amount-0 semantics below). The gain-a-Victory trigger is a
	// WatchGainEffect (self-only; mat entry = consumption token /
	// hand guard): it trashes one Cage copy in play and appends a
	// "cage" sentinel marker to SetAside, but deliberately KEEPS the
	// mat entry, because DurationEffect — which fires at the start of
	// the owner's next Turn, after the draw-5 — is what returns the
	// cards to hand on the "after next turn's draw" timing. A second
	// Victory gain while a sentinel is pending does not re-trigger.
	// DurationEffect with no sentinel does nothing and keeps the
	// entry (the Cage waits in play for its Victory gain, however
	// many turns that takes); with a sentinel it removes every
	// "cage" marker and every cage mat entry, then moves ALL
	// remaining SetAside cards to hand.
	// Documented collisions (shared ungrouped SetAside): cards set
	// aside by Grotto/Quartermaster/etc. while a triggered Cage is
	// pending are returned to hand by this DurationEffect too, and
	// the "cage" sentinel is indistinguishable from a real Cage card
	// another effect set aside (this file's own picks exclude "cage",
	// so only outside effects could plant one). Multiple pending
	// Cages share the one sentinel/store: the first Victory gain
	// trashes one copy and the next DurationEffect returns the whole
	// store and clears all cage entries.
	// Wave-5 choice policy: the set-aside amount per played copy is
	// ChooseAmount("cage", max=4, default=plunderDefaultSetAsideAmount)
	// — with no AmountPriority entry the default reproduces the old
	// always-set-aside-up-to-4 heuristic exactly (recomputed per copy
	// from the remaining hand, since entries are keyed only by card
	// ID a multi-copy play re-evaluates the same entry per copy).
	// Chosen semantics for amount 0: skip both the set-aside and the
	// DurationMat append for that copy. No mat entry means the
	// Victory-gain WatchGainEffect cannot fire later, so no "cage"
	// sentinel is ever queued and no phantom return of the shared
	// SetAside store can occur; the played Cage simply goes to the
	// discard pile at Cleanup like any other Treasure. The same
	// skip applies when amount > 0 but nothing was actually set
	// aside. The Victory-gain trigger itself is mandatory when it
	// fires (no may), so it is not gated by MayDo.
	RegisterCard(&Card{ID: "cage", Name: "Cage", Cost: 2, Types: cardTypes(CardTypeTreasure, CardTypeDuration), Coin: 0, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		for i := 0; i < quantity; i++ {
			amount := owner.ChooseAmount("cage", opponent, kingdom, 4, plunderDefaultSetAsideAmount(owner, "cage", 4))
			if amount == 0 {
				continue
			}
			if n := plunderSetAsideUpTo(owner, opponent, kingdom, amount, "cage"); n > 0 {
				plunderAppendDurationMat(owner, "cage", 1)
			}
		}
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if other != owner || kingdom == nil || !IsCard(gainedID) || !MustCard(gainedID).HasType(CardTypeVictory) {
			return
		}
		if plunderCountDurationMat(owner, "cage") == 0 || plunderSetAsideContains(owner, "cage") {
			return
		}
		plunderTrashInPlayCopy(owner, kingdom, "cage")
		owner.SetAside = append(owner.SetAside, "cage") // trigger sentinel
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		if !plunderSetAsideContains(owner, "cage") {
			return // not triggered yet: keep waiting in play
		}
		kept := owner.SetAside[:0]
		for _, id := range owner.SetAside {
			if id != "cage" {
				kept = append(kept, id)
			}
		}
		owner.SetAside = kept
		plunderRemoveAllDurationMat(owner, "cage")
		for _, id := range append([]string(nil), owner.SetAside...) {
			owner.TakeFromSetAside(id)
		}
	}})

	// Crucible $4, Treasure: trash a card from your hand; +$1 per $1 it
	// costs. Choice approximation: trash the highest-cost card in hand
	// (maximises the coins). With a kingdom the trash goes through
	// TrashCardFromHand, so trashing a Jewelled Egg here gains a Loot
	// via its OnTrashEffect; with a nil kingdom (direct
	// PlayTreasureFromHand) it falls back to a manual trash.
	RegisterCard(&Card{ID: "crucible", Name: "Crucible", Cost: 4, Types: cardTypes(CardTypeTreasure), Coin: 0, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, kingdom *Kingdom, quantity int) {
		for i := 0; i < quantity; i++ {
			best := ""
			bestCost := -1
			ids := make([]string, 0, len(owner.Hand))
			for id, n := range owner.Hand {
				if n > 0 {
					ids = append(ids, id)
				}
			}
			sort.Strings(ids)
			for _, id := range ids {
				if c := MustCard(id).Cost; c > bestCost {
					bestCost = c
					best = id
				}
			}
			trashed := false
			if best != "" {
				if kingdom != nil {
					trashed = owner.TrashCardFromHand(kingdom, best, 1)
				} else {
					trashed = plunderManualTrash(owner, best)
				}
			}
			if trashed {
				owner.Coins += bestCost
			}
		}
	}})

	// Figurine $5, Treasure: +2 Cards. You may discard an Action card
	// for +1 Buy and +$1. Choice approximation: discard only a duplicate
	// Action (2+ copies in hand); otherwise keep the drawn cards, as
	// discarding a unique Action for $1+Buy is usually a loss.
	// Wave-5: left on this duplicate-discard heuristic per the Plunder
	// inventory — the may and the which-duplicate pick are intertwined
	// in one heuristic and no MayDo gate is wired here.
	RegisterCard(&Card{ID: "figurine", Name: "Figurine", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 0, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Draw(2 * quantity)
		for i := 0; i < quantity; i++ {
			dup := ""
			ids := make([]string, 0, len(owner.Hand))
			for id, n := range owner.Hand {
				if n >= 2 && MustCard(id).HasType(CardTypeAction) {
					ids = append(ids, id)
				}
			}
			if len(ids) > 0 {
				sort.Strings(ids)
				dup = ids[0]
			}
			if dup != "" && owner.DiscardCardFromHand(dup, 1) {
				owner.Buys++
				owner.Coins++
			}
		}
	}})

	// Gondola $4, Treasure-Duration: either now or at the start of your
	// next turn, +$2. When you gain this, you may play an Action card
	// from your hand. Approximation: the "now" branch is always taken
	// (so no DurationMat entry); the when-gain clause is not tracked.
	RegisterCard(&Card{ID: "gondola", Name: "Gondola", Cost: 4, Types: cardTypes(CardTypeTreasure, CardTypeDuration), Coin: 0, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Coins += 2 * quantity
	}})

	// Jewelled Egg $2, Treasure: worth $1, +1 Buy. When you trash this,
	// gain a Loot — now a real OnTrashEffect fired by
	// TrashCardFromHand, so any effect (this file's or another's)
	// trashing an Egg through that path triggers it. Manual trashes
	// that bypass TrashCardFromHand (nil-kingdom fallbacks) do not.
	// (If the Loot gained is Doubloons, its Gold is suppressed by the
	// hookDepth guard; see plunderGainLoot.)
	RegisterCard(&Card{ID: "jewelled_egg", Name: "Jewelled Egg", Cost: 2, Types: cardTypes(CardTypeTreasure), Coin: 1, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Coins += quantity
		owner.Buys += quantity
	}, OnTrashEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom != nil {
			plunderGainLoot(owner, kingdom, false)
		}
	}})

	// King's Cache $7, Treasure: you may play a Treasure from your hand
	// three times. Approximation: play the highest-Coin Treasure in
	// hand (excluding King's Cache) with quantity up to 3 per copy —
	// the engine's quantity parameter stands in for replaying one
	// Treasure card three times (most PlayTreasureFull effects scale
	// linearly with quantity). Opponent/kingdom are threaded through
	// playTreasureFromHand so replayed treasures resolve fully.
	RegisterCard(&Card{ID: "kings_cache", Name: "King's Cache", Cost: 7, Types: cardTypes(CardTypeTreasure), Coin: 0, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		best := ""
		bestCoin := -1
		ids := make([]string, 0, len(owner.Hand))
		for id, n := range owner.Hand {
			if n > 0 && id != "kings_cache" && MustCard(id).HasType(CardTypeTreasure) {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			if coin := MustCard(id).Coin; coin > bestCoin {
				bestCoin = coin
				best = id
			}
		}
		if best != "" {
			n := owner.Hand[best]
			if n > 3*quantity {
				n = 3 * quantity
			}
			_ = owner.playTreasureFromHand(best, n, opponent, kingdom)
		}
	}})

	// Pendant $5, Treasure: +$1 per differently named Treasure you have
	// in play. Pendant itself counts (it is in play once played; the
	// engine runs the treasure effect before appending it to CardsInPlay).
	RegisterCard(&Card{ID: "pendant", Name: "Pendant", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 0, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		seen := map[string]bool{"pendant": true}
		for _, id := range owner.CardsInPlay {
			if IsCard(id) && MustCard(id).HasType(CardTypeTreasure) {
				seen[id] = true
			}
		}
		owner.Coins += len(seen) * quantity
	}})

	// Pickaxe $5, Treasure: worth $1. Trash a card from your hand; if
	// it costs $3 or more, gain a Loot to your hand. Choice heuristic:
	// trash the cheapest card costing $3+ (to trigger the Loot while
	// losing least); if nothing costs $3+, trash nothing (declined —
	// trashing a cheaper card gains nothing). The trash goes through
	// TrashCardFromHand when a kingdom is present (so a trashed
	// Jewelled Egg also gains a Loot via OnTrashEffect); the Loot-to-
	// hand gain needs a kingdom and is skipped on nil-kingdom calls.
	RegisterCard(&Card{ID: "pickaxe", Name: "Pickaxe", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 1, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += quantity
		for i := 0; i < quantity; i++ {
			best := ""
			bestCost := -1
			ids := make([]string, 0, len(owner.Hand))
			for id, n := range owner.Hand {
				if n > 0 && MustCard(id).Cost >= 3 {
					ids = append(ids, id)
				}
			}
			sort.Strings(ids)
			for _, id := range ids {
				if c := MustCard(id).Cost; best == "" || c < bestCost {
					bestCost = c
					best = id
				}
			}
			trashed := false
			if best != "" {
				if kingdom != nil {
					trashed = owner.TrashCardFromHand(kingdom, best, 1)
				} else {
					trashed = plunderManualTrash(owner, best)
				}
			}
			if trashed && kingdom != nil {
				plunderGainLoot(owner, kingdom, true)
			}
		}
	}})

	// Rope $4, Treasure-Duration: worth $1, +1 Buy. At the start of
	// your next turn, +1 Card and you may trash a card from your hand
	// (DurationMat/DurationEffect draws first, then the optional
	// trash — wiki FAQ order — heuristic: trash a Curse/Estate if
	// held, through TrashCardFromHand).
	RegisterCard(&Card{ID: "rope", Name: "Rope", Cost: 4, Types: cardTypes(CardTypeTreasure, CardTypeDuration), Coin: 1, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Coins += quantity
		owner.Buys += quantity
		plunderAppendDurationMat(owner, "rope", quantity)
	}, DurationEffect: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Draw(1)
		for _, id := range []string{"curse", "estate"} {
			if owner.Hand[id] == 0 {
				continue
			}
			trashed := false
			if kingdom != nil {
				trashed = owner.TrashCardFromHand(kingdom, id, 1)
			} else {
				trashed = plunderManualTrash(owner, id)
			}
			if trashed {
				break
			}
		}
		RemoveDurationEntry(owner, "rope")
	}})

	// Sack of Loot $6, Treasure: worth $1, +1 Buy, gain a Loot (to
	// discard, per Loot rules; skipped on nil-kingdom calls).
	RegisterCard(&Card{ID: "sack_of_loot", Name: "Sack of Loot", Cost: 6, Types: cardTypes(CardTypeTreasure), Coin: 1, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += quantity
		owner.Buys += quantity
		for i := 0; i < quantity && kingdom != nil; i++ {
			plunderGainLoot(owner, kingdom, false)
		}
	}})

	// Silver Mine $5, Treasure: gain a Treasure costing less than this
	// ($5) to your hand (choice via plunderChooseTreasureGain).
	RegisterCard(&Card{ID: "silver_mine", Name: "Silver Mine", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 0, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		for i := 0; i < quantity && kingdom != nil; i++ {
			if gain := plunderChooseTreasureGain(owner, opponent, kingdom, 5); gain != "" {
				_ = owner.GainToHand(kingdom, gain, 1)
			}
		}
	}})

	// Tools $4, Treasure: gain a copy of a card anyone has in play.
	// Choice heuristic: the highest-cost card in play (own or
	// opponent's CardsInPlay) that is in the Supply; Tools itself is
	// a candidate (wiki FAQ — it is in play, and the engine runs this
	// effect before the hand->in-play move, so it is added
	// explicitly). Loot in play cannot be gained (not in the Supply
	// as a grouped pile; candidates with no supply copies are
	// skipped and the next-best is tried — a deviation from "gain
	// nothing" when the chosen card is Loot, documented here).
	RegisterCard(&Card{ID: "tools", Name: "Tools", Cost: 4, Types: cardTypes(CardTypeTreasure), Coin: 0, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		if kingdom == nil {
			return
		}
		for i := 0; i < quantity; i++ {
			seen := map[string]bool{"tools": true}
			candidates := []string{"tools"}
			for _, id := range owner.CardsInPlay {
				if !seen[id] && IsCard(id) {
					seen[id] = true
					candidates = append(candidates, id)
				}
			}
			if opponent != nil {
				for _, id := range opponent.CardsInPlay {
					if !seen[id] && IsCard(id) {
						seen[id] = true
						candidates = append(candidates, id)
					}
				}
			}
			sort.Slice(candidates, func(a, b int) bool {
				ca, cb := MustCard(candidates[a]).Cost, MustCard(candidates[b]).Cost
				if ca != cb {
					return ca > cb
				}
				return candidates[a] < candidates[b]
			})
			for _, id := range candidates {
				if plunderIsLoot(id) {
					continue
				}
				if kingdom.PileAvailable(id) {
					_ = owner.Gain(kingdom, id, 1)
					break
				}
			}
		}
	}})

	// --- Loot treasures (printed cost $7*, not buyable; Coin is the
	// printed value. Gain them with plunderGainLoot. All carry
	// CardTypeLoot in addition to their other types.) ---

	// Amphora $7*, Treasure-Duration-Loot: either now or at the start of
	// your next turn, +1 Buy and +$3. Approximation: the "now" branch
	// is always taken (so no DurationMat entry).
	RegisterCard(&Card{ID: "amphora", Name: "Amphora", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeDuration, CardTypeLoot), Coin: 0, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Buys += quantity
		owner.Coins += 3 * quantity
	}})

	// Doubloons $7*, Treasure-Loot: worth $3. When you gain this, gain
	// a Gold — now a real OnGainEffect (Gain/GainToHand/GainToTopDeck/
	// GainToExile dispatch it; nested gains inside another hook are
	// suppressed by the hookDepth guard, see plunderGainLoot).
	RegisterCard(&Card{ID: "doubloons", Name: "Doubloons", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeLoot), Coin: 3, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
	}, OnGainEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom != nil {
			_ = owner.Gain(kingdom, "gold", 1)
		}
	}})

	// Endless Chalice $7*, Treasure-Duration-Loot: now and at the start
	// of each of your turns for the rest of the game, +$1 and +1 Buy.
	// DurationMat/DurationEffect, persistent: the DurationEffect
	// grants +$1/+1 Buy every turn and deliberately does NOT remove
	// its mat entry, so the copy stays in play forever (wiki FAQ).
	RegisterCard(&Card{ID: "endless_chalice", Name: "Endless Chalice", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeDuration, CardTypeLoot), Coin: 1, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Coins += quantity
		owner.Buys += quantity
		plunderAppendDurationMat(owner, "endless_chalice", quantity)
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins++
		owner.Buys++
		// Persistent: no RemoveDurationEntry here.
	}})

	// Figurehead $7*, Treasure-Duration-Loot: worth $3. At the start of
	// your next turn, +2 Cards (DurationMat/DurationEffect).
	RegisterCard(&Card{ID: "figurehead", Name: "Figurehead", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeDuration, CardTypeLoot), Coin: 3, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
		plunderAppendDurationMat(owner, "figurehead", quantity)
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		RemoveDurationEntry(owner, "figurehead")
	}})

	// Hammer $7*, Treasure-Loot: worth $3, gain a card costing up to
	// $4 (not optional; choice via ChooseGainUpToCost, Loot
	// excluded). Skipped on nil-kingdom calls.
	RegisterCard(&Card{ID: "hammer", Name: "Hammer", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeLoot), Coin: 3, HasCoinInText: true, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
		for i := 0; i < quantity && kingdom != nil; i++ {
			if gain := ChooseGainUpToCost(owner, opponent, kingdom, 4, GainOptions{Accept: func(c *Card) bool { return !plunderIsLoot(c.ID) }}); gain != "" {
				_ = owner.Gain(kingdom, gain, 1)
			}
		}
	}})

	// Insignia $7*, Treasure-Loot (wiki-verified): worth $3. This
	// turn, when you gain a card, you may put it onto your deck.
	// WatchGainEffect, self-only (other == owner), firing on every
	// gain while an Insignia copy is in CardsInPlay this turn (the
	// clause is not once-only, so there is no consumption; a copy
	// merely in hand does not fire). The "may" is always taken —
	// the gained copy is moved onto the top of the deck from wherever
	// it landed (see TopdeckGainedCard for the destination
	// heuristic). Cards gained to the top of the deck already need
	// no move.
	RegisterCard(&Card{ID: "insignia", Name: "Insignia", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeLoot), Coin: 3, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
	}, WatchGainEffect: func(owner, other *Player, _ *Kingdom, gainedID string) {
		if other != owner || !IsCard(gainedID) {
			return
		}
		if countInPlay(owner, "insignia") == 0 {
			return
		}
		TopdeckGainedCard(owner, gainedID)
	}})

	// Jewels $7*, Treasure-Duration-Loot: worth $3, +1 Buy. At the start
	// of your next turn, put this on the bottom of your deck
	// (DurationMat/DurationEffect: removes the mat entry and moves
	// the retained in-play copy to the bottom of the deck — Deck[0]
	// is the top, so append is the bottom — instead of discarding it
	// at Cleanup).
	RegisterCard(&Card{ID: "jewels", Name: "Jewels", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeDuration, CardTypeLoot), Coin: 3, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
		owner.Buys += quantity
		plunderAppendDurationMat(owner, "jewels", quantity)
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		RemoveDurationEntry(owner, "jewels")
		if RemoveOneFromPlay(owner, "jewels") {
			owner.Deck = append(owner.Deck, "jewels")
		}
	}})

	// Orb $7*, Treasure-Loot: look through your discard pile; choose
	// one: play an Action or Treasure from it, or +1 Buy and +$3.
	// Implemented with PlayTreasureFull: the highest-cost Action-or-
	// Treasure in discard is played (removed from discard into hand,
	// then played free — PlayCardFromHandFree for Actions,
	// playTreasureFromHand for Treasures); if discard holds neither,
	// the +1 Buy/+$3 branch is taken. Choice heuristic (documented):
	// always play from discard when possible, even when +$3 might be
	// better; per-copy quantity loop like other treasures.
	RegisterCard(&Card{ID: "orb", Name: "Orb", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeLoot), Coin: 0, HasCoinInText: true, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		for i := 0; i < quantity; i++ {
			best := ""
			bestCost := -1
			ids := make([]string, 0, len(owner.Discard))
			for _, id := range owner.Discard {
				if IsCard(id) {
					ids = append(ids, id)
				}
			}
			sort.Strings(ids)
			for _, id := range ids {
				card := MustCard(id)
				if (card.HasType(CardTypeAction) || card.HasType(CardTypeTreasure)) && card.Cost > bestCost {
					bestCost = card.Cost
					best = id
				}
			}
			if best != "" && plunderRemoveFromDiscard(owner, best) {
				owner.Hand[best]++
				if MustCard(best).HasType(CardTypeAction) && MustCard(best).PlayAction != nil {
					PlayCardFromHandFree(owner, opponent, kingdom, best)
				} else {
					_ = owner.playTreasureFromHand(best, 1, opponent, kingdom)
				}
			} else {
				owner.Buys++
				owner.Coins += 3
			}
		}
	}})

	// Prize Goat $7*, Treasure-Loot: worth $3, +1 Buy. You may trash a
	// card from your hand. Choice approximation: trashes a
	// Curse/Estate if held (through TrashCardFromHand when a kingdom
	// is present, else manual fallback); otherwise declined.
	RegisterCard(&Card{ID: "prize_goat", Name: "Prize Goat", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeLoot), Coin: 3, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
		owner.Buys += quantity
		for i := 0; i < quantity; i++ {
			for _, id := range []string{"curse", "estate"} {
				if owner.Hand[id] == 0 {
					continue
				}
				trashed := false
				if kingdom != nil {
					trashed = owner.TrashCardFromHand(kingdom, id, 1)
				} else {
					trashed = plunderManualTrash(owner, id)
				}
				if trashed {
					break
				}
			}
		}
	}})

	// Puzzle Box $7*, Treasure-Loot: worth $3, +1 Buy. You may set
	// aside a card from your hand face down; put it into your hand at
	// end of turn. Approximation: discard one card now (set-aside
	// stand-in) and return it next turn via NextTurnCards.
	RegisterCard(&Card{ID: "puzzle_box", Name: "Puzzle Box", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeLoot), Coin: 3, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
		owner.Buys += quantity
		for i := 0; i < quantity; i++ {
			if plunderDiscardUpToOwner(owner, 1) == 1 {
				owner.NextTurnCards++
			}
		}
	}})

	// Sextant $7*, Treasure-Loot: worth $3, +1 Buy. Look at the top 5
	// cards of your deck; discard any number; put the rest back in any
	// order. Choice approximation: discard only Curses and
	// Victory-only cards (the usual discards); keep everything else on
	// top in reveal order.
	RegisterCard(&Card{ID: "sextant", Name: "Sextant", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeLoot), Coin: 3, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
		owner.Buys += quantity
		for i := 0; i < quantity; i++ {
			revealed := revealTopNCards(owner, 5)
			kept := make([]string, 0, len(revealed))
			for _, id := range revealed {
				card := MustCard(id)
				if id == "curse" || (card.HasType(CardTypeVictory) && !card.HasType(CardTypeTreasure) && !card.HasType(CardTypeAction)) {
					owner.Discard = append(owner.Discard, id)
				} else {
					kept = append(kept, id)
				}
			}
			plunderPutBackOnTop(owner, kept)
		}
	}})

	// Shield $7*, Treasure-Reaction-Loot: worth $3, +1 Buy. When
	// another player plays an Attack, you may first reveal this from
	// your hand to be unaffected. Approximation (remains): passive —
	// this engine never invokes reactions, and the shared
	// AttackBlocked helper (mechanics.go, out of scope here) does not
	// check for Shield in hand, so Plunder attacks are not Shield-blocked.
	RegisterCard(&Card{ID: "shield", Name: "Shield", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeReaction, CardTypeLoot), Coin: 3, HasCoinInText: true, PlayTreasureFull: func(owner, _ *Player, _ *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
		owner.Buys += quantity
	}})

	// Spell Scroll $7*, Action-Treasure-Loot: trash this to gain a
	// cheaper card; if it's an Action or Treasure, you may play it.
	// Both phases now resolve it (wiki: playable in Action or Buy
	// phase; playing it as an Action uses an Action, playing the
	// gained card does not): PlayAction for the Action phase and
	// PlayTreasureFull for the treasure phase, both via
	// plunderSpellScrollEffect (see its comment for the gained-to-
	// hand and self-trash-timing approximations). "Cheaper" is up to
	// $6 (less than $7*); Loot excluded (not in the Supply).
	RegisterCard(&Card{ID: "spell_scroll", Name: "Spell Scroll", Cost: 7, Types: cardTypes(CardTypeAction, CardTypeTreasure, CardTypeLoot), Coin: 0,
		PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
			plunderSpellScrollEffect(owner, opponent, kingdom)
		},
		PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
			for i := 0; i < quantity; i++ {
				plunderSpellScrollEffect(owner, opponent, kingdom)
			}
		}})

	// Staff $7*, Treasure-Loot: worth $3, +1 Buy. You may play an
	// Action card from your hand. Implemented via
	// PlayCardFromHandFree: the heuristic Action from hand
	// (ActionPlayPriority, else highest-cost) is removed from hand,
	// appended to CardsInPlay, and its PlayAction invoked with the
	// real opponent/kingdom, consuming no Action (Staff says "play
	// an Action from your hand", not "play as if from hand spending
	// an Action" — direct invocation is required because
	// PlayActionFromHand demands Actions >= 1 and consumes one).
	RegisterCard(&Card{ID: "staff", Name: "Staff", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeLoot), Coin: 3, HasCoinInText: true, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
		owner.Buys += quantity
		for i := 0; i < quantity; i++ {
			if id := plunderPickActionFromHand(owner, opponent, kingdom); id != "" {
				PlayCardFromHandFree(owner, opponent, kingdom, id)
			}
		}
	}})

	// Sword $7*, Treasure-Attack-Loot (wiki-verified): worth $3,
	// +1 Buy. Each other player discards down to 4 cards in hand.
	// NOTE the phase prompt's "down to 3 if you have a Treasure in
	// play" is NOT the card: wiki/rulebook text is unconditional
	// discard-down-to-4 (verified 2026-12-11). AttackBlocked-guarded.
	RegisterCard(&Card{ID: "sword", Name: "Sword", Cost: 7, Types: cardTypes(CardTypeTreasure, CardTypeAttack, CardTypeLoot), Coin: 3, HasCoinInText: true, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		owner.Coins += 3 * quantity
		owner.Buys += quantity
		if opponent != nil && kingdom != nil && !AttackBlocked(opponent) {
			discardDownTo(opponent, owner, kingdom, 4)
		}
	}})

	// --- Events (15, wiki/rulebook-verified costs and texts) ---
	// Registered as CardTypeEvent landscapes with EventEffect; bought
	// via PurchasePhase EventBuyPriority when in Kingdom.Landscapes
	// (see player.go / landscapes.go). Costs are never reduced by
	// CostReduction there. Clauses needing observer gain hooks,
	// shuffle hooks, extra turns, or phase-return are documented per
	// event as remaining.

	// Avoid $2, Event: +1 Buy. The next time you shuffle this turn,
	// pick up to 3 of those cards to put into your discard pile.
	// Approximation (remains): Wave-3 OnShuffleEffect fires only for
	// owned Projects (see landscapes.go), and a bought Event has no
	// per-player pending state to key a one-shot shuffle rider off,
	// so only the +1 Buy lands. Cumulative buys would stack in real
	// play; here each buy is a separate +1 Buy.
	RegisterCard(&Card{ID: "avoid", Name: "Avoid", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys++
	}})

	// Bury $1, Event: +1 Buy. Put any card from your discard pile on
	// the bottom of your deck. Choice heuristic: bottom the
	// lowest-value discard (plunderCardScore; ties by latest in
	// discard). Bottom = append (Deck[0] is top).
	RegisterCard(&Card{ID: "bury", Name: "Bury", Cost: 1, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys++
		if len(owner.Discard) == 0 {
			return
		}
		bestIdx := len(owner.Discard) - 1
		bestScore := plunderCardScore(owner.Discard[bestIdx])
		for i, id := range owner.Discard {
			if s := plunderCardScore(id); s <= bestScore {
				bestIdx, bestScore = i, s
			}
		}
		id := owner.Discard[bestIdx]
		owner.Discard = append(owner.Discard[:bestIdx], owner.Discard[bestIdx+1:]...)
		owner.Deck = append(owner.Deck, id)
	}})

	// Deliver $2, Event: +1 Buy. This turn, each time you gain a
	// card, set it aside, and put it into your hand at end of turn.
	// Approximation (remains): although WatchGainEffect now exists, a
	// bought Event is a shared landscape with no per-player pending
	// state recording that it was bought this turn, so the rider is
	// not tracked; only the +1 Buy lands.
	RegisterCard(&Card{ID: "deliver", Name: "Deliver", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys++
	}})

	// Foray $3, Event: Discard 3 cards, revealing them. If they have
	// 3 different names, gain a Loot. Choice heuristic: discard
	// greedily toward 3 distinct names (chooseDiscardCard, excluding
	// names already picked); if 3 distinct cannot be had, still
	// discard 3 (no Loot) when possible. Wave-5: left unmigrated —
	// the discard-3-distinct pick is a multi-pick heuristic and the
	// amount (3) is fixed by the text, so there is no single
	// MayDo/ChooseMode/ChooseAmount point to route it through.
	RegisterCard(&Card{ID: "foray", Name: "Foray", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		picked := map[string]bool{}
		discarded := 0
		for i := 0; i < 3; i++ {
			// Prefer a not-yet-picked name.
			pick := ""
			for attempt := 0; attempt < 4 && pick == ""; attempt++ {
				c := chooseDiscardCard(owner, opponent, kingdom, false)
				if c == "" {
					break
				}
				if !picked[c] {
					pick = c
				} else if attempt == 3 {
					pick = c
				} else {
					// Temporarily hide picked copies by discarding
					// a different-name card first is complex; fall
					// back to scanning hand deterministically.
					ids := make([]string, 0, len(owner.Hand))
					for id, n := range owner.Hand {
						if n > 0 && !picked[id] {
							ids = append(ids, id)
						}
					}
					sort.Strings(ids)
					if len(ids) > 0 {
						pick = ids[0]
					} else {
						pick = c
					}
				}
			}
			if pick == "" || !owner.DiscardCardFromHand(pick, 1) {
				break
			}
			picked[pick] = true
			discarded++
		}
		if discarded == 3 && len(picked) == 3 && kingdom != nil {
			plunderGainLoot(owner, kingdom, false)
		}
	}})

	// Invasion $10, Event: You may play an Attack from your hand.
	// Gain a Duchy. Gain an Action onto your deck. Gain a Loot; play
	// it. Done in that order (wiki FAQ): optional Attack played free
	// via PlayCardFromHandFree if held (heuristic pick; a
	// Treasure-Attack fallback pick is rejected by the canonical
	// Action-only free play and stays in hand), Duchy
	// gained, heuristic Action gained to top of deck, Loot gained to
	// discard then played (removed from discard into hand and played
	// via playTreasureFromHand/playTreasureFull; a Spell Scroll Loot
	// played this way resolves its Full effect).
	RegisterCard(&Card{ID: "invasion", Name: "Invasion", Cost: 10, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		if id := plunderPickAttackFromHand(owner, opponent, kingdom); id != "" {
			PlayCardFromHandFree(owner, opponent, kingdom, id)
		}
		_ = owner.Gain(kingdom, "duchy", 1)
		if gain := plunderChooseActionGain(owner, opponent, kingdom); gain != "" {
			_ = owner.GainToTopDeck(kingdom, gain, 1)
		}
		if lootID := plunderGainLoot(owner, kingdom, false); lootID != "" && plunderRemoveFromDiscard(owner, lootID) {
			owner.Hand[lootID]++
			_ = owner.playTreasureFromHand(lootID, 1, opponent, kingdom)
		}
	}})

	// Journey $4, Event: Once per turn, if the previous turn was not
	// yours, you don't discard cards from play in Clean-up this turn,
	// and take an extra turn after this one. Approximation (remains,
	// entirely): this engine has no extra-turn scheduling and
	// Cleanup always discards in-play cards except DurationMat
	// retentions, so the EventEffect intentionally does nothing
	// beyond registering cost/type for landscape buys.
	RegisterCard(&Card{ID: "journey", Name: "Journey", Cost: 4, Types: cardTypes(CardTypeEvent), EventEffect: func(_, _ *Player, _ *Kingdom) {
	}})

	// Launch $3, Event: Once per turn: Return to your Action phase.
	// +1 Card, +1 Action, and +1 Buy. Approximation: PurchasePhase
	// runs after ActionPhase in Turn's fixed order and there is no
	// phase-return hook, so the +1/+1/+1 is granted immediately
	// (the Action is usable only if a caller re-runs phases);
	// once-per-turn is enforced only to the extent PurchasePhase
	// buys each Event at most once per phase.
	RegisterCard(&Card{ID: "launch", Name: "Launch", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions++
		owner.Buys++
	}})

	// Looting $6, Event: Gain a Loot.
	RegisterCard(&Card{ID: "looting", Name: "Looting", Cost: 6, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom != nil {
			plunderGainLoot(owner, kingdom, false)
		}
	}})

	// Maelstrom $4, Event: Trash 3 cards from your hand. Each other
	// player with 5 or more cards in hand trashes one of them. (Not
	// an Attack: no AttackBlocked check, per wiki FAQ that Moat
	// cannot defend.) Choice heuristic: beneficial-trash picks.
	RegisterCard(&Card{ID: "maelstrom", Name: "Maelstrom", Cost: 4, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		for i := 0; i < 3; i++ {
			id := owner.chooseTrashFromHand(opponent, kingdom, true)
			if id == "" || !owner.TrashCardFromHand(kingdom, id, 1) {
				break
			}
		}
		if opponent != nil && totalInHand(opponent) >= 5 {
			if id := opponent.chooseTrashFromHand(owner, kingdom, true); id != "" {
				_ = opponent.TrashCardFromHand(kingdom, id, 1)
			}
		}
	}})

	// Mirror $3, Event: +1 Buy. The next time you gain an Action card
	// this turn, gain a copy of it. Approximation (remains): as with
	// Deliver, a bought Event has no per-player pending state for a
	// WatchGainEffect to key off; only the +1 Buy lands.
	RegisterCard(&Card{ID: "mirror", Name: "Mirror", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys++
	}})

	// Peril $2, Event: You may trash an Action card from your hand to
	// gain a Loot. Choice heuristic: trash the lowest-cost Action in
	// hand (deterministic, ties by ID) through TrashCardFromHand.
	RegisterCard(&Card{ID: "peril", Name: "Peril", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		best := ""
		bestCost := -1
		ids := make([]string, 0, len(owner.Hand))
		for id, n := range owner.Hand {
			if n > 0 && MustCard(id).HasType(CardTypeAction) {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			if c := MustCard(id).Cost; best == "" || c < bestCost {
				bestCost = c
				best = id
			}
		}
		if best != "" && owner.TrashCardFromHand(kingdom, best, 1) {
			plunderGainLoot(owner, kingdom, false)
		}
	}})

	// Prepare $3, Event: Set aside your hand face up. At the start of
	// your next turn, play those Actions and Treasures in any order,
	// then discard the rest. Approximation (remains, entirely): there
	// is no clean set-aside storage for a bought Event (Exile is the
	// shared Menagerie mat) and no next-turn replay hook for stored
	// hands, so the hand simply stays (not set aside) — deviating
	// from the mandatory set-aside. Documented rather than faked via
	// Exile/DurationMat abuse.
	RegisterCard(&Card{ID: "prepare", Name: "Prepare", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(_, _ *Player, _ *Kingdom) {
	}})

	// Prosper $10, Event: Gain a Loot, plus any number of differently
	// named Treasures. Choice heuristic (documented): gain the Loot,
	// then gain a Gold and a Silver (once each, if in the Supply) —
	// the bot takes the strongest differently-named Treasures rather
	// than enumerating all piles. Wave-5: left unmigrated — the gains
	// are priority-shaped Treasure picks, not a mode/amount choice
	// the policy API can express.
	RegisterCard(&Card{ID: "prosper", Name: "Prosper", Cost: 10, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		plunderGainLoot(owner, kingdom, false)
		_ = owner.Gain(kingdom, "gold", 1)
		_ = owner.Gain(kingdom, "silver", 1)
	}})

	// Rush $2, Event: +1 Buy. The next time you gain an Action card
	// this turn, play it. Approximation (remains): as with Deliver, a
	// bought Event has no per-player pending state for a
	// WatchGainEffect to key off; only +1 Buy lands.
	RegisterCard(&Card{ID: "rush", Name: "Rush", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys++
	}})

	// Scrounge $3, Event: Choose one: Trash a card from your hand; or
	// gain an Estate from the trash, and if you did, gain a card
	// costing up to $5. Choice heuristic: prefer the Estate branch
	// when an Estate is in the trash (then gain up-to-$5 via
	// ChooseGainUpToCost); otherwise trash a
	// beneficial-priority card from hand. Gaining the Estate uses
	// RemoveFromTrash + addToDiscard (the unexported gain-to-discard
	// path, since it is not a Supply gain).
	RegisterCard(&Card{ID: "scrounge", Name: "Scrounge", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		if kingdom.Trash["estate"] > 0 && kingdom.RemoveFromTrash("estate", 1) {
			owner.addToDiscard("estate", 1)
			if gain := ChooseGainUpToCost(owner, opponent, kingdom, 5, GainOptions{Accept: func(c *Card) bool { return !plunderIsLoot(c.ID) }}); gain != "" {
				_ = owner.Gain(kingdom, gain, 1)
			}
			return
		}
		if id := owner.chooseTrashFromHand(opponent, kingdom, true); id != "" {
			_ = owner.TrashCardFromHand(kingdom, id, 1)
		}
	}})

	// --- Traits (15, Wave 6; module-verified texts/costs) ---
	// Registered with CardTypeTrait only and Cost 0: traits are never
	// bought or gained, Kingdom.Initialize skips them (no supply
	// pile), KingdomPileIDs skips them (no selection slot), and
	// selectTraitsForGame may attach up to 2 of them to distinct
	// Action/Treasure Kingdom piles (Kingdom.Traits, pile -> trait).
	// TraitGainEffect fires once per copy gained FROM THE TRAITED
	// PILE, after the gained card's OnGainEffect and watchers, with
	// nested gains landing but their hooks suppressed by the shared
	// hookDepth guard (see fireTraitGain, supply.go). TraitBuyEffect
	// is nil on all 15: no Plunder trait text is buy-triggered
	// (module-verified).
	//
	// Phase 7B plug-in (Wave-7 dispatch, docs/mechanics-hooks.md):
	// the nine Wave-6 deferrals below now carry their Wave-7 fields
	// on the TRAIT cards — signature
	// func(owner, opponent, kingdom, cardID) with cardID = the
	// traited pile's ID, owner = that copy's owner. Fated:
	// TraitShuffleEffect (once per distinct pile in deck). Fawning:
	// WatchGainEffect (the Wave-7 trait watcher zone queues trait
	// IDs from Kingdom.Traits with owner == other == actor, so it
	// fires at all). Friendly/Patient: TraitCleanupHandEffect
	// (per copy in hand at cleanup step 3b). Patient's next-turn
	// play: DurationEffect on the trait card (Hasty pattern).
	// Inspiring/Reckless: TraitPlayEffect (from noteActionPlayed,
	// WatchPlay first). Reckless return + Tireless: TraitPostDraw-
	// Effect (after the cleanup draw, per copy discarded from
	// play). Shy: TraitTurnStartHandEffect (per copy in hand at
	// Turn start). Friendly/Shy once-per-turn FAQ limits are
	// plug-in gates via a LandmarkTokens turn marker
	// (plunderTraitTurnMarker). Inherited remains field-less core
	// setup (game.go, verified below).

	// Cheap (module: "Cheap cards cost [1] less."): the pile's coin
	// cost is reduced by $1 for the whole game. Kingdom.EffectiveCost
	// applies TraitCostMod to the coin cost only (Potion/Debt
	// unchanged), clamped at $0, and PurchasePhase/chooseBuyUpToCost/
	// the gain pickers already compare against EffectiveCost.
	RegisterCard(&Card{ID: "cheap", Name: "Cheap", Cost: 0, Types: cardTypes(CardTypeTrait), TraitCostMod: -1})

	// Cursed (module: "When you gain a Cursed card, gain a Loot and a
	// Curse."; FAQ: no Curses left still gains the Loot):
	// TraitGainEffect gains a Loot (plunderGainLoot; to discard, per
	// Loot rules) then a Curse, in printed order. Both gains land
	// inside the trait hook, so their OnGain/Watch/Trait hooks are
	// suppressed by hookDepth (a Loot gained this way that is
	// Doubloons does not gain its Gold) — the documented guard cost.
	RegisterCard(&Card{ID: "cursed", Name: "Cursed", Cost: 0, Types: cardTypes(CardTypeTrait), TraitGainEffect: func(owner, _ *Player, kingdom *Kingdom, _ string) {
		if owner == nil || kingdom == nil {
			return
		}
		plunderGainLoot(owner, kingdom, false)
		_ = owner.Gain(kingdom, "curse", 1)
	}})

	// Fated (module: "When shuffling, you may look through the cards
	// and reveal Fated cards to put them on the top or bottom.";
	// FAQ: any number, split top/bottom, other cards shuffled
	// normally): TraitShuffleEffect — the Wave-7 shuffle step fires
	// ONCE PER DISTINCT traited pile ID in the shuffled deck, and
	// this effect moves ONE copy of that pile to the TOP of the
	// deck (first copy found; the rest stay shuffled). Heuristic /
	// deviations (documented): the top/bottom split and the
	// multi-copy choice are the player's in the real game — the
	// engine default always takes the top (no MayDo/bottom policy
	// is consulted), and with several copies only one is placed;
	// Patron's reveal-for-Coffers FAQ interaction is not modelled
	// (revealing happens implicitly via the move, no Coffers).
	RegisterCard(&Card{ID: "fated", Name: "Fated", Cost: 0, Types: cardTypes(CardTypeTrait), TraitShuffleEffect: func(owner, _ *Player, _ *Kingdom, cardID string) {
		if owner == nil {
			return
		}
		for i, id := range owner.Deck {
			if id == cardID {
				owner.Deck = append(owner.Deck[:i], owner.Deck[i+1:]...)
				owner.Deck = append([]string{cardID}, owner.Deck...)
				break
			}
		}
	}})

	// Fawning (module: "When you gain a Province, gain a Fawning
	// card."; FAQ: mandatory): WatchGainEffect on the trait card
	// (the Wave-7 trait watcher zone queues it with
	// owner == other == actor, so the gainer is the one who
	// gains). When the gained ID is Province, gain one copy from
	// the first AVAILABLE pile traited Fawning (sorted pile order;
	// for a split pile the trait sits on both halves and only the
	// available top segment can be taken — the gain lands inside
	// the watcher, so its own hooks are suppressed by hookDepth).
	// Deviation (documented): WatchGain fires once per GAIN EVENT,
	// not per copy, so a single Gain(province, 2) call gains one
	// Fawning card where the printed per-copy trigger would gain
	// two; separate gains each fire. No MayDo gate (mandatory).
	RegisterCard(&Card{ID: "fawning", Name: "Fawning", Cost: 0, Types: cardTypes(CardTypeTrait), WatchGainEffect: func(owner, _ *Player, kingdom *Kingdom, gainedID string) {
		if owner == nil || kingdom == nil || gainedID != "province" {
			return
		}
		for _, pile := range plunderPilesWithTrait(kingdom, "fawning") {
			if kingdom.PileAvailable(pile) {
				_ = owner.Gain(kingdom, pile, 1)
				break
			}
		}
	}})

	// Friendly (module: "At the start of your Clean-up phase, you
	// may discard a Friendly card to gain a Friendly card."; FAQ:
	// one per turn this way; a split pile may trade names):
	// TraitCleanupHandEffect (cleanup step 3b, fires per traited
	// hand copy BEFORE the hand discard, so a copy put into hand
	// by a CleanupEffect is included). Once-per-turn gate: the
	// LandmarkTokens marker "friendly:<TurnNumber>" is
	// checked-and-set (plunderTraitTurnUsed) BEFORE discarding, so
	// later per-copy firings this turn are no-ops. The "may" is
	// MayDo("friendly", default true) — discarding a hand copy
	// that cleanup would discard anyway for a gained copy is
	// normally free. The discard routes through
	// discardCardFromHand (its OnDiscard/WatchDiscard hooks fire);
	// the gain goes to the discard pile (usual Gain) from the
	// pile plunderPickFriendlyGain chooses (BuyPriority first,
	// else a different-named available Friendly pile — the
	// split-pile trade — else the same pile). Bookkeeping: the
	// gain lands AFTER the GainedThisTurn reset, so the entries
	// it records are trimmed back to the pre-gain length — the
	// Friendly gain belongs to the ENDING turn and must not
	// pollute next turn's gained-tracking (Hermit-style checks).
	RegisterCard(&Card{ID: "friendly", Name: "Friendly", Cost: 0, Types: cardTypes(CardTypeTrait), TraitCleanupHandEffect: func(owner, opponent *Player, kingdom *Kingdom, cardID string) {
		if owner == nil || kingdom == nil || owner.Hand[cardID] < 1 {
			return
		}
		if plunderTraitTurnUsed(owner, "friendly") {
			return
		}
		if !owner.MayDo("friendly", opponent, kingdom, true) {
			return
		}
		gain := plunderPickFriendlyGain(owner, opponent, kingdom, cardID)
		if gain == "" {
			return
		}
		plunderMarkTraitTurnUsed(owner, "friendly")
		if !owner.discardCardFromHand(cardID, 1, opponent, kingdom) {
			return
		}
		gainedBefore := len(owner.GainedThisTurn)
		if owner.Gain(kingdom, gain, 1) {
			owner.GainedThisTurn = owner.GainedThisTurn[:gainedBefore]
		}
	}})

	// Hasty (module: "When you gain a Hasty card, set it aside, and
	// play it at the start of your next turn."): TraitGainEffect
	// moves the just-gained copy into SetAside (plunderSetAsideGained;
	// if no copy can be located, nothing is set aside and no token
	// is appended) and appends one "hasty" DurationMat entry as the
	// pending-play token. This trait card's DurationEffect — fired
	// by Turn once per DurationMat entry at the start of the
	// gainer's next Turn, the engine's standard start-of-turn
	// dispatch — removes one token and plays one pending Hasty
	// set-aside card free (no Action consumed, effect-instructed
	// play; appended to CardsInPlay before its effect, the
	// PlayCardFromHandFree order): Actions via PlayAction,
	// Treasures via PlayTreasureFull/PlayTreasure, anything else
	// (e.g. a Victory-only traited card, which traits can only sit
	// on as Action/Treasure piles anyway) simply enters play with
	// no effect. Approximations (documented): the shared ungrouped
	// SetAside can collide with Cage/Grotto/Quartermaster stores
	// (see plunderPopHastySetAside), and a card gained onto the
	// DurationMat during the opponent's turn still plays at the
	// gainer's next Turn start, which is the printed timing.
	RegisterCard(&Card{ID: "hasty", Name: "Hasty", Cost: 0, Types: cardTypes(CardTypeTrait), TraitGainEffect: func(owner, _ *Player, _ *Kingdom, gainedID string) {
		if plunderSetAsideGained(owner, gainedID) {
			plunderAppendDurationMat(owner, "hasty", 1)
		}
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner == nil || plunderCountDurationMat(owner, "hasty") == 0 {
			return
		}
		RemoveDurationEntry(owner, "hasty")
		id, ok := plunderPopHastySetAside(owner, kingdom)
		if !ok || !IsCard(id) {
			return
		}
		card := MustCard(id)
		owner.CardsInPlay = append(owner.CardsInPlay, id)
		switch {
		case card.HasType(CardTypeAction) && card.PlayAction != nil:
			card.PlayAction(owner, opponent, kingdom)
		case card.HasType(CardTypeTreasure) && card.PlayTreasureFull != nil:
			card.PlayTreasureFull(owner, opponent, kingdom, 1)
		case card.HasType(CardTypeTreasure) && card.PlayTreasure != nil:
			card.PlayTreasure(owner, 1)
		}
	}})

	// Inherited (module: "Setup: You start the game with an
	// Inherited card in place of a starting card you choose.";
	// FAQ: replaced Estates to the box, split treated as one pile
	// dealt in turn order, never "gained") — VERIFIED core setup,
	// no effect fields set (update of the Wave-6 deferral): this
	// is a setup rule, not a hook. selectTraitsForGame records
	// Kingdom.Traits BEFORE setupStartingDecks in RunGame, and
	// applyInheritedTraitSetup (game.go) then replaces one
	// starting Estate per player with a copy of the
	// Inherited-traited pile (Gain under hookDepth so it is not a
	// gain, GainedThisTurn rolled back, game-end counters
	// restored; a split pile's bottom half is skipped so one
	// Estate is replaced per player). Documented core deviations
	// (see game.go): replacement happens after Initialize's
	// shuffle/draw (the Estate is removed from wherever it sits),
	// Estates only (Shelter decks skipped), replacement to discard.
	// Nothing for this file to wire beyond keeping the trait card
	// registered.
	RegisterCard(&Card{ID: "inherited", Name: "Inherited", Cost: 0, Types: cardTypes(CardTypeTrait)})

	// Inspiring (module: "After playing an Inspiring card on your
	// turn, you may play an Action from your hand that you don't
	// have a copy of in play."; FAQ: played free after resolving
	// the Inspiring card; a different-named Inspiring card on a
	// split pile can itself trigger): TraitPlayEffect — by the
	// time noteActionPlayed fires, the Inspiring card has resolved
	// and sits in CardsInPlay, so the same-name exclusion is
	// automatic. Picks via plunderPickInspiringAction
	// (ActionPlayPriority, else highest cost), gated by
	// MayDo("inspiring", default true), and plays it free with
	// PlayCardFromHandFree (no Action consumed). PlayCardFrom-
	// HandFree does not re-enter noteActionPlayed, so the chained
	// play calls owner.noteActionPlayed explicitly afterwards
	// (Wave-7 sketch): its WatchPlay/TraitPlay fire normally,
	// which is what lets a different-named Inspiring split half
	// chain a further free Action — bounded because every chained
	// play puts a new name into CardsInPlay and removes a hand
	// card. Deviations (documented): the "after_action" reserve
	// step still runs only once, after the whole trait batch (the
	// chained play gets no reserve call of its own); the chained
	// play cannot be the turn's first Action (FirstActionPlayedID
	// was already recorded by the Inspiring play itself), which
	// matches the printed "after playing" timing.
	RegisterCard(&Card{ID: "inspiring", Name: "Inspiring", Cost: 0, Types: cardTypes(CardTypeTrait), TraitPlayEffect: func(owner, opponent *Player, kingdom *Kingdom, cardID string) {
		if owner == nil || kingdom == nil {
			return
		}
		pick := plunderPickInspiringAction(owner, opponent, kingdom)
		if pick == "" || !owner.MayDo("inspiring", opponent, kingdom, true) {
			return
		}
		if PlayCardFromHandFree(owner, opponent, kingdom, pick) {
			owner.noteActionPlayed(pick, opponent, kingdom)
		}
	}})

	// Nearby (module: "When you gain a Nearby card, +1 Buy."; FAQ:
	// each time): TraitGainEffect grants +1 Buy per gained copy
	// (the hook fires per copy, so gaining 2 grants 2 Buys).
	RegisterCard(&Card{ID: "nearby", Name: "Nearby", Cost: 0, Types: cardTypes(CardTypeTrait), TraitGainEffect: func(owner, _ *Player, _ *Kingdom, _ string) {
		if owner != nil {
			owner.Buys++
		}
	}})

	// Patient (module: "At the start of your Clean-up phase, you may
	// set aside Patient cards from your hand, to play them at the
	// start of your next turn."; FAQ: any number at once, played
	// together as ONE start-of-turn effect before other
	// start-of-turn effects; cards put into hand at cleanup start
	// (Improve trashing a Patient Fortress) included; a card that
	// can't normally be played goes into play and does nothing
	// else): TraitCleanupHandEffect sets each traited hand copy
	// aside (SetAsideFromHand; the copy survives the hand discard
	// because it left Hand) and appends one "patient" DurationMat
	// token per copy — the "may" is MayDo("patient", default true)
	// per copy. This trait card's DurationEffect (Hasty pattern):
	// the FIRST token firing removes ALL patient tokens (later
	// snapshot firings this Turn see none and no-op) and plays
	// exactly that many pending cards, in SetAside order, as one
	// batch — each popped via PopSetAside with a
	// TraitOf(id)=="patient" predicate (plunderPopPatientSetAside),
	// moved SetAside -> Hand (the pop already removed it from
	// SetAside, so the hand increment is the TakeFromSetAside
	// move), then played free: Actions via PlayCardFromHandFree,
	// Treasures via playTreasureFromHand (coins land before the
	// Action phase, as printed), anything else simply enters
	// CardsInPlay with no effect (Territory FAQ). Caveats
	// (documented): SetAside is a shared flat zone — a
	// Patient-traited card stored by Cage/Grotto/Quartermaster
	// ahead of the Patient cards can be popped instead, and the
	// batch plays in SetAside order (the real order is the
	// player's); the batch is one DurationEffect firing, so other
	// DurationMat entries AHEAD of the patient tokens still fire
	// first (the FAQ wants Patient before other start-of-turn
	// effects); Patient plays invoke effects directly and do not
	// fire noteActionPlayed, so WatchPlay/TraitPlay (e.g. an
	// Inspiring Patient card's free play) do not trigger for them
	// — the same approximation as Hasty.
	RegisterCard(&Card{ID: "patient", Name: "Patient", Cost: 0, Types: cardTypes(CardTypeTrait), TraitCleanupHandEffect: func(owner, opponent *Player, kingdom *Kingdom, cardID string) {
		if owner == nil || kingdom == nil || owner.Hand[cardID] < 1 {
			return
		}
		if !owner.MayDo("patient", opponent, kingdom, true) {
			return
		}
		if owner.SetAsideFromHand(cardID) {
			plunderAppendDurationMat(owner, "patient", 1)
		}
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner == nil {
			return
		}
		pending := plunderCountDurationMat(owner, "patient")
		if pending == 0 {
			return
		}
		plunderRemoveAllDurationMat(owner, "patient")
		for i := 0; i < pending; i++ {
			id, ok := plunderPopPatientSetAside(owner, kingdom)
			if !ok || !IsCard(id) {
				break
			}
			if owner.Hand == nil {
				owner.Hand = map[string]int{}
			}
			owner.Hand[id]++
			card := MustCard(id)
			switch {
			case card.HasType(CardTypeAction):
				_ = PlayCardFromHandFree(owner, opponent, kingdom, id)
			case card.HasType(CardTypeTreasure):
				_ = owner.playTreasureFromHand(id, 1, opponent, kingdom)
			default:
				owner.Hand[id]--
				owner.CardsInPlay = append(owner.CardsInPlay, id)
			}
		}
	}})

	// Pious (module: "When you gain a Pious card, you may trash a
	// card from your hand."; FAQ: each time you gain one):
	// TraitGainEffect trashes one hand card, gated by the Wave-5
	// policy MayDo("pious", ...) on the gainer. Default heuristic:
	// trash when chooseTrashFromHand (beneficial priorities, weakest
	// fallback) finds a pick — or, with nil Priorities, the
	// curse/estate/duchy/copper pick (plunderPickHandCard). The
	// trash routes through TrashCardFromHand when a kingdom is
	// present (a Jewelled Egg trashed this way misses its Loot
	// under the hookDepth guard — see Cursed). Fires per gained
	// copy, so gaining 2 Pious copies may trash 2 cards.
	RegisterCard(&Card{ID: "pious", Name: "Pious", Cost: 0, Types: cardTypes(CardTypeTrait), TraitGainEffect: func(owner, opponent *Player, kingdom *Kingdom, _ string) {
		if owner == nil {
			return
		}
		pick := ""
		if owner.Priorities != nil {
			pick = owner.chooseTrashFromHand(opponent, kingdom, true)
		} else {
			pick = plunderPickHandCard(owner)
		}
		if pick == "" || !owner.MayDo("pious", opponent, kingdom, true) {
			return
		}
		if kingdom != nil {
			_ = owner.TrashCardFromHand(kingdom, pick, 1)
		} else {
			plunderManualTrash(owner, pick)
		}
	}})

	// Reckless (module: "Follow the instructions of played Reckless
	// cards twice. When discarding one from play, return it to its
	// pile."; FAQ: instructions followed entirely, then again;
	// still only 1 card played, both iterations count as e.g. the
	// first play; skipping the instructions (Way/Enchantress) also
	// skips the doubling but not the return): TraitPlayEffect
	// re-invokes the played card's PlayAction DIRECTLY, once —
	// not PlayActionFromHand (no extra Action, no noteActionPlayed
	// re-entry, still 1 card played; the copy is already in
	// CardsInPlay, effect-then-move order untouched). The return
	// half is TraitPostDrawEffect: per copy discarded from play
	// this cleanup, plunderReturnCopyToPile removes it from
	// Discard, drops ownership, and returns it to its pile
	// (Supply Count++, or unshift onto its ordered queue — the
	// Trader mirror). Deviations (documented): WatchPlay watchers
	// fire BEFORE this second iteration (spec-mandated dispatch
	// order), so after-play watchers (Frigate-style) see the play
	// between iterations where the FAQ wants them after both;
	// TraitPlay is Action-only dispatch, so a Reckless TREASURE's
	// instructions are never doubled here (its return half still
	// fires); a copy a CleanupEffect moved out of play (Scheme
	// topdeck) is excluded from PostDraw and so fails to return —
	// which matches the module FAQ; a copy drawn into the new
	// hand during the cleanup draw (mid-draw reshuffle) is no
	// longer in Discard and its return is missed (the
	// CleanupEffect-on-traited-cards route would not have this
	// hole but needs fields on every traitable card file);
	// queue unshift puts a returned bottom-half split copy on the
	// queue front, and neither return path restores EmptyPilesTo
	// if the pile had just emptied (Trader-shared caveat).
	RegisterCard(&Card{ID: "reckless", Name: "Reckless", Cost: 0, Types: cardTypes(CardTypeTrait), TraitPlayEffect: func(owner, opponent *Player, kingdom *Kingdom, cardID string) {
		if owner == nil || !IsCard(cardID) {
			return
		}
		if fn := MustCard(cardID).PlayAction; fn != nil {
			fn(owner, opponent, kingdom)
		}
	}, TraitPostDrawEffect: func(owner, _ *Player, kingdom *Kingdom, cardID string) {
		if owner == nil || kingdom == nil {
			return
		}
		_ = plunderReturnCopyToPile(owner, kingdom, cardID)
	}})

	// Rich (module: "When you gain a Rich card, gain a Silver.";
	// FAQ: each time): TraitGainEffect gains a Silver per gained
	// copy (to discard, per the usual gain destination; the Silver
	// gain lands inside the trait hook, so its own hooks are
	// suppressed by hookDepth — Silver's pile can never be traited
	// in any case, being a Basic).
	RegisterCard(&Card{ID: "rich", Name: "Rich", Cost: 0, Types: cardTypes(CardTypeTrait), TraitGainEffect: func(owner, _ *Player, kingdom *Kingdom, _ string) {
		if owner != nil && kingdom != nil {
			_ = owner.Gain(kingdom, "silver", 1)
		}
	}})

	// Shy (module: "At the start of your turn, you may discard one
	// Shy card for +2 Cards."; FAQ: one per turn this way):
	// TraitTurnStartHandEffect (fires per traited hand copy at
	// Turn start, after DurationEffects). Once-per-turn gate: the
	// LandmarkTokens marker "shy:<TurnNumber>" is
	// checked-and-set before discarding, so only the first copy's
	// firing draws. The "may" is MayDo("shy", default true). The
	// discard routes through discardCardFromHand (discard hooks
	// fire) and only a successful discard draws the 2 cards — a
	// draw that reshuffles fires TraitShuffle nested, which the
	// Wave-7 guard policy allows (the batch runs at hookDepth 0).
	RegisterCard(&Card{ID: "shy", Name: "Shy", Cost: 0, Types: cardTypes(CardTypeTrait), TraitTurnStartHandEffect: func(owner, opponent *Player, kingdom *Kingdom, cardID string) {
		if owner == nil || kingdom == nil || owner.Hand[cardID] < 1 {
			return
		}
		if plunderTraitTurnUsed(owner, "shy") {
			return
		}
		if !owner.MayDo("shy", opponent, kingdom, true) {
			return
		}
		plunderMarkTraitTurnUsed(owner, "shy")
		if owner.discardCardFromHand(cardID, 1, opponent, kingdom) {
			owner.Draw(2)
		}
	}})

	// Tireless (module: "When you discard a Tireless card from
	// play, set it aside, and put it onto your deck at end of
	// turn."; FAQ: mandatory, and you draw your next hand before
	// putting the card onto your deck; if something else moves the
	// card when it's discarded from play (Scheme), Tireless does
	// not apply): TraitPostDrawEffect — cleanup step 5b runs
	// AFTER the draw-5, so the FAQ ordering holds by construction
	// (a CleanupEffect topdeck would have been drawn immediately,
	// contrary to the FAQ; PostDraw copies are exactly the
	// step-4 discard-from-play copies, so Scheme-moved copies are
	// excluded, matching the FAQ). Per firing: remove the most
	// recent copy of cardID from Discard and prepend it to the
	// deck top (the set-aside is instantaneous in this engine —
	// the copy is located in Discard, never in a set-aside zone).
	// Deviations (documented): with several Tireless copies the
	// firings run in discard order and each prepends, so the LAST
	// discarded ends on top — the real order of split-pile copies
	// is the player's choice; a copy drawn into the cleanup hand
	// during a mid-draw reshuffle is no longer in Discard and is
	// missed (same Reckless hole).
	RegisterCard(&Card{ID: "tireless", Name: "Tireless", Cost: 0, Types: cardTypes(CardTypeTrait), TraitPostDrawEffect: func(owner, _ *Player, _ *Kingdom, cardID string) {
		if owner == nil {
			return
		}
		if plunderRemoveFromDiscard(owner, cardID) {
			owner.Deck = append([]string{cardID}, owner.Deck...)
		}
	}})
}
