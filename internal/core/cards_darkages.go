package core

import "sort"

// Dark Ages (faithful-where-the-engine-allows approximations):
//   - Phase-3 hook plug-in: the printed on-trash triggers are now real Card
//     OnTrashEffect hooks (Fortress->hand, Rats->+1 Card, Cultist->+3 Cards,
//     Overgrown Estate->+1 Card, Feodum->3 Silvers, Catacombs->gain cheaper
//     <=$4, Hunting Grounds->Duchy else 3 Estates, Squire->gain Attack,
//     Sir Vander->Gold) and Death Cart's on-gain is a real OnGainEffect
//     (gain 2 Ruins via darkagesGainRuins' fixed rotation). They fire only
//     on the engine paths that invoke hooks: TrashCardFromHand (hand
//     trashes) and fireOnTrash for cards this file trashes from the deck
//     (Knight/Rogue/Rebuild victims), discard (Hermit) or play
//     (darkagesTrashPlayed). Direct kingdom.AddTrash / Cards-- accounting
//     in other files does not fire them — that is the engine contract.
//     Nested policy (docs/mechanics-hooks.md): while an OnTrash/OnGain
//     hook fires, hookDepth>0 suppresses nested Gain/Trash/Buy hooks'
//     callbacks (the gains/trashes still happen), so e.g. the Hovel trash
//     inside Hunting Grounds' hook and the Ruins gains inside Death
//     Cart's hook do not chain further hooks.
//   - Market Square reaction is now REAL via WatchTrashEffect (Wave 3):
//     the watcher is scanned in the Hand zone (observers.go) on the central
//     trashCardFromHand path, so ANY file trashing a card from the owner's
//     hand via TrashCardFromHand/TrashUpToNCardsInHand fires it — base
//     cards need no edits here. The hook re-checks owner==actor and that a
//     copy is still in hand, then discards that copy (Hand--, Discard++) and
//     gains a Gold. darkagesMarketSquareReaction is kept ONLY as the shared
//     core for cases WatchTrash cannot reach: (a) this file's non-hand
//     trashes that bypass trashCardFromHand (darkagesAfterRecordedTrash:
//     Knight/Rogue/Rebuild deck victims, Hermit discard-pile trash,
//     darkagesTrashPlayed play trashes; and Counterfeit's played-treasure
//     trash), and (b) hand trashes made while hookDepth>0 (nested inside
//     another hook, where fireWatchTrash is suppressed) — invoked from
//     darkagesTrashFromHand only in that case, so the normal central path
//     never double-fires (e.g. with 2 Market Squares in hand). Direct
//     kingdom.AddTrash calls in other files still bypass both, per the
//     engine contract. Wave-5B: the "may" is MayDo("market_square",
//     default true) queried on the reacting owner in
//     darkagesMarketSquareReaction, before the copy is discarded.
//   - Hermit: the Madman exchange runs in CleanupEffect (trash this from
//     play, gain Madman). Wave 3 fixed the cleanup order: CleanupEffects
//     now run with GainedThisTurn/BoughtThisTurn still intact and over a
//     live CardsInPlay remainder, so the "you bought nothing this turn"
//     check reads the real value in a Turn and a copy removed by the
//     effect does not also land in Discard. A direct Cleanup() call passes
//     a nil kingdom, so the exchange is skipped there.
//   - Urchin->Mercenary: kept as a per-attack check inside Dark Ages
//     attack PlayActions (another Attack played while an Urchin is in
//     CardsInPlay -> trash it, gain Mercenary). Wave 3 added no
//     play-observer: WatchBuyEffect fires on BUYS (PurchasePhase), not on
//     Action/Attack plays, and there is no WatchPlay hook, so attacks
//     from other expansions do not call it and will not trigger the
//     exchange. Precedence: the Urchin exchange is the owner's own
//     on-play trigger, so it fires before the AttackBlocked check below.
//   - Beggar's Attack reaction is likewise a per-attack check inside Dark
//     Ages attacks only (discard Beggar -> Silver to hand + Silver on
//     top; Wave-5B MayDo("beggar", default true) on the victim), for the
//     same reason as Urchin: no play-observer
//     exists (WatchBuy fires on buys, not Attack plays). Precedence
//     choice: AttackBlocked(opponent) (Moat in hand / Lighthouse etc. in
//     play) blocks the attack entirely FIRST — no Beggar reaction and no
//     opponent-affecting part (the owner's own clauses still happen) —
//     which differs from the real reaction window, where Beggar could
//     still be discarded.
//   - Hovel's on-gain-Victory reaction is still approximated only inside
//     Dark Ages Victory-gain effects (darkagesHovelAfterVictoryGain).
//   - Shelters do NOT replace starting Estates inside this file:
//     Player.Initialize still grants 3 Estates. setup.go's
//     InitializeVariant(k, heirloom, shelters) can now build Shelter
//     starting decks, but wiring it into game setup is the integration
//     step's job, not this file's; here Hovel / Necropolis / Overgrown
//     Estate are registered cards only.
//   - Spoils return-to-pile is STILL approximated as a normal Treasure (it
//     stays owned and is discarded at Cleanup like any played Treasure):
//     Wave 3's SetAside zone is a per-player duration zone, not a
//     return-to-supply-pile path, and the engine still has no
//     return-to-pile zone/mechanic for a played copy.
//   - Self-trashing played cards (Pillage, Death Cart trashing itself, a
//     Knight trashed by its own attack, Madman returning) decrement Cards and
//     record the trash but leave Hand to the caller: PlayAction is invoked
//     before PlayActionFromHand moves the card hand->play, so the engine
//     cannot fully remove the card from play. Direct PlayAction callers in
//     tests therefore see the card still counted in Hand. (The trash now
//     also fires the card's OnTrashEffect via fireOnTrash.)
//   - Counterfeit now uses PlayTreasureFull: with a kingdom it plays the
//     chosen Treasure twice and trashes it properly (Cards--,
//     kingdom.AddTrash, OnTrashEffect); with a nil kingdom (direct
//     PlayTreasureFromHand) it falls back to removing it from play/Cards
//     without recording the trash, and Counterfeit itself is still
//     excluded as a target.
//   - Ruins and Knights are separate auto-supply piles per card (10 each)
//     instead of shuffled mixed piles; darkagesGainRuins cycles the five
//     Ruins IDs in a fixed order. Player choices (Count, Catacombs,
//     Storeroom discards, Scavenger topdeck, Sage/Rebuild naming, Mystic's
//     guess = most common card) use the documented heuristics below.
//     Forager's forced trash is bounded to junk/low-value cards (see
//     darkagesChooseForagerTrash): if no such card is in hand it trashes
//     nothing instead of stripping a valuable card. Wave 5: a strategy
//     that explicitly ranks a Treasure first in its beneficial trash
//     priorities overrides the bound for that Treasure (payload mode);
//     the Treasure-type restriction keeps Victory cards the default
//     trash lists rank (Duchy/Province) from being trashed by default.
//   - Wave-5B choice policy (defaults preserve pre-Wave-5 behaviour):
//     Beggar/Market Square reactions and Ironmonger's
//     discard-the-revealed may are MayDo; Count (two mode choices —
//     see its PlayAction for the same-key caveat), Catacombs,
//     Graverobber and Squire are ChooseMode; Storeroom's two discard
//     amounts are ChooseAmount (same-key caveat at its PlayAction).
//     Left unmigrated, deliberately: Hermit's trash pick (mandatory if
//     Hermit is played; the choice is which card), Mystic/Rebuild
//     (and Sage) named-card guesses (naming is not a Mode and there is
//     no named-card policy API), and Procession/Band of Misfits
//     target picks (already cost/priority-driven which-card picks).

func init() {
	registerDarkAgesCards()
}

// --- helpers (all prefixed darkages to avoid collisions with other files) ---

func darkagesNonSupply(id string) bool {
	switch id {
	case "spoils", "madman", "mercenary", "hovel", "necropolis", "overgrown_estate":
		return true
	}
	return false
}

func darkagesSortedSupplyIDs(k *Kingdom) []string {
	ids := make([]string, 0, len(k.Supply))
	for id := range k.Supply {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func darkagesSortedHandIDs(p *Player) []string {
	ids := make([]string, 0, len(p.Hand))
	for id, n := range p.Hand {
		if n > 0 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func darkagesRemoveFromPlay(p *Player, id string) bool {
	for i, cid := range p.CardsInPlay {
		if cid == id {
			p.CardsInPlay = append(p.CardsInPlay[:i], p.CardsInPlay[i+1:]...)
			return true
		}
	}
	return false
}

// darkagesPickUpToFallback picks the highest-cost supply card costing up to
// maxCost (ties broken alphabetically for determinism), without consulting
// buy-priority Conditions. Used as the fallback in darkagesPickUpTo and
// directly by hooks that may receive a nil opponent (priority Conditions
// may dereference opponent; see mechanics-hooks.md nil-opponent table).
func darkagesPickUpToFallback(kingdom *Kingdom, maxCost int) string {
	best := ""
	bestCost := -1
	for _, id := range darkagesSortedSupplyIDs(kingdom) {
		pile := kingdom.Supply[id]
		if pile == nil || pile.Count <= 0 || darkagesNonSupply(id) {
			continue
		}
		card := MustCard(id)
		if card.Cost > maxCost || card.PotionCost > 0 || card.DebtCost > 0 {
			continue
		}
		if card.Cost > bestCost {
			best, bestCost = id, card.Cost
		}
	}
	return best
}

// darkagesPickUpTo picks a card to gain costing up to maxCost: the player's
// buy priority first (as in Workshop-style cards), otherwise the highest-cost
// pile available (ties broken alphabetically for determinism).
func darkagesPickUpTo(owner, opponent *Player, kingdom *Kingdom, maxCost int) string {
	if owner.Priorities != nil {
		if id := owner.chooseBuyUpToCost(opponent, kingdom, maxCost, false); id != "" && !darkagesNonSupply(id) {
			return id
		}
	}
	return darkagesPickUpToFallback(kingdom, maxCost)
}

func darkagesGainUpTo(owner, opponent *Player, kingdom *Kingdom, maxCost int) bool {
	id := darkagesPickUpTo(owner, opponent, kingdom, maxCost)
	if id == "" {
		return false
	}
	return owner.Gain(kingdom, id, 1)
}

func darkagesGainUpToTopDeck(owner, opponent *Player, kingdom *Kingdom, maxCost int) bool {
	id := darkagesPickUpTo(owner, opponent, kingdom, maxCost)
	if id == "" {
		return false
	}
	return owner.GainToTopDeck(kingdom, id, 1)
}

func darkagesGainActionExact(owner *Player, kingdom *Kingdom, exactCost int) bool {
	for _, id := range darkagesSortedSupplyIDs(kingdom) {
		pile := kingdom.Supply[id]
		if pile == nil || pile.Count <= 0 || darkagesNonSupply(id) {
			continue
		}
		card := MustCard(id)
		if card.HasType(CardTypeAction) && card.Cost == exactCost && card.PotionCost == 0 && card.DebtCost == 0 {
			return owner.Gain(kingdom, id, 1)
		}
	}
	return false
}

func darkagesGainVictoryUpTo(owner, opponent *Player, kingdom *Kingdom, maxCost int) bool {
	best := ""
	bestCost := -1
	for _, id := range darkagesSortedSupplyIDs(kingdom) {
		pile := kingdom.Supply[id]
		if pile == nil || pile.Count <= 0 || darkagesNonSupply(id) || id == "curse" {
			continue
		}
		card := MustCard(id)
		if !card.HasType(CardTypeVictory) || card.Cost > maxCost || card.PotionCost > 0 || card.DebtCost > 0 {
			continue
		}
		if card.Cost > bestCost {
			best, bestCost = id, card.Cost
		}
	}
	if best == "" {
		return false
	}
	if owner.Gain(kingdom, best, 1) {
		darkagesHovelAfterVictoryGain(owner, opponent, kingdom)
		return true
	}
	return false
}

// darkagesGainAttack is Squire's on-trash trigger: gain an Attack-card from
// the supply (cheapest first, deterministically). Mercenary is excluded as
// non-supply, as printed.
func darkagesGainAttack(owner *Player, kingdom *Kingdom) bool {
	best := ""
	bestCost := 1 << 30
	for _, id := range darkagesSortedSupplyIDs(kingdom) {
		pile := kingdom.Supply[id]
		if pile == nil || pile.Count <= 0 || darkagesNonSupply(id) {
			continue
		}
		card := MustCard(id)
		if card.HasType(CardTypeAttack) && card.Cost < bestCost {
			best, bestCost = id, card.Cost
		}
	}
	if best == "" {
		return false
	}
	return owner.Gain(kingdom, best, 1)
}

func darkagesGainRuins(owner *Player, kingdom *Kingdom, n int) int {
	ids := []string{"survivors", "ruined_village", "ruined_market", "abandoned_mine", "ruined_library"}
	gained := 0
	for gained < n {
		progress := false
		for _, id := range ids {
			if gained >= n {
				break
			}
			if owner.Gain(kingdom, id, 1) {
				gained++
				progress = true
			}
		}
		if !progress {
			break
		}
	}
	return gained
}

func darkagesGainSpoils(owner *Player, kingdom *Kingdom, n int) {
	for i := 0; i < n; i++ {
		if !owner.Gain(kingdom, "spoils", 1) {
			break
		}
	}
}

func darkagesChooseTrash(owner, opponent *Player, kingdom *Kingdom) string {
	if owner.Priorities == nil {
		return ""
	}
	return owner.chooseTrashFromHand(opponent, kingdom, true)
}

// darkagesIsLowValueTrash reports whether id is junk/low-value for the
// bounded Forager trash: curse/estate/copper, any Ruins or Shelter, or
// any card costing <=$2. Unknown IDs are not candidates (never panics).
func darkagesIsLowValueTrash(id string) bool {
	switch id {
	case "curse", "estate", "copper":
		return true
	}
	if !IsCard(id) {
		return false
	}
	card := MustCard(id)
	if card.HasType(CardTypeRuins) || card.HasType(CardTypeShelter) {
		return true
	}
	return card.Cost <= 2
}

// darkagesChooseForagerTrash is Forager's bounded trash choice. Printed
// Forager forces trashing a card from hand; the simulator instead only
// trashes when a qualifying candidate exists, preferring the priority
// choice when it qualifies and otherwise the junk-rank/cheapest
// qualifying card in hand. If no qualifying card is in hand it returns
// "", and Forager trashes nothing (documented simulator choice) rather
// than stripping a valuable card and stalling the deck.
//
// A candidate qualifies when either (a) it is junk/low-value
// (curse/estate/copper/ruins/shelter or Cost<=$2 — including when the
// player's trash priorities name such a card), or (b) Wave-5 payload
// override: the priority pick is a Treasure the strategy explicitly
// ranks first (TrashPickIsExplicit). The Treasure-type restriction on
// (b) is load-bearing: the default beneficial trash list ranks
// Duchy/Province (authored for Remodel-style effects), and those
// Victory cards must not become Forager trashes by default. Copper is
// Treasure but already qualifies under (a); Gold/Silver qualify only
// when the strategy explicitly ranks them first.
func darkagesChooseForagerTrash(owner, opponent *Player, kingdom *Kingdom) string {
	if id := darkagesChooseTrash(owner, opponent, kingdom); id != "" {
		if darkagesIsLowValueTrash(id) {
			return id
		}
		if IsCard(id) && MustCard(id).HasType(CardTypeTreasure) && owner.TrashPickIsExplicit(id, opponent, kingdom) {
			return id
		}
	}
	best := ""
	bestRank := 99
	bestCost := 1 << 30
	for _, id := range darkagesSortedHandIDs(owner) {
		if !darkagesIsLowValueTrash(id) {
			continue
		}
		card := MustCard(id)
		rank := darkagesJunkRank(id)
		if rank < bestRank || (rank == bestRank && card.Cost < bestCost) {
			best, bestRank, bestCost = id, rank, card.Cost
		}
	}
	return best
}

func darkagesJunkRank(id string) int {
	if id == "curse" {
		return 0
	}
	card := MustCard(id)
	if card.HasType(CardTypeRuins) {
		return 0
	}
	if card.HasType(CardTypeVictory) || card.HasType(CardTypeShelter) {
		return 1
	}
	return 2
}

func darkagesIsJunk(id string) bool {
	return darkagesJunkRank(id) <= 1
}

func darkagesDiscardJunkUpTo(owner *Player, n int) int {
	discarded := 0
	for discarded < n {
		found := ""
		for _, id := range darkagesSortedHandIDs(owner) {
			if darkagesIsJunk(id) {
				found = id
				break
			}
		}
		if found == "" || !owner.DiscardCardFromHand(found, 1) {
			break
		}
		discarded++
	}
	return discarded
}

// darkagesJunkCountInHand counts junk copies (darkagesIsJunk) in hand.
// Unknown IDs are skipped rather than panicking (they are not junk).
func darkagesJunkCountInHand(owner *Player) int {
	total := 0
	for id, n := range owner.Hand {
		if n > 0 && IsCard(id) && darkagesIsJunk(id) {
			total += n
		}
	}
	return total
}

// darkagesDiscardUpTo discards up to n cards from hand, junk-first
// (darkagesDiscardJunkUpTo) and then, if n exceeds the junk count, the
// remaining picks via chooseDiscardCard (beneficial discard priorities
// with their existing fallbacks). It returns the number actually
// discarded. With n == junk count it is exactly darkagesDiscardJunkUpTo
// (the pre-Wave-5 Storeroom/Count discard behaviour); the chooseDiscard
// phase only runs for policy-chosen amounts above the junk count.
// chooseDiscardCard requires non-nil Priorities, so a nil-Priorities
// player falls back to the first sorted hand card instead.
func darkagesDiscardUpTo(owner, opponent *Player, kingdom *Kingdom, n int) int {
	discarded := darkagesDiscardJunkUpTo(owner, n)
	for discarded < n && totalInHand(owner) > 0 {
		id := ""
		if owner.Priorities != nil {
			id = chooseDiscardCard(owner, opponent, kingdom, true)
		} else if ids := darkagesSortedHandIDs(owner); len(ids) > 0 {
			id = ids[0]
		}
		if id == "" || !owner.DiscardCardFromHand(id, 1) {
			break
		}
		discarded++
	}
	return discarded
}

// darkagesChooseActionToTrash picks an Action in hand (excluding excludeID,
// "" for none) preferring junk actions, then cheapest, then alphabetical.
func darkagesChooseActionToTrash(owner *Player, excludeID string) string {
	best := ""
	bestRank := 99
	bestCost := 1 << 30
	for _, id := range darkagesSortedHandIDs(owner) {
		if id == excludeID {
			continue
		}
		card := MustCard(id)
		if !card.HasType(CardTypeAction) {
			continue
		}
		rank := darkagesJunkRank(id)
		if rank < bestRank || (rank == bestRank && card.Cost < bestCost) {
			best, bestRank, bestCost = id, rank, card.Cost
		}
	}
	return best
}

func darkagesChooseNonRatsTrash(owner, opponent *Player, kingdom *Kingdom) string {
	if id := darkagesChooseTrash(owner, opponent, kingdom); id != "" && id != "rats" && owner.Hand[id] > 0 {
		return id
	}
	best := ""
	bestRank := 99
	bestCost := 1 << 30
	for _, id := range darkagesSortedHandIDs(owner) {
		if id == "rats" {
			continue
		}
		card := MustCard(id)
		rank := darkagesJunkRank(id)
		if rank < bestRank || (rank == bestRank && card.Cost < bestCost) {
			best, bestRank, bestCost = id, rank, card.Cost
		}
	}
	return best
}

func darkagesChooseNonTreasureTrash(owner *Player) string {
	best := ""
	bestRank := 99
	bestCost := 1 << 30
	for _, id := range darkagesSortedHandIDs(owner) {
		card := MustCard(id)
		if card.HasType(CardTypeTreasure) {
			continue
		}
		rank := darkagesJunkRank(id)
		if rank < bestRank || (rank == bestRank && card.Cost < bestCost) {
			best, bestRank, bestCost = id, rank, card.Cost
		}
	}
	return best
}

func darkagesTrashHand(owner, opponent *Player, kingdom *Kingdom) {
	snapshot := map[string]int{}
	for id, n := range owner.Hand {
		if n > 0 {
			snapshot[id] = n
		}
	}
	ids := make([]string, 0, len(snapshot))
	for id := range snapshot {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		for i := 0; i < snapshot[id]; i++ {
			if owner.Hand[id] <= 0 {
				break
			}
			_ = darkagesTrashFromHand(owner, opponent, kingdom, id)
		}
	}
}

// darkagesTrashPlayed trashes the card currently being played. Hand is left
// for the caller (see file-top comment); Cards and the trash pile are updated
// and the card's OnTrashEffect fires (e.g. Sir Vander trashing itself when
// its Knight attack trashes a Knight), followed by the Market Square
// reaction helper (this play-zone trash bypasses the central hand path,
// so WatchTrashEffect cannot fire for it — see file-top comment).
func darkagesTrashPlayed(owner, opponent *Player, kingdom *Kingdom, id string) {
	if owner.Cards[id] > 0 {
		owner.Cards[id]--
	}
	if kingdom != nil {
		kingdom.AddTrash(id, 1)
	}
	darkagesRemoveFromPlay(owner, id)
	darkagesAfterRecordedTrash(owner, opponent, kingdom, id)
}

// darkagesTrashFromHand trashes one copy from hand via TrashCardFromHand, so
// the trashed card's real OnTrashEffect hook fires (with a nil opponent,
// per the engine's standalone-TrashCardFromHand contract; hooks here
// nil-check it) AND Market Square's real WatchTrashEffect fires on that
// central path (Hand-zone watcher, self-watch). The helper below is invoked
// ONLY when hookDepth>0 on return — i.e. this trash ran nested inside
// another hook, so fireWatchTrash was suppressed — which preserves the
// intra-hook reaction (e.g. the Hovel trash inside Hunting Grounds' hook)
// without double-firing on the normal central path.
func darkagesTrashFromHand(owner, opponent *Player, kingdom *Kingdom, id string) bool {
	if !owner.TrashCardFromHand(kingdom, id, 1) {
		return false
	}
	if kingdom != nil && kingdom.hookDepth > 0 {
		darkagesMarketSquareReaction(owner, opponent, kingdom)
	}
	return true
}

func darkagesHovelAfterVictoryGain(owner, opponent *Player, kingdom *Kingdom) {
	if owner.Hand["hovel"] > 0 {
		_ = darkagesTrashFromHand(owner, opponent, kingdom, "hovel")
	}
}

func darkagesGainDuchyOrEstates(owner, opponent *Player, kingdom *Kingdom) {
	if owner.Gain(kingdom, "duchy", 1) {
		darkagesHovelAfterVictoryGain(owner, opponent, kingdom)
		return
	}
	for i := 0; i < 3; i++ {
		if !owner.Gain(kingdom, "estate", 1) {
			break
		}
	}
	darkagesHovelAfterVictoryGain(owner, opponent, kingdom)
}

// darkagesMarketSquareReaction is the shared core of Market Square's
// reaction (see file-top comment): if the owner still has a Market Square
// in hand, discard it from hand (Hand--, Discard++) and gain a Gold.
// Wave-5B: the "may" is owner.MayDo("market_square", opponent, kingdom,
// true) — queried on the reacting owner (the watcher/decider, not the
// actor; on the WatchTrash path opponent is the actor, which the watch
// guard has already pinned to the owner) and checked before the copy is
// consumed. With no MayPriority entry the reaction is taken, as before.
// The normal hand-trash path reaches this via the card's
// WatchTrashEffect (Wave 3, Hand-zone watcher); this helper is called
// directly only for (a) non-hand trashes in this file that bypass
// trashCardFromHand (darkagesAfterRecordedTrash, Counterfeit) and
// (b) hand trashes nested inside a hook (hookDepth>0, WatchTrash
// suppressed) from darkagesTrashFromHand.
func darkagesMarketSquareReaction(owner, opponent *Player, kingdom *Kingdom) {
	if owner == nil || kingdom == nil {
		return
	}
	if owner.Hand["market_square"] > 0 && owner.MayDo("market_square", opponent, kingdom, true) && owner.DiscardCardFromHand("market_square", 1) {
		_ = owner.Gain(kingdom, "gold", 1)
	}
}

// darkagesAfterRecordedTrash must be called after a caller has already done
// the Cards-- / kingdom.AddTrash accounting for a card trashed from a zone
// TrashCardFromHand cannot reach (deck top revealed by Knight/Rogue/
// Rebuild, discard pile for Hermit, play for darkagesTrashPlayed). It
// fires the trashed card's real OnTrashEffect hook and then the Market
// Square reaction helper — WatchTrashEffect only fires on the central
// hand path, so this non-central path needs the helper to trigger the
// reaction at all. The self-hook runs first, matching the old
// darkagesOnTrash order (Fortress-to-hand before the reaction).
func darkagesAfterRecordedTrash(owner, opponent *Player, kingdom *Kingdom, trashedID string) {
	fireOnTrash(kingdom, owner, opponent, trashedID, 1)
	darkagesMarketSquareReaction(owner, opponent, kingdom)
}

// darkagesBeggarReaction approximates Beggar's reaction to an opponent's
// Attack: discard Beggar from hand to gain a Silver to hand and a Silver on
// top of the deck. Wave-5B: the "may" is victim.MayDo("beggar", attacker,
// kingdom, true) — queried on the reacting victim (attacker is passed as
// the opponent) and checked before the Beggar is consumed. With no
// MayPriority entry for "beggar" the reaction is taken, as before. Only
// Dark Ages attacks call this — there is still no play-observer (Wave-3
// WatchBuyEffect fires on buys, not on Attack plays), so other
// expansions' attacks never reach it. Precedence choice (see file-top):
// AttackBlocked(victim) blocks the attack entirely first, so a blocked
// attack grants no Beggar reaction (and no MayDo query); the victim's own
// clauses elsewhere in the attack are likewise skipped by callers.
func darkagesBeggarReaction(victim, attacker *Player, kingdom *Kingdom) {
	if victim == nil || kingdom == nil || AttackBlocked(victim) {
		return
	}
	if victim.Hand["beggar"] > 0 && victim.MayDo("beggar", attacker, kingdom, true) && victim.DiscardCardFromHand("beggar", 1) {
		_ = victim.GainToHand(kingdom, "silver", 1)
		_ = victim.GainToTopDeck(kingdom, "silver", 1)
	}
}

// darkagesUrchinMercenary approximates Urchin's "when you play another Attack
// with this in play, trash this to gain a Mercenary" using CardsInPlay. It
// is called at the start of each Dark Ages attack PlayAction (including the
// Knight attacks via darkagesKnightAttack); attacks from other expansions
// do not call it and will not trigger the exchange (Wave 3 added no
// play-observer — WatchBuyEffect fires on buys, not Attack plays). It
// fires before any
// AttackBlocked check: it is the owner's own on-play trigger, independent
// of whether the opponent is affected by the attack.
func darkagesUrchinMercenary(owner, opponent *Player, kingdom *Kingdom) {
	if kingdom == nil || countInPlay(owner, "urchin") <= 0 {
		return
	}
	darkagesRemoveFromPlay(owner, "urchin")
	if owner.Cards["urchin"] > 0 {
		owner.Cards["urchin"]--
	}
	kingdom.AddTrash("urchin", 1)
	darkagesAfterRecordedTrash(owner, opponent, kingdom, "urchin")
	_ = owner.Gain(kingdom, "mercenary", 1)
}

// darkagesKnightAttack is the shared Knight attack: each other player reveals
// the top 2 cards of their deck, trashes one costing $3-$6 (the victim
// chooses; approximated as preferring a Knight, otherwise the highest cost),
// and discards the rest. If a Knight is trashed this way, trash this Knight.
func darkagesKnightAttack(owner, opponent *Player, kingdom *Kingdom, knightID string) {
	darkagesUrchinMercenary(owner, opponent, kingdom)
	darkagesBeggarReaction(opponent, owner, kingdom)
	if AttackBlocked(opponent) {
		return
	}
	revealed := revealTopNCards(opponent, 2)
	trashIdx := -1
	trashedKnight := false
	for i, id := range revealed {
		card := MustCard(id)
		if card.Cost >= 3 && card.Cost <= 6 && card.HasType(CardTypeKnight) {
			trashIdx, trashedKnight = i, true
			break
		}
	}
	if trashIdx < 0 {
		bestCost := -1
		for i, id := range revealed {
			card := MustCard(id)
			if card.Cost >= 3 && card.Cost <= 6 && card.Cost > bestCost {
				bestCost, trashIdx = card.Cost, i
			}
		}
	}
	for i, id := range revealed {
		if i == trashIdx {
			kingdom.AddTrash(id, 1)
			opponent.Cards[id]--
		} else {
			opponent.Discard = append(opponent.Discard, id)
		}
	}
	if trashIdx >= 0 {
		// Victim card was trashed from the deck, so TrashCardFromHand
		// cannot be used; fire its real OnTrashEffect (and Market Square
		// reaction helper) after the accounting above. A trashed Knight
		// also trashes this Knight, whose own OnTrashEffect (Sir
		// Vander's Gold) fires via darkagesTrashPlayed.
		darkagesAfterRecordedTrash(opponent, owner, kingdom, revealed[trashIdx])
		if trashedKnight {
			darkagesTrashPlayed(owner, opponent, kingdom, knightID)
		}
	}
}

// darkagesHermitTrash implements Hermit's first step: look through the
// discard pile and trash a non-Treasure from there or from hand (heuristic:
// junk first, then cheapest). Wave-5B: deliberately NOT migrated — the
// trash is mandatory if Hermit is played (printed "trash a card"), so
// there is no may/mode/amount decision; the only choice is which card,
// which stays on the existing junk/priority-style pick below.
func darkagesHermitTrash(owner, opponent *Player, kingdom *Kingdom) bool {
	bestIdx := -1
	bestRank := 99
	bestCost := 1 << 30
	bestID := ""
	for i, id := range owner.Discard {
		card := MustCard(id)
		if card.HasType(CardTypeTreasure) {
			continue
		}
		rank := darkagesJunkRank(id)
		if rank < bestRank || (rank == bestRank && card.Cost < bestCost) {
			bestIdx, bestRank, bestCost, bestID = i, rank, card.Cost, id
		}
	}
	if bestIdx >= 0 {
		owner.Discard = append(owner.Discard[:bestIdx], owner.Discard[bestIdx+1:]...)
		owner.Cards[bestID]--
		kingdom.AddTrash(bestID, 1)
		// Trashed from the discard pile: fire its OnTrashEffect hook
		// (plus Market Square reaction helper) after the accounting.
		darkagesAfterRecordedTrash(owner, opponent, kingdom, bestID)
		return true
	}
	if id := darkagesChooseNonTreasureTrash(owner); id != "" {
		return darkagesTrashFromHand(owner, opponent, kingdom, id)
	}
	return false
}

// darkagesTrashPilePick picks a card in the trash costing $3-$6 (highest cost,
// alphabetical tie-break) for Graverobber / Rogue. Returns "" if none.
func darkagesTrashPilePick(kingdom *Kingdom) string {
	best := ""
	bestCost := -1
	ids := make([]string, 0, len(kingdom.Trash))
	for id := range kingdom.Trash {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if kingdom.Trash[id] <= 0 {
			continue
		}
		card := MustCard(id)
		if card.Cost >= 3 && card.Cost <= 6 && card.Cost > bestCost {
			best, bestCost = id, card.Cost
		}
	}
	return best
}

func registerDarkAgesCards() {
	// $1
	RegisterCard(&Card{ID: "poor_house", Name: "Poor House", Cost: 1, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		treasures := 0
		for id, n := range owner.Hand {
			if n > 0 && MustCard(id).HasType(CardTypeTreasure) {
				treasures += n
			}
		}
		if bonus := 4 - treasures; bonus > 0 {
			owner.Coins += bonus
		}
	}})
	// $2
	RegisterCard(&Card{ID: "beggar", Name: "Beggar", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		for i := 0; i < 3; i++ {
			if !owner.GainToHand(kingdom, "copper", 1) {
				break
			}
		}
	}})
	RegisterCard(&Card{ID: "squire", Name: "Squire", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed: +$1, choose +2 Actions / +2 Buys / gain a Silver.
		// Wave-5B: ChooseMode("squire", ...) with modes "actions" /
		// "buys" / "silver"; the default is the old heuristic (Actions
		// if none, else Buys if none, else Silver). An unknown mode
		// string falls back to that heuristic chain.
		owner.Coins += 1
		defaultMode := "silver"
		if owner.Actions == 0 {
			defaultMode = "actions"
		} else if owner.Buys == 0 {
			defaultMode = "buys"
		}
		switch owner.ChooseMode("squire", opponent, kingdom, defaultMode) {
		case "actions":
			owner.Actions += 2
		case "buys":
			owner.Buys += 2
		case "silver":
			_ = owner.Gain(kingdom, "silver", 1)
		default:
			if owner.Actions == 0 {
				owner.Actions += 2
			} else if owner.Buys == 0 {
				owner.Buys += 2
			} else {
				_ = owner.Gain(kingdom, "silver", 1)
			}
		}
	}, OnTrashEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed: when you trash this, gain an Attack card.
		if kingdom == nil {
			return
		}
		_ = darkagesGainAttack(owner, kingdom)
	}})
	RegisterCard(&Card{ID: "vagrant", Name: "Vagrant", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		id, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		card := MustCard(id)
		if id == "curse" || card.HasType(CardTypeVictory) || card.HasType(CardTypeRuins) || card.HasType(CardTypeShelter) {
			owner.Hand[id]++
		} else {
			owner.Deck = append([]string{id}, owner.Deck...)
		}
	}})
	// $3
	RegisterCard(&Card{ID: "forager", Name: "Forager", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		owner.Buys += 1
		// Printed text forces trashing a card from hand; simulator choice
		// is bounded (see darkagesChooseForagerTrash): only junk/low-value
		// (curse/estate/copper/ruins/shelter or Cost<=$2, incl. via trash
		// priorities matching those) is trashed, otherwise nothing —
		// except a Treasure the strategy explicitly ranks first in its
		// beneficial trash priorities (Wave-5 payload override).
		if id := darkagesChooseForagerTrash(owner, opponent, kingdom); id != "" {
			_ = darkagesTrashFromHand(owner, opponent, kingdom, id)
		}
		distinct := 0
		for id, n := range kingdom.Trash {
			if n > 0 && MustCard(id).HasType(CardTypeTreasure) {
				distinct++
			}
		}
		owner.Coins += distinct
	}})
	RegisterCard(&Card{ID: "hermit", Name: "Hermit", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		_ = darkagesHermitTrash(owner, opponent, kingdom)
		_ = darkagesGainUpTo(owner, opponent, kingdom, 3)
		// The Madman exchange is NOT done here: it runs in CleanupEffect
		// below (Wave-3 cleanup order leaves BoughtThisTurn intact during
		// CleanupEffects, so the printed check works in a real Turn).
	}, CleanupEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner == nil || kingdom == nil {
			return
		}
		// Printed condition: you bought nothing this turn. Wave-3 cleanup
		// resets BoughtThisTurn only AFTER CleanupEffects, so this reads
		// the real bought list in a Turn (and on a direct hook call).
		if len(owner.BoughtThisTurn) > 0 {
			return
		}
		// Trash this copy from play and gain a Madman. Removing it from
		// the live CardsInPlay means cleanup's discard step (built from
		// the live remainder) does not also discard this copy.
		darkagesRemoveFromPlay(owner, "hermit")
		if owner.Cards["hermit"] > 0 {
			owner.Cards["hermit"]--
		}
		kingdom.AddTrash("hermit", 1)
		_ = owner.Gain(kingdom, "madman", 1)
	}})
	RegisterCard(&Card{ID: "market_square", Name: "Market Square", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeReaction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Buys += 1
	}, WatchTrashEffect: func(owner, other *Player, kingdom *Kingdom, trashedID string) {
		// Printed reaction: when one of YOUR cards is trashed, you may
		// reveal and discard this from your hand; if you do, gain a Gold.
		// Wave-3 watchers scan the Hand zone on the central
		// trashCardFromHand path, so this fires for hand trashes by any
		// file (standalone TrashCardFromHand included, other==owner).
		// Guard: only the owner's own trashes react (other==owner), and
		// only if a copy is still in hand at firing time (the trashed
		// card's Hand-- already happened; a Market Square merely in
		// play/another zone queued by the snapshot does not discard).
		// Wave-5B "may": MayDo("market_square", default true) inside
		// darkagesMarketSquareReaction. Gains made here land normally; their
		// nested hooks are suppressed while this watcher fires.
		if owner == nil || other == nil || other != owner || kingdom == nil {
			return
		}
		darkagesMarketSquareReaction(owner, other, kingdom)
	}})
	RegisterCard(&Card{ID: "sage", Name: "Sage", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		rest := []string{}
		for {
			id, ok := owner.RemoveTopDeck()
			if !ok {
				break
			}
			if MustCard(id).Cost >= 3 {
				owner.Hand[id]++
				break
			}
			rest = append(rest, id)
		}
		owner.Discard = append(owner.Discard, rest...)
	}})
	RegisterCard(&Card{ID: "storeroom", Name: "Storeroom", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed sequence: +1 Buy; discard any number, draw that many;
		// then discard any number for +$1 each. Wave-5B: both discard
		// counts are ChooseAmount("storeroom", max=handSize,
		// default=junk count in hand at that round), computed before
		// that round's discard (junk = Curse/Victory/Ruins/Shelter via
		// darkagesIsJunk, the old heuristic). With no AmountPriority
		// entry each round discards exactly its junk count, as before.
		// SAME-KEY CAVEAT: Mode/Amount entries key only by card ID, so
		// one AmountPriority entry for "storeroom" supplies the SAME
		// amount to both ChooseAmount calls in a single play (each
		// clamped to that round's hand size); a strategy cannot set
		// different discard-for-draw and discard-for-coins counts in
		// one play unless a Condition flips between the two queries
		// (the drawn cards are already in hand by the second query).
		// Discards are junk-first (darkagesDiscardUpTo); amounts above
		// the junk count additionally discard via chooseDiscardCard.
		owner.Buys += 1
		amount := owner.ChooseAmount("storeroom", opponent, kingdom, totalInHand(owner), darkagesJunkCountInHand(owner))
		owner.Draw(darkagesDiscardUpTo(owner, opponent, kingdom, amount))
		amount = owner.ChooseAmount("storeroom", opponent, kingdom, totalInHand(owner), darkagesJunkCountInHand(owner))
		owner.Coins += darkagesDiscardUpTo(owner, opponent, kingdom, amount)
	}})
	RegisterCard(&Card{ID: "urchin", Name: "Urchin", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		darkagesUrchinMercenary(owner, opponent, kingdom)
		darkagesBeggarReaction(opponent, owner, kingdom)
		owner.Draw(1)
		owner.Actions += 1
		if !AttackBlocked(opponent) {
			discardDownTo(opponent, owner, kingdom, 4)
		}
	}})
	// $4
	RegisterCard(&Card{ID: "armory", Name: "Armory", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		_ = darkagesGainUpToTopDeck(owner, opponent, kingdom, 4)
	}})
	RegisterCard(&Card{ID: "death_cart", Name: "Death Cart", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeLooter), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed: you may trash this or an Action from hand for +$5.
		// Heuristic: trash another Action if one is available.
		trashed := false
		if id := darkagesChooseActionToTrash(owner, "death_cart"); id != "" {
			trashed = darkagesTrashFromHand(owner, opponent, kingdom, id)
		}
		if !trashed && owner.Cards["death_cart"] > 0 {
			darkagesTrashPlayed(owner, opponent, kingdom, "death_cart")
			trashed = true
		}
		if trashed {
			owner.Coins += 5
		}
		// The on-gain "gain 2 Ruins" is the OnGainEffect hook below.
	}, OnGainEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed: when you gain this, gain 2 Ruins. Gains made here fire
		// normally but their hooks are suppressed while this hook runs
		// (hookDepth policy); Ruins have no OnGain hooks anyway.
		if kingdom == nil {
			return
		}
		darkagesGainRuins(owner, kingdom, 2)
	}})
	RegisterCard(&Card{ID: "feodum", Name: "Feodum", Cost: 4, Types: cardTypes(CardTypeVictory), Points: func(owner *Player) int {
		return owner.Cards["silver"] / 3
	}, OnTrashEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed: when you trash this, gain 3 Silvers.
		if kingdom == nil {
			return
		}
		for i := 0; i < 3; i++ {
			if !owner.Gain(kingdom, "silver", 1) {
				break
			}
		}
	}})
	RegisterCard(&Card{ID: "fortress", Name: "Fortress", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
	}, OnTrashEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed: when you trash this, move it to your hand. The trash
		// path has already done Cards--/Hand-- and kingdom.AddTrash, so
		// take it back out of the trash pile and restore both counts.
		if kingdom == nil {
			return
		}
		if kingdom.RemoveFromTrash("fortress", 1) {
			owner.Cards["fortress"]++
			owner.Hand["fortress"]++
		}
	}})
	RegisterCard(&Card{ID: "ironmonger", Name: "Ironmonger", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		id, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		card := MustCard(id)
		if card.HasType(CardTypeAction) {
			owner.Actions += 1
		}
		if card.HasType(CardTypeTreasure) {
			owner.Coins += 1
		}
		if card.HasType(CardTypeVictory) {
			owner.Draw(1)
		}
		// Wave-5B "you may discard it": MayDo("ironmonger", ...) with
		// the old heuristic as defaultAllow — discard Curse/Victory/
		// Ruins/Shelter revealed cards, otherwise put it back on top.
		// The type bonuses above have already been applied, as before.
		if owner.MayDo("ironmonger", opponent, kingdom, id == "curse" || card.HasType(CardTypeVictory) || card.HasType(CardTypeRuins) || card.HasType(CardTypeShelter)) {
			owner.Discard = append(owner.Discard, id)
		} else {
			owner.Deck = append([]string{id}, owner.Deck...)
		}
	}})
	RegisterCard(&Card{ID: "marauder", Name: "Marauder", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeLooter), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		darkagesUrchinMercenary(owner, opponent, kingdom)
		darkagesBeggarReaction(opponent, owner, kingdom)
		darkagesGainSpoils(owner, kingdom, 1)
		if !AttackBlocked(opponent) {
			darkagesGainRuins(opponent, kingdom, 1)
		}
	}})
	RegisterCard(&Card{ID: "procession", Name: "Procession", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Wave-5B: deliberately NOT migrated — the target pick below is
		// a which-card decision already driven by cost (most expensive
		// eligible Action in hand), not a mode/amount/may choice.
		best := ""
		bestCost := -1
		for _, id := range darkagesSortedHandIDs(owner) {
			if id == "procession" {
				continue
			}
			card := MustCard(id)
			if !card.HasType(CardTypeAction) || card.HasType(CardTypeDuration) {
				continue
			}
			if card.Cost > bestCost {
				best, bestCost = id, card.Cost
			}
		}
		if best == "" {
			return
		}
		// Play it twice while it remains in hand (approximation), then
		// trash it, then gain an Action costing exactly $1 more.
		if MustCard(best).PlayAction != nil {
			MustCard(best).PlayAction(owner, opponent, kingdom)
			MustCard(best).PlayAction(owner, opponent, kingdom)
		}
		_ = darkagesTrashFromHand(owner, opponent, kingdom, best)
		_ = darkagesGainActionExact(owner, kingdom, bestCost+1)
	}})
	RegisterCard(&Card{ID: "rats", Name: "Rats", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		_ = owner.Gain(kingdom, "rats", 1)
		if id := darkagesChooseNonRatsTrash(owner, opponent, kingdom); id != "" {
			_ = darkagesTrashFromHand(owner, opponent, kingdom, id)
		}
	}, OnTrashEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed: when you trash this, +1 Card. Gain a copied Rats is
		// part of the PlayAction text, not this trigger.
		owner.Draw(1)
	}})
	RegisterCard(&Card{ID: "scavenger", Name: "Scavenger", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
		if len(owner.Deck) > 0 {
			owner.Discard = append(owner.Discard, owner.Deck...)
			owner.Deck = nil
		}
		// Put a card from discard on top: heuristic most valuable (highest
		// cost, latest copy) card in the discard pile.
		bestIdx := -1
		bestCost := -1
		for i, id := range owner.Discard {
			if c := MustCard(id).Cost; c >= bestCost {
				bestCost, bestIdx = c, i
			}
		}
		if bestIdx >= 0 {
			_ = topDeckFromDiscard(owner, owner.Discard[bestIdx])
		}
	}})
	RegisterCard(&Card{ID: "wandering_minstrel", Name: "Wandering Minstrel", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		revealed := revealTopNCards(owner, 3)
		actions := []string{}
		for _, id := range revealed {
			if MustCard(id).HasType(CardTypeAction) {
				actions = append(actions, id)
			} else {
				owner.Discard = append(owner.Discard, id)
			}
		}
		for i := len(actions) - 1; i >= 0; i-- {
			owner.Deck = append([]string{actions[i]}, owner.Deck...)
		}
	}})
	// $5
	RegisterCard(&Card{ID: "band_of_misfits", Name: "Band of Misfits", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Wave-5B: deliberately NOT migrated — as with Procession, the
		// copied-card pick is a cost-driven which-card decision (most
		// expensive cheaper Action in hand), not a mode choice.
		// Printed (Command type has no shared constant here): play a
		// non-Command Action from the Supply costing less, leaving it
		// there. Approximation: play the most expensive cheaper Action
		// in hand as a copy (the hand card is not consumed); if none,
		// fall back to +1 Card +1 Action.
		best := ""
		bestCost := -1
		for _, id := range darkagesSortedHandIDs(owner) {
			if id == "band_of_misfits" {
				continue
			}
			card := MustCard(id)
			if card.HasType(CardTypeAction) && card.Cost < 5 && card.Cost > bestCost {
				best, bestCost = id, card.Cost
			}
		}
		if best != "" && MustCard(best).PlayAction != nil {
			MustCard(best).PlayAction(owner, opponent, kingdom)
		} else {
			owner.Draw(1)
			owner.Actions += 1
		}
	}})
	RegisterCard(&Card{ID: "bandit_camp", Name: "Bandit Camp", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		darkagesGainSpoils(owner, kingdom, 1)
	}})
	RegisterCard(&Card{ID: "catacombs", Name: "Catacombs", Cost: 5, Types: cardTypes(CardTypeAction), OnTrashEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed: when you trash this, gain a card costing less than it
		// (<$5, i.e. up to $4). With a nil opponent (standalone
		// TrashCardFromHand) skip buy-priority Conditions, which may
		// dereference opponent, and take the highest-cost fallback.
		if kingdom == nil {
			return
		}
		if opponent != nil {
			_ = darkagesGainUpTo(owner, opponent, kingdom, 4)
			return
		}
		if id := darkagesPickUpToFallback(kingdom, 4); id != "" {
			_ = owner.Gain(kingdom, id, 1)
		}
	}, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		revealed := revealTopNCards(owner, 3)
		bad := false
		for _, id := range revealed {
			card := MustCard(id)
			if id == "curse" || (card.HasType(CardTypeVictory) && card.Cost <= 2) {
				bad = true
				break
			}
		}
		// Wave-5B: ChooseMode("catacombs", ...) with modes "hand"
		// (put all revealed into hand) / "discard_draw" (discard the
		// revealed cards and draw 3). The default is the old heuristic:
		// discard-and-draw if a weak card (Curse or Victory costing
		// <=$2) was revealed, otherwise into hand. Unknown mode strings
		// fall back to that heuristic.
		defaultMode := "hand"
		if bad {
			defaultMode = "discard_draw"
		}
		switch owner.ChooseMode("catacombs", opponent, kingdom, defaultMode) {
		case "hand":
			for _, id := range revealed {
				owner.Hand[id]++
			}
		case "discard_draw":
			owner.Discard = append(owner.Discard, revealed...)
			owner.Draw(3)
		default:
			if bad {
				owner.Discard = append(owner.Discard, revealed...)
				owner.Draw(3)
			} else {
				for _, id := range revealed {
					owner.Hand[id]++
				}
			}
		}
	}})
	RegisterCard(&Card{ID: "count", Name: "Count", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Wave-5B: Count makes TWO sequential mode choices, both via
		// ChooseMode("count", ...) (first-choice vocabulary "discard2" /
		// "topdeck" / "copper"; second-choice vocabulary "trash_hand" /
		// "duchy" / "coins"). SAME-KEY CAVEAT: ModePriority entries key
		// only by card ID and the first true entry wins, so a single
		// strategy entry returns the same Mode string from BOTH calls.
		// The vocabularies are disjoint, so that string is recognised
		// by (at most) one switch and the other switch's default case
		// falls back to its pre-Wave-5 heuristic chain: a single entry
		// can therefore drive only one of the two choices (the other
		// stays heuristic that play), and one play cannot be given two
		// independently chosen modes — unless a Condition flips between
		// the two queries on the state left by the first choice. Unknown
		// mode strings (from the other choice's vocabulary, or garbage)
		// likewise fall back to the heuristic chain. With no entry both
		// defaults below reproduce the old heuristic exactly.
		//
		// First choice default (computed before any discard, from the
		// state the old code tested by discarding): 2+ junk cards in
		// hand -> "discard2"; else a non-empty hand -> "topdeck"; else
		// "copper". The "topdeck" case retains the old junk==1 peel
		// (discard the single junk card, then topdeck one — the old
		// discarded==1 cascade) so the default is bit-identical; an
		// explicit "topdeck" entry in exactly that state returns the
		// same string as the default and is indistinguishable via
		// ChooseMode, so it gets the peel too. "discard2" discards
		// junk-first via darkagesDiscardUpTo, which is exactly the old
		// discard-2-junk when junk>=2.
		junkCount := darkagesJunkCountInHand(owner)
		defaultFirst := "copper"
		if junkCount >= 2 {
			defaultFirst = "discard2"
		} else if totalInHand(owner) > 0 {
			defaultFirst = "topdeck"
		}
		switch owner.ChooseMode("count", opponent, kingdom, defaultFirst) {
		case "discard2":
			_ = darkagesDiscardUpTo(owner, opponent, kingdom, 2)
		case "topdeck":
			if junkCount == 1 {
				_ = darkagesDiscardJunkUpTo(owner, 1)
			}
			if id := chooseDiscardCard(owner, opponent, kingdom, true); id != "" {
				_ = owner.TopDeckFromHand(id, 1)
			} else {
				_ = owner.Gain(kingdom, "copper", 1)
			}
		case "copper":
			_ = owner.Gain(kingdom, "copper", 1)
		default:
			// Legacy first-choice cascade (other vocabulary / unknown).
			if discarded := darkagesDiscardJunkUpTo(owner, 2); discarded == 0 {
				if totalInHand(owner) > 0 {
					if id := chooseDiscardCard(owner, opponent, kingdom, true); id != "" {
						_ = owner.TopDeckFromHand(id, 1)
					}
				} else {
					_ = owner.Gain(kingdom, "copper", 1)
				}
			} else if discarded == 1 {
				if id := chooseDiscardCard(owner, opponent, kingdom, true); id != "" {
					_ = owner.TopDeckFromHand(id, 1)
				} else {
					_ = owner.Gain(kingdom, "copper", 1)
				}
			}
		}
		// Second choice default (computed after the first choice, as
		// the old code evaluated it then): hand >=5 cards ->
		// "trash_hand"; else a Province owned -> "duchy" (falling back
		// to +$3 if the Duchy gain fails, as before); else "coins".
		defaultSecond := "coins"
		if totalInHand(owner) >= 5 {
			defaultSecond = "trash_hand"
		} else if owner.Cards["province"] > 0 {
			defaultSecond = "duchy"
		}
		switch owner.ChooseMode("count", opponent, kingdom, defaultSecond) {
		case "trash_hand":
			darkagesTrashHand(owner, opponent, kingdom)
		case "duchy":
			if !owner.Gain(kingdom, "duchy", 1) {
				owner.Coins += 3
			} else {
				darkagesHovelAfterVictoryGain(owner, opponent, kingdom)
			}
		case "coins":
			owner.Coins += 3
		default:
			// Legacy second-choice chain (other vocabulary / unknown).
			if totalInHand(owner) >= 5 {
				darkagesTrashHand(owner, opponent, kingdom)
			} else if owner.Cards["province"] > 0 {
				if !owner.Gain(kingdom, "duchy", 1) {
					owner.Coins += 3
				} else {
					darkagesHovelAfterVictoryGain(owner, opponent, kingdom)
				}
			} else {
				owner.Coins += 3
			}
		}
	}})
	RegisterCard(&Card{ID: "counterfeit", Name: "Counterfeit", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 1, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		// Printed: +$1 +1 Buy; you may play a non-Duration Treasure from
		// hand twice; trash it. Phase-3: PlayTreasureFull gives the
		// kingdom, so with one available the twice-played treasure is
		// trashed properly (Cards--, kingdom.AddTrash, its OnTrashEffect
		// via fireOnTrash, plus the Market Square reaction helper — this
		// played-treasure trash bypasses trashCardFromHand, so
		// WatchTrashEffect cannot fire for it). With a
		// nil kingdom (direct PlayTreasureFromHand calls) it falls back
		// to the old behaviour: removed from play/Cards without a trash
		// record. Counterfeit itself is still excluded as the target.
		for q := 0; q < quantity; q++ {
			owner.Coins += 1
			owner.Buys += 1
			best := ""
			bestCoin := -1
			bestCost := -1
			for id, n := range owner.Hand {
				if n <= 0 || id == "counterfeit" {
					continue
				}
				card := MustCard(id)
				if !card.HasType(CardTypeTreasure) || card.HasType(CardTypeDuration) {
					continue
				}
				if card.Coin > bestCoin || (card.Coin == bestCoin && card.Cost > bestCost) {
					best, bestCoin, bestCost = id, card.Coin, card.Cost
				}
			}
			if best == "" {
				continue
			}
			// First play: moves hand->play and invokes its treasure
			// effect once (Full with real opponent/kingdom when given,
			// else legacy). Second play: invoke the effect once more
			// without moving zones again (printed "play it twice").
			if owner.playTreasureFromHand(best, 1, opponent, kingdom) {
				target := MustCard(best)
				if target.PlayTreasureFull != nil {
					target.PlayTreasureFull(owner, opponent, kingdom, 1)
				} else if target.PlayTreasure != nil {
					target.PlayTreasure(owner, 1)
				}
				darkagesRemoveFromPlay(owner, best)
				if owner.Cards[best] > 0 {
					owner.Cards[best]--
				}
				if kingdom != nil {
					kingdom.AddTrash(best, 1)
					fireOnTrash(kingdom, owner, opponent, best, 1)
					darkagesMarketSquareReaction(owner, opponent, kingdom)
				}
			}
		}
	}})
	RegisterCard(&Card{ID: "cultist", Name: "Cultist", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeLooter), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		darkagesUrchinMercenary(owner, opponent, kingdom)
		darkagesBeggarReaction(opponent, owner, kingdom)
		owner.Draw(2)
		if !AttackBlocked(opponent) {
			darkagesGainRuins(opponent, kingdom, 1)
		}
		for owner.Hand["cultist"] > 0 {
			owner.Hand["cultist"]--
			owner.CardsInPlay = append(owner.CardsInPlay, "cultist")
			MustCard("cultist").PlayAction(owner, opponent, kingdom)
		}
	}, OnTrashEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed: when you trash this, +3 Cards.
		owner.Draw(3)
	}})
	RegisterCard(&Card{ID: "graverobber", Name: "Graverobber", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Wave-5B: ChooseMode("graverobber", ...) with modes
		// "gain_trash" (gain a $3-$6 card from the trash onto the deck)
		// / "trash_gain" (trash an Action and gain up to $3 more than
		// its cost). The default is the old preference: "gain_trash"
		// if such a trash pick exists, otherwise "trash_gain". The
		// trash pick is computed once, before the query, exactly as
		// the old code computed it first. Unknown modes fall back to
		// the old preference chain. Note the kingdom is dereferenced
		// by the pick, as before (Graverobber requires a kingdom).
		trashPick := darkagesTrashPilePick(kingdom)
		defaultMode := "trash_gain"
		if trashPick != "" {
			defaultMode = "gain_trash"
		}
		switch owner.ChooseMode("graverobber", opponent, kingdom, defaultMode) {
		case "gain_trash":
			if trashPick != "" && kingdom.RemoveFromTrash(trashPick, 1) {
				owner.Cards[trashPick]++
				owner.Deck = append([]string{trashPick}, owner.Deck...)
				if MustCard(trashPick).HasType(CardTypeVictory) {
					darkagesHovelAfterVictoryGain(owner, opponent, kingdom)
				}
			}
		case "trash_gain":
			if id := darkagesChooseActionToTrash(owner, "graverobber"); id != "" {
				if darkagesTrashFromHand(owner, opponent, kingdom, id) {
					_ = darkagesGainUpTo(owner, opponent, kingdom, MustCard(id).Cost+3)
				}
			}
		default:
			if trashPick != "" {
				if kingdom.RemoveFromTrash(trashPick, 1) {
					owner.Cards[trashPick]++
					owner.Deck = append([]string{trashPick}, owner.Deck...)
					if MustCard(trashPick).HasType(CardTypeVictory) {
						darkagesHovelAfterVictoryGain(owner, opponent, kingdom)
					}
				}
				return
			}
			if id := darkagesChooseActionToTrash(owner, "graverobber"); id != "" {
				if darkagesTrashFromHand(owner, opponent, kingdom, id) {
					_ = darkagesGainUpTo(owner, opponent, kingdom, MustCard(id).Cost+3)
				}
			}
		}
	}})
	RegisterCard(&Card{ID: "junk_dealer", Name: "Junk Dealer", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Coins += 1
		if id := darkagesChooseTrash(owner, opponent, kingdom); id != "" {
			_ = darkagesTrashFromHand(owner, opponent, kingdom, id)
		}
	}})
	RegisterCard(&Card{ID: "mystic", Name: "Mystic", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		// Wave-5B: deliberately NOT migrated — the guess is a named-card
		// choice (mostCommonCard heuristic), and naming is not a Mode;
		// there is no named-card policy API to route it through.
		owner.Actions += 1
		owner.Coins += 2
		guess := mostCommonCard(owner)
		id, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		if id == guess {
			owner.Hand[id]++
		} else {
			owner.Deck = append([]string{id}, owner.Deck...)
		}
	}})
	RegisterCard(&Card{ID: "pillage", Name: "Pillage", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		darkagesUrchinMercenary(owner, opponent, kingdom)
		darkagesBeggarReaction(opponent, owner, kingdom)
		trashed := false
		if owner.Cards["pillage"] > 0 {
			darkagesTrashPlayed(owner, opponent, kingdom, "pillage")
			trashed = true
		}
		if !trashed {
			return
		}
		darkagesGainSpoils(owner, kingdom, 2)
		if !AttackBlocked(opponent) && totalInHand(opponent) >= 5 {
			if id := chooseDiscardCard(opponent, owner, kingdom, false); id != "" {
				_ = opponent.DiscardCardFromHand(id, 1)
			}
		}
	}})
	RegisterCard(&Card{ID: "rebuild", Name: "Rebuild", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		// Wave-5B: deliberately NOT migrated — like Mystic, the named
		// card is a named-card guess (here the fixed "estate" heuristic
		// below), not a Mode, and no named-card policy API exists.
		owner.Actions += 1
		named := "estate" // heuristic name: skip Estates while digging
		rest := []string{}
		found := ""
		for {
			id, ok := owner.RemoveTopDeck()
			if !ok {
				break
			}
			if MustCard(id).HasType(CardTypeVictory) && id != named {
				found = id
				break
			}
			rest = append(rest, id)
		}
		owner.Discard = append(owner.Discard, rest...)
		if found == "" {
			return
		}
		kingdom.AddTrash(found, 1)
		owner.Cards[found]--
		// Trashed from the deck: fire its OnTrashEffect hook (plus
		// Market Square reaction helper) after the accounting above.
		darkagesAfterRecordedTrash(owner, opponent, kingdom, found)
		_ = darkagesGainVictoryUpTo(owner, opponent, kingdom, MustCard(found).Cost+3)
	}})
	RegisterCard(&Card{ID: "rogue", Name: "Rogue", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		darkagesUrchinMercenary(owner, opponent, kingdom)
		darkagesBeggarReaction(opponent, owner, kingdom)
		// Gaining from the trash is the owner's own clause and is not
		// blocked; only the reveal-and-trash attack part below is.
		if id := darkagesTrashPilePick(kingdom); id != "" {
			if kingdom.RemoveFromTrash(id, 1) {
				owner.addToDiscard(id, 1)
				if MustCard(id).HasType(CardTypeVictory) {
					darkagesHovelAfterVictoryGain(owner, opponent, kingdom)
				}
			}
			return
		}
		if AttackBlocked(opponent) {
			return
		}
		revealed := revealTopNCards(opponent, 2)
		trashIdx := -1
		bestCost := -1
		for i, id := range revealed {
			card := MustCard(id)
			if card.Cost >= 3 && card.Cost <= 6 && card.Cost > bestCost {
				bestCost, trashIdx = card.Cost, i
			}
		}
		for i, id := range revealed {
			if i == trashIdx {
				kingdom.AddTrash(id, 1)
				opponent.Cards[id]--
			} else {
				opponent.Discard = append(opponent.Discard, id)
			}
		}
		if trashIdx >= 0 {
			// Victim card trashed from the deck: fire its OnTrashEffect
			// hook (plus Market Square reaction helper) after accounting.
			darkagesAfterRecordedTrash(opponent, owner, kingdom, revealed[trashIdx])
		}
	}})
	// $6
	RegisterCard(&Card{ID: "altar", Name: "Altar", Cost: 6, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if id := darkagesChooseTrash(owner, opponent, kingdom); id != "" {
			_ = darkagesTrashFromHand(owner, opponent, kingdom, id)
		}
		_ = darkagesGainUpTo(owner, opponent, kingdom, 5)
	}})
	RegisterCard(&Card{ID: "hunting_grounds", Name: "Hunting Grounds", Cost: 6, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(4)
	}, OnTrashEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed: when you trash this, gain a Duchy, or if that pile is
		// empty, 3 Estates. (darkagesGainDuchyOrEstates also runs the
		// Hovel approximation after the Victory gain; any hook nested
		// inside this one is suppressed by hookDepth.)
		if kingdom == nil {
			return
		}
		darkagesGainDuchyOrEstates(owner, opponent, kingdom)
	}})

	// --- Non-supply and special cards (auto-supply gives them piles) ---

	RegisterCard(&Card{ID: "spoils", Name: "Spoils", Cost: 0, Types: cardTypes(CardTypeTreasure), Coin: 3, PlayTreasure: func(owner *Player, quantity int) {
		owner.Coins += 3 * quantity
	}})
	RegisterCard(&Card{ID: "madman", Name: "Madman", Cost: 0, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Actions += 2
		if owner.Cards["madman"] <= 0 {
			return
		}
		owner.Cards["madman"]--
		if pile := kingdom.Supply["madman"]; pile != nil {
			pile.Count++
		}
		darkagesRemoveFromPlay(owner, "madman")
		draw := totalInHand(owner) - 1 // exclude Madman itself, still in hand here
		if draw > 0 {
			owner.Draw(draw)
		}
	}})
	RegisterCard(&Card{ID: "mercenary", Name: "Mercenary", Cost: 0, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		darkagesUrchinMercenary(owner, opponent, kingdom)
		darkagesBeggarReaction(opponent, owner, kingdom)
		trashed := 0
		for trashed < 2 {
			id := darkagesChooseTrash(owner, opponent, kingdom)
			if id == "" || !darkagesTrashFromHand(owner, opponent, kingdom, id) {
				break
			}
			trashed++
		}
		if trashed == 2 {
			owner.Draw(2)
			owner.Coins += 2
			if !AttackBlocked(opponent) {
				discardDownTo(opponent, owner, kingdom, 3)
			}
		}
	}})

	// Ruins ($0, Action-Ruins)
	RegisterCard(&Card{ID: "abandoned_mine", Name: "Abandoned Mine", Cost: 0, Types: cardTypes(CardTypeAction, CardTypeRuins), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 1
	}})
	RegisterCard(&Card{ID: "ruined_library", Name: "Ruined Library", Cost: 0, Types: cardTypes(CardTypeAction, CardTypeRuins), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
	}})
	RegisterCard(&Card{ID: "ruined_market", Name: "Ruined Market", Cost: 0, Types: cardTypes(CardTypeAction, CardTypeRuins), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
	}})
	RegisterCard(&Card{ID: "ruined_village", Name: "Ruined Village", Cost: 0, Types: cardTypes(CardTypeAction, CardTypeRuins), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
	}})
	RegisterCard(&Card{ID: "survivors", Name: "Survivors", Cost: 0, Types: cardTypes(CardTypeAction, CardTypeRuins), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		revealed := revealTopNCards(owner, 2)
		bad := false
		for _, id := range revealed {
			if id == "curse" || MustCard(id).HasType(CardTypeVictory) {
				bad = true
				break
			}
		}
		if bad {
			owner.Discard = append(owner.Discard, revealed...)
		} else {
			for i := len(revealed) - 1; i >= 0; i-- {
				owner.Deck = append([]string{revealed[i]}, owner.Deck...)
			}
		}
	}})

	// Shelters ($1, non-supply; starting decks are unchanged, see header)
	RegisterCard(&Card{ID: "hovel", Name: "Hovel", Cost: 1, Types: cardTypes(CardTypeReaction, CardTypeShelter), Points: func(*Player) int { return 0 }})
	RegisterCard(&Card{ID: "necropolis", Name: "Necropolis", Cost: 1, Types: cardTypes(CardTypeAction, CardTypeShelter), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 2
	}})
	RegisterCard(&Card{ID: "overgrown_estate", Name: "Overgrown Estate", Cost: 1, Types: cardTypes(CardTypeVictory, CardTypeShelter), Points: func(*Player) int { return 0 }, OnTrashEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed: when you trash this, +1 Card.
		owner.Draw(1)
	}})

	// Knights: individually registered (auto-supply makes each its own pile,
	// a simplification of the single shuffled Knights pile). All share
	// darkagesKnightAttack; Sir Vander's on-trash Gold is its OnTrashEffect
	// hook below (victim trashes fire it via fireOnTrash, and Sir Vander
	// trashing itself via darkagesTrashPlayed fires it too).
	RegisterCard(&Card{ID: "dame_anna", Name: "Dame Anna", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeKnight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		for i := 0; i < 2; i++ {
			if id := darkagesChooseTrash(owner, opponent, kingdom); id != "" {
				_ = darkagesTrashFromHand(owner, opponent, kingdom, id)
			}
		}
		darkagesKnightAttack(owner, opponent, kingdom, "dame_anna")
	}})
	RegisterCard(&Card{ID: "dame_josephine", Name: "Dame Josephine", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeVictory, CardTypeKnight), Points: func(*Player) int { return 2 }, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		darkagesKnightAttack(owner, opponent, kingdom, "dame_josephine")
	}})
	RegisterCard(&Card{ID: "dame_molly", Name: "Dame Molly", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeKnight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 2
		darkagesKnightAttack(owner, opponent, kingdom, "dame_molly")
	}})
	RegisterCard(&Card{ID: "dame_natalie", Name: "Dame Natalie", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeKnight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		_ = darkagesGainUpTo(owner, opponent, kingdom, 3)
		darkagesKnightAttack(owner, opponent, kingdom, "dame_natalie")
	}})
	RegisterCard(&Card{ID: "dame_sylvia", Name: "Dame Sylvia", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeKnight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		darkagesKnightAttack(owner, opponent, kingdom, "dame_sylvia")
	}})
	RegisterCard(&Card{ID: "sir_bailey", Name: "Sir Bailey", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeKnight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		darkagesKnightAttack(owner, opponent, kingdom, "sir_bailey")
	}})
	RegisterCard(&Card{ID: "sir_destry", Name: "Sir Destry", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeKnight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(2)
		darkagesKnightAttack(owner, opponent, kingdom, "sir_destry")
	}})
	RegisterCard(&Card{ID: "sir_martin", Name: "Sir Martin", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeKnight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 2
		darkagesKnightAttack(owner, opponent, kingdom, "sir_martin")
	}})
	RegisterCard(&Card{ID: "sir_michael", Name: "Sir Michael", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeKnight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		darkagesBeggarReaction(opponent, owner, kingdom)
		if !AttackBlocked(opponent) {
			discardDownTo(opponent, owner, kingdom, 3)
		}
		darkagesKnightAttack(owner, opponent, kingdom, "sir_michael")
	}})
	RegisterCard(&Card{ID: "sir_vander", Name: "Sir Vander", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeKnight), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		darkagesKnightAttack(owner, opponent, kingdom, "sir_vander")
	}, OnTrashEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		// Printed: when you trash this, gain a Gold.
		if kingdom == nil {
			return
		}
		_ = owner.Gain(kingdom, "gold", 1)
	}})
}
