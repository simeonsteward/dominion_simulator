package core

import (
	"math/rand"
	"sort"
)

// Dominion: Rising Sun — 25 Kingdom cards, 15 Prophecies and 10 Events.
//
// Verified against dominionstrategy.miraheze.org/wiki/Rising_Sun and the
// individual card pages (costs, types and texts below are the wiki texts,
// with icons transcribed as amounts). 25 Kingdom piles are registered:
//
//	Alley, Aristocrat, Artist, Change, Craftsman, Daimyo, Fishmonger,
//	Gold Mine, Imperial Envoy, Kitsune, Litter, Mountain Shrine, Ninja,
//	Poet, Rice, Rice Broker, River Shrine, Riverboat, Ronin, Root Cellar,
//	Rustic Village, Samurai, Snake Witch, Tanuki, Tea House.
//
// Prophecies (15): Approaching Army, Biding Time, Bureaucracy, Divine
// Wind, Enlightenment, Flourishing Trade, Good Harvest, Great Leader,
// Growth, Harsh Winter, Kind Emperor, Panic, Progress, Rapid Expansion,
// Sickness. Every Prophecy is registered with SunCost 5, the wiki
// 2-player setup count (5 Sun tokens for 2 players; 8/10/12/13 for
// 3/4/5/6 players — this simulator is 2-player, and the engine's
// AdvanceSun threshold is a single fixed number per card). Playing an
// Omen (Kitsune, Mountain Shrine, Poet, River Shrine, Rustic Village,
// Tea House — the wiki's complete Omen list) calls
// owner.AdvanceSun(opponent, kingdom, 1) first, as printed; the engine
// records activation once per kingdom in Kingdom.ActivatedProphecies
// and fires ProphecyEffect.
//
// Wave-3 ongoing wiring (per-Prophecy comments below give the exact
// fidelity): TurnStartEffect fires for activated prophecies with the
// turn player as owner (Flourishing Trade cost reduction, Kind
// Emperor's turn-start gain, Sickness, Rapid Expansion's start-of-turn
// plays); shared-landscape WatchGainEffect fires with
// owner == other == actor, so every WatchGain below first checks the
// Prophecy is actually activated (Bureaucracy, Growth, Progress,
// Rapid Expansion's set-aside). WatchGain fires once per gain call,
// not per copy, and its signature carries no opponent or
// current-turn player — those limits are documented per card.
// Divine Wind's kingdom re-setup is implemented best-effort in its
// ProphecyEffect (seeded re-deal of 10 Kingdom piles; owned cards
// unaffected). Remaining documented gaps: the treasure-play /
// after-Action-play / discard-from-play observers (Good Harvest,
// Great Leader, Panic), a landscape Clean-up hook (Biding Time),
// a treasure-as-Action intercept (Enlightenment), current-turn
// context in watch dispatch (Harsh Winter — pile counters exist and
// are ready), and Flourishing Trade's Actions-as-Buys conversion in
// PurchasePhase. Approaching Army's +1 Coin is applied locally by
// this file's own Attack cards (no after-attack landscape hook).
// Daimyo's "Command" type and the Omen type are set in Types
// (CardTypeCommand/CardTypeOmen exist).
//
// Events (10): Amass, Asceticism, Continue, Credit, Foresight, Gather,
// Kintsugi, Practice, Receive Tribute, Sea Trade. Registered as Event
// landscapes with EventEffect, bought via the PurchasePhase landscape
// path (1 Buy + raw Cost in coins; Continue's $8 Debt cost is applied
// inside its effect because that path charges coins only — see there).
//
// Shadow cards (5): Alley, Fishmonger, Ninja, Ronin, Tanuki.
// Wiki correction to the task premise: Shadow cards are NOT set aside
// face-down and revealed next turn. Real text/rule: Shadow cards are put
// at the bottom of your deck when you shuffle, and you may play them from
// your deck as if in your hand. Their card texts have no next-turn half:
// every effect is immediate when played, so PlayAction below applies the
// full text immediately. Deck play IS now modelled by the engine
// (ActionPhase plays a Shadow card from the deck top, and shuffle
// partitions Shadow cards to the bottom — see docs/mechanics-hooks.md),
// so no per-card Shadow wiring is needed beyond Types + PlayAction.
//
// Remaining documented gaps in this file: Riverboat's Setup set-aside
// replay (RunGame does not set a card aside at setup — kept as a
// documented no-op), Daimyo's replay-the-next-Action rider (no
// ActionPhase hook — immediate approximation), River Shrine's
// Clean-up gain (checked at play time), and the Prophecy clauses
// listed above whose hooks do not exist yet.

func init() {
	registerRisingsunCards()
}

// risingsunCountInPlayIncludingSelf counts copies of cardID in play, plus
// one for the copy currently being played if it is not in CardsInPlay yet.
// (PlayActionFromHand runs PlayAction before appending the played card to
// CardsInPlay, while Throne Room-style replays append first; this keeps
// "in play" counts right in both paths, e.g. Aristocrat/Artist counting
// themselves.)
func risingsunCountInPlayIncludingSelf(p *Player, cardID string) int {
	n := countInPlay(p, cardID)
	if n == 0 {
		return 1
	}
	return n
}

// risingsunSingletonCount returns the number of distinct card names with
// exactly one copy in play (including the card currently being played).
func risingsunSingletonCount(p *Player, selfID string) int {
	counts := map[string]int{}
	for _, id := range p.CardsInPlay {
		counts[id]++
	}
	if counts[selfID] == 0 {
		counts[selfID] = 1
	}
	n := 0
	for _, c := range counts {
		if c == 1 {
			n++
		}
	}
	return n
}

// risingsunGainMoreThanCoin gains a (non-debt, non-potion) card costing
// strictly more coin than minCost, for Change. Deterministic choice:
// highest coin cost available, ties broken alphabetically. Returns the
// gained card ID and whether the gain happened.
func risingsunGainMoreThanCoin(owner *Player, kingdom *Kingdom, minCost int) (string, bool) {
	best := ""
	bestCost := -1
	for _, id := range kingdom.candidateSupplyIDs() {
		if !kingdom.PileAvailable(id) || !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if card.PotionCost > 0 || card.DebtCost > 0 {
			continue
		}
		if card.Cost <= minCost {
			continue
		}
		if card.Cost > bestCost {
			bestCost = card.Cost
			best = id
		}
	}
	if best == "" {
		return "", false
	}
	if !owner.Gain(kingdom, best, 1) {
		return "", false
	}
	return best, true
}

// risingsunHasActionInTrash reports whether any Action card is in the trash
// (Mountain Shrine; a card trashed by this same play counts, per wiki FAQ).
func risingsunHasActionInTrash(kingdom *Kingdom) bool {
	for id, n := range kingdom.Trash {
		if n > 0 && IsCard(id) && MustCard(id).HasType(CardTypeAction) {
			return true
		}
	}
	return false
}

// risingsunDistinctTypesInPlay counts distinct card types among cards in
// play. It probes the known shared CardType set via HasType instead of
// iterating the Types set.
func risingsunDistinctTypesInPlay(p *Player) int {
	known := []CardType{
		CardTypeAction, CardTypeTreasure, CardTypeVictory, CardTypeReaction,
		CardTypeAttack, CardTypeDuration, CardTypeNight, CardTypeReserve,
		CardTypeTraveller, CardTypeLooter, CardTypeKnight, CardTypeRuins,
		CardTypeShelter, CardTypeFate, CardTypeDoom, CardTypeHeirloom,
		CardTypeHorse, CardTypeShadow, CardTypeOmen, CardTypeCommand,
	}
	n := 0
	for _, t := range known {
		for _, id := range p.CardsInPlay {
			if IsCard(id) && MustCard(id).HasType(t) {
				n++
				break
			}
		}
	}
	return n
}

// risingsunHandHasDuplicate reports whether any card ID appears 2+ times
// in p's hand (Snake Witch condition).
func risingsunHandHasDuplicate(p *Player) bool {
	for _, n := range p.Hand {
		if n > 1 {
			return true
		}
	}
	return false
}

// risingsunProphecyActivated reports whether a Prophecy landscape has
// been activated in this kingdom (recorded by Player.AdvanceSun).
func risingsunProphecyActivated(kingdom *Kingdom, prophecyID string) bool {
	if kingdom == nil {
		return false
	}
	for _, id := range kingdom.ActivatedProphecies {
		if id == prophecyID {
			return true
		}
	}
	return false
}

// risingsunAfterAttack applies Approaching Army ("After you play an
// Attack card, +1 Coin") for this file's own Attack cards. Attacks from
// other files have no such check (no shared after-attack hook), so the
// Prophecy is only partially enforced — see its registration.
func risingsunAfterAttack(owner *Player, kingdom *Kingdom) {
	if risingsunProphecyActivated(kingdom, "approaching_army") {
		owner.Coins++
	}
}

// Wave-3 Prophecy ongoing-rule helpers. Shared-landscape Watch*
// dispatch fires with owner == other == actor and does NOT check
// activation (see observers.go), so each WatchGainEffect below guards
// on risingsunProphecyActivated itself. TurnStartEffect, by contrast,
// only fires for activated prophecies (see landscapes.go).

// risingsunRemoveOneFromSlice removes the first occurrence of id from
// *zone and reports whether one was present.
func risingsunRemoveOneFromSlice(zone *[]string, id string) bool {
	if zone == nil {
		return false
	}
	for i, existing := range *zone {
		if existing == id {
			*zone = append((*zone)[:i], (*zone)[i+1:]...)
			return true
		}
	}
	return false
}

// risingsunSetAsideGained moves one just-gained copy of gainedID into
// owner's SetAside zone (Rapid Expansion). Same zone-search heuristic
// as TopdeckGainedCard (WatchGainEffect passes no destination);
// Cards ownership is unchanged.
func risingsunSetAsideGained(owner *Player, gainedID string) {
	if owner == nil || !IsCard(gainedID) {
		return
	}
	for i := len(owner.Discard) - 1; i >= 0; i-- {
		if owner.Discard[i] == gainedID {
			owner.Discard = append(owner.Discard[:i], owner.Discard[i+1:]...)
			owner.SetAside = append(owner.SetAside, gainedID)
			return
		}
	}
	if owner.Hand[gainedID] > 0 {
		_ = owner.SetAsideFromHand(gainedID)
		return
	}
	if len(owner.Deck) > 0 && owner.Deck[0] == gainedID {
		owner.Deck = owner.Deck[1:]
		owner.SetAside = append(owner.SetAside, gainedID)
		return
	}
	if risingsunRemoveOneFromSlice(&owner.Exile, gainedID) {
		owner.SetAside = append(owner.SetAside, gainedID)
		return
	}
	// Already in SetAside (no central gain path lands there): nothing.
}

// risingsunPlaySetAsideAtTurnStart plays, at the start of owner's
// turn, every Action/Treasure still sitting in owner's SetAside zone
// (Rapid Expansion: "play it at the start of your next turn").
// Approximation (documented at the registration): Player.SetAside is
// an untagged shared zone, so this also plays Action/Treasures set
// aside by other effects that happen to still be there at TurnStart
// (their DurationEffects run before this TurnStart step and reclaim
// next-turn cards first — e.g. Gear — but long-lived set-asides like
// Crypt's pooled Treasures would be played too). Playing here is
// free (no Action consumed, mirroring effect-instructed plays), the
// set-aside list is snapshotted (cards gained by these plays wait
// until the next turn), and a card that is both Action and Treasure
// is played as an Action. Effect-then-append-to-play mirrors
// PlayActionFromHand / playTreasureFromHand; the played copy then
// discards at Cleanup like any played card.
func risingsunPlaySetAsideAtTurnStart(owner, opponent *Player, kingdom *Kingdom) {
	if owner == nil {
		return
	}
	snapshot := append([]string(nil), owner.SetAside...)
	for _, id := range snapshot {
		if !IsCard(id) {
			continue
		}
		card := MustCard(id)
		isAction := card.HasType(CardTypeAction)
		if !isAction && !card.HasType(CardTypeTreasure) {
			continue
		}
		if !risingsunRemoveOneFromSlice(&owner.SetAside, id) {
			continue // already taken by an earlier play this turn-start
		}
		if isAction {
			if card.PlayAction != nil {
				card.PlayAction(owner, opponent, kingdom)
			}
		} else if card.PlayTreasureFull != nil {
			card.PlayTreasureFull(owner, opponent, kingdom, 1)
		} else if card.PlayTreasure != nil {
			card.PlayTreasure(owner, 1)
		}
		owner.CardsInPlay = append(owner.CardsInPlay, id)
	}
}

// risingsunGrowthChain implements Growth ("When you gain a Treasure,
// gain a cheaper card"), including the wiki chain (Platinum -> Gold
// -> Silver -> ...): each cheaper gain that is itself a Treasure
// triggers a further cheaper gain. The chain is looped here because
// the hookDepth guard suppresses nested WatchGain firings for gains
// made inside a watch hook (those gains still land, and their
// OnGainEffect/watcher reactions are suppressed — a documented
// deviation from the real chain's reactions). "Cheaper" compares
// printed Coin cost only; choice follows ChooseGainUpToCost
// (BuyPriority, then most expensive), with owner passed as the
// opponent placeholder because WatchGainEffect carries no opponent.
// The loop terminates: each step's Coin cost strictly decreases.
func risingsunGrowthChain(owner *Player, kingdom *Kingdom, gainedID string) {
	currentID := gainedID
	for {
		if owner == nil || kingdom == nil || !IsCard(currentID) {
			return
		}
		current := MustCard(currentID)
		if !current.HasType(CardTypeTreasure) || current.Cost <= 0 {
			return
		}
		next := ChooseGainUpToCost(owner, owner, kingdom, current.Cost-1, GainOptions{})
		if next == "" || !owner.Gain(kingdom, next, 1) {
			return
		}
		currentID = next
	}
}

// risingsunDiscardUpTo discards up to n cards from owner's hand
// (Sickness's discard option), using the mandatory discard choice.
// Returns the number discarded. Nil-safe for a nil Priorities.
func risingsunDiscardUpTo(owner, opponent *Player, kingdom *Kingdom, n int) int {
	if owner == nil || owner.Priorities == nil {
		return 0
	}
	discarded := 0
	for i := 0; i < n; i++ {
		id := chooseDiscardCard(owner, opponent, kingdom, false)
		if id == "" || !owner.DiscardCardFromHand(id, 1) {
			break
		}
		discarded++
	}
	return discarded
}

// risingsunDivineWindSeed derives a deterministic seed from the
// kingdom's current supply/trash/activated state (sorted iteration,
// so map order cannot leak in). A Kingdom carries no RNG, so this is
// the reproducibility hook for Divine Wind's re-deal: identical
// pre-activation states always deal the identical new kingdom.
func risingsunDivineWindSeed(k *Kingdom) int64 {
	h := uint64(1469598103934665603)
	mixString := func(s string) {
		for i := 0; i < len(s); i++ {
			h ^= uint64(s[i])
			h *= 1099511628211
		}
		h ^= 0xff
		h *= 1099511628211
	}
	mixInt := func(n int) {
		v := uint64(n)
		for i := 0; i < 8; i++ {
			h ^= v & 0xff
			h *= 1099511628211
			v >>= 8
		}
	}
	for _, id := range SortedSupplyIDs(k) {
		mixString(id)
		if pile := k.Supply[id]; pile != nil {
			mixInt(pile.Count)
			mixInt(pile.Counter)
		}
	}
	// Queued piles have no Supply entries, so mix the ordered queues
	// as well (sorted group keys, queue order preserved): two
	// kingdoms with identical Supply but different queues must not
	// collide. Kingdoms without queues mix nothing and keep the
	// pre-queue seed bit-for-bit.
	groupIDs := make([]string, 0, len(k.OrderedQueues))
	for group := range k.OrderedQueues {
		groupIDs = append(groupIDs, group)
	}
	sort.Strings(groupIDs)
	for _, group := range groupIDs {
		mixString(group)
		queue := k.OrderedQueues[group]
		mixInt(len(queue))
		for _, id := range queue {
			mixString(id)
		}
	}
	trashIDs := make([]string, 0, len(k.Trash))
	for id := range k.Trash {
		trashIDs = append(trashIDs, id)
	}
	sort.Strings(trashIDs)
	for _, id := range trashIDs {
		mixString(id)
		mixInt(k.Trash[id])
	}
	for _, id := range k.ActivatedProphecies {
		mixString(id)
	}
	return int64(h)
}

// risingsunDivineWind performs Divine Wind's kingdom re-setup in
// ProphecyEffect: remove all Kingdom card piles from the Supply and
// set up 10 new random piles (wiki-verified). "Kingdom piles" here
// uses the setup model in setup.go: the selectable slots of
// KingdomPileIDs() (the 10 Knights collapse to their representative
// slot). Basic piles and the non-Kingdom extra piles (Potion, Ruins,
// Spoils/Horse, Traveller stages, Heirlooms, Shelters, Loot and
// Nocturne extras — NonSupplyPileIDs) stay, per the wiki FAQ (Ruins,
// Potions, Platinum and Colony are not removed); required extras for
// the new selection are added if missing (Potion, Spoils/Ruins,
// Madman, Mercenary, Horse, Traveller stages), mirroring
// RestrictToKingdom. Pile sizes mirror Kingdom.Initialize for a
// 2-player game (10, or 8 for Victory cards; this simulator is
// 2-player — see risingsunSunThreshold2P). Removed empty Kingdom
// slots no longer count toward EmptyPilesTo (wiki FAQ), so the
// counter is restored by one per deleted empty slot (the Knights
// group counts as one slot); GameState is left untouched, mirroring
// RestrictToKingdom. Cards players already own are unaffected and
// stay playable. Deviations: the re-deal is seeded from the
// pre-activation supply/queue state (Kingdom has no RNG), and new
// piles' printed Setup (e.g. Riverboat's set-aside, Young Witch's
// Bane) is not run — RunGame has no per-pile setup step.
//
// Ordered queues (kingdoms that called InitOrderedPiles): the
// re-deal deletes/re-adds member piles, so the affected groups —
// "knights" and every split pile — are cleared (including empty
// tombstones, whose empty slot is restored to EmptyPilesTo like any
// deleted empty slot) and InitOrderedPiles is re-run afterwards
// with a seeded RNG (dwSeed^0x0dd0, the RunGame order-seed shape),
// collapsing the re-added Knight piles into a fresh knights queue
// and re-formed split piles into [top x5, bottom x5] queues. The
// "ruins" and "loot" groups are NOT cleared: those piles stay per
// the wiki FAQ above, so their (possibly part-drained) queues stay
// as they are and no fresh piles are added for them. A kingdom that
// never built queues (len(OrderedQueues) == 0) keeps the legacy
// per-card piles exactly as before.
func risingsunDivineWind(k *Kingdom) {
	if k == nil || k.Supply == nil {
		return
	}
	dwSeed := risingsunDivineWindSeed(k)
	selection := SelectKingdomForSeed(dwSeed, KingdomPileIDs(), 10)
	hadQueues := len(k.OrderedQueues) > 0
	// The old Bane pile (if any) is a Kingdom pile and is pruned
	// below with the rest; clear the stale record with it. Printed
	// Setup for the new piles (including a new Bane) is not run.
	k.BaneID = ""

	keep := map[string]bool{"potion": true}
	for id := range basicSupplyPileIDs {
		keep[id] = true
	}
	for id := range NonSupplyPileIDs {
		keep[id] = true
	}
	for _, id := range RuinsPileIDs {
		keep[id] = true
	}
	deletedEmpty := 0
	knightEmptyCounted := false
	for id, pile := range k.Supply {
		if keep[id] {
			continue
		}
		if pile != nil && pile.Count <= 0 {
			if IsKnightCard(id) {
				if !knightEmptyCounted {
					deletedEmpty++
					knightEmptyCounted = true
				}
			} else {
				deletedEmpty++
			}
		}
		delete(k.Supply, id)
	}
	// Queued kingdoms: drop the stale affected groups (see doc
	// comment). Clearing before InitOrderedPiles re-runs at the end
	// is what lets it rebuild them — Init skips groups already in
	// the map, tombstones included. An emptied (tombstone) group
	// deleted here restores its EmptyPilesTo slot like a deleted
	// empty Supply pile above.
	if hadQueues {
		if _, wasEmpty := k.clearOrderedGroup("knights"); wasEmpty {
			deletedEmpty++
		}
		for _, pair := range splitPilePairs {
			if _, wasEmpty := k.clearOrderedGroup(pair[0]); wasEmpty {
				deletedEmpty++
			}
		}
	}
	k.EmptyPilesTo += deletedEmpty

	addIfMissing := func(id string, n int) {
		if k.Supply[id] == nil {
			k.addSupply(id, n)
		}
	}
	needPotion, needLooter, needHorse, needTraveller := false, false, false, false
	for _, id := range selection {
		card := MustCard(id)
		if card.PotionCost > 0 {
			needPotion = true
		}
		if card.HasType(CardTypeLooter) {
			needLooter = true
		}
		if HorseGainerIDs[id] {
			needHorse = true
		}
		if id == "page" || id == "peasant" {
			needTraveller = true
		}
		size := 10
		if card.HasType(CardTypeVictory) {
			size = 8 // 2-player Victory pile size (see above)
		}
		k.addSupply(id, size)
		if id == KnightsPileRepresentativeID {
			for _, knightID := range KnightPileIDs {
				if knightID != id {
					k.addSupply(knightID, 10)
				}
			}
		}
		// Split piles are one selectable slot (the top card, see
		// KingdomPileIDs): add the bottom pile alongside, mirroring
		// RestrictToKingdom, so InitOrderedPiles can form the
		// [top x5, bottom x5] queue on a queued kingdom.
		for _, pair := range splitPilePairs {
			if pair[0] == id {
				k.addSupply(pair[1], 10)
			}
		}
	}
	if needPotion {
		addIfMissing("potion", 20)
	}
	if needLooter {
		addIfMissing("spoils", 30)
		// Ruins piles stay per the wiki FAQ: on a queued kingdom an
		// existing "ruins" queue already represents them (adding
		// Supply piles would create stray piles shadowed by the
		// queue), so only add piles when no ruins queue exists —
		// InitOrderedPiles below then forms a fresh queue from them.
		if _, ruinsQueued := k.OrderedQueues["ruins"]; !ruinsQueued {
			for _, id := range RuinsPileIDs {
				addIfMissing(id, 10)
			}
		}
	}
	if needHorse {
		addIfMissing("horse", 30)
	}
	for _, id := range selection {
		if id == "hermit" {
			addIfMissing("madman", 20)
		}
		if id == "urchin" {
			addIfMissing("mercenary", 20)
		}
	}
	if needTraveller {
		for _, id := range TravellerStageIDs {
			addIfMissing(id, 10)
		}
	}
	// Queued kingdoms only: collapse the re-dealt member piles back
	// into queues (fresh knights queue from the individual Knight
	// piles above, split queues from top+bottom piles). Groups not
	// cleared above ("ruins"/"loot") are skipped by Init's
	// already-present guard and stay untouched.
	if hadQueues {
		k.InitOrderedPiles(rand.New(rand.NewSource(dwSeed ^ 0x0dd0)))
	}
}

// risingsunGainActionToHand gains any Action card to the owner's hand
// regardless of cost (Kind Emperor). Choice: ActionPlayPriority order
// first, then the most expensive Action in supply (ties alphabetical).
func risingsunGainActionToHand(owner, opponent *Player, kingdom *Kingdom) bool {
	if owner == nil || kingdom == nil {
		return false
	}
	isAction := func(c *Card) bool { return c.HasType(CardTypeAction) }
	chosen := ""
	if owner.Priorities != nil {
		for _, priority := range owner.Priorities.ActionPlayPriority {
			id := priority.CardID
			if !IsCard(id) {
				continue
			}
			if !kingdom.PileAvailable(id) || !isAction(MustCard(id)) {
				continue
			}
			if priority.Condition == nil || priority.Condition(owner, opponent, kingdom) {
				chosen = id
				break
			}
		}
	}
	if chosen == "" {
		bestCost := -1
		for _, id := range kingdom.candidateSupplyIDs() {
			if !kingdom.PileAvailable(id) || !IsCard(id) {
				continue
			}
			card := MustCard(id)
			if isAction(card) && card.Cost > bestCost {
				bestCost = card.Cost
				chosen = id
			}
		}
	}
	return chosen != "" && owner.GainToHand(kingdom, chosen, 1)
}

// risingsunCountActionsInPlay counts Action-type cards in play
// (including Duration cards retained from earlier turns).
func risingsunCountActionsInPlay(p *Player) int {
	n := 0
	for _, id := range p.CardsInPlay {
		if IsCard(id) && MustCard(id).HasType(CardTypeAction) {
			n++
		}
	}
	return n
}

// risingsunHasGainedThisTurn reports whether id is in GainedThisTurn.
func risingsunHasGainedThisTurn(p *Player, id string) bool {
	for _, gainedID := range p.GainedThisTurn {
		if gainedID == id {
			return true
		}
	}
	return false
}

// Capitalism (HasCoinInText): set only on Action cards whose printed
// wiki text (Module_<Card>.txt en) contains a +Coin amount such as
// +[N] (including the split |+|[N] form and "+[N] per ..." scaling).
// Bare [N] cost references ("costing up to [N]") and [ND] Debt
// amounts do not count; Treasures, Prophecies and Events are not flagged.
func registerRisingsunCards() {
	// Alley $4, Action/Shadow. Real text: "+1 Card, +1 Action. Discard a
	// card. You can play this from your deck as if in your hand."
	// Deck play and bottom-on-shuffle are handled by the engine (see
	// header); when played, all effects are immediate and exact.
	RegisterCard(&Card{ID: "alley", Name: "Alley", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeShadow), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		if id := chooseDiscardCard(owner, opponent, kingdom, false); id != "" {
			_ = owner.DiscardCardFromHand(id, 1)
		}
	}})

	// Aristocrat $3, Action. Real text: "If the number of Aristocrats you
	// have in play is: 1 or 5: +3 Actions; 2 or 6: +3 Cards; 3 or 7: +3
	// Coin; 4 or 8: +3 Buys." Faithful, counting itself while being played.
	RegisterCard(&Card{ID: "aristocrat", Name: "Aristocrat", Cost: 3, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		switch risingsunCountInPlayIncludingSelf(owner, "aristocrat") {
		case 1, 5:
			owner.Actions += 3
		case 2, 6:
			owner.Draw(3)
		case 3, 7:
			owner.Coins += 3
		case 4, 8:
			owner.Buys += 3
		}
	}})

	// Artist $8 Debt, Action. Real text: "+1 Action. +1 Card per card you
	// have exactly one copy of in play." Faithful; counts itself (wiki FAQ).
	RegisterCard(&Card{ID: "artist", Name: "Artist", Cost: 0, DebtCost: 8, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		owner.Draw(risingsunSingletonCount(owner, "artist"))
	}})

	// Change $4, Action. Real text: "If you have any Debt, +3 Coin.
	// Otherwise, trash a card from your hand, and gain a card costing more
	// Coin than it. +Debt equal to the difference in Coin." Faithful;
	// choice of cards approximated (trash via beneficial priorities, gain
	// = most expensive card costing more). No debt if the gain fails.
	RegisterCard(&Card{ID: "change", Name: "Change", Cost: 4, Types: cardTypes(CardTypeAction), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner.Debt > 0 {
			owner.Coins += 3
			return
		}
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" {
			return
		}
		trashedCost := MustCard(trash).Cost
		if !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		if gained, ok := risingsunGainMoreThanCoin(owner, kingdom, trashedCost); ok {
			diff := MustCard(gained).Cost - trashedCost
			if diff < 0 {
				diff = -diff
			}
			owner.Debt += diff
		}
	}})

	// Craftsman $3, Action. Real text: "+2 Debt. Gain a card costing up to
	// $5." Faithful (debt taken even if no gain is possible); gain choice
	// via GainUpToCost (BuyPriority, then highest-cost fallback — the
	// common-picker deviation from the old priority-only helper; see
	// docs/common-mechanics.md), and debt-cost cards are skipped — on
	// the wiki, "up to $5" also excludes costs containing Debt, so only
	// the choice among coin cards is approximated.
	RegisterCard(&Card{ID: "craftsman", Name: "Craftsman", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Debt += 2
		_ = GainUpToCost(owner, opponent, kingdom, 5, GainOptions{}, GainToDiscard)
	}})

	// Daimyo $6 Debt, Action/Command. Real text: "+1 Card, +1 Action.
	// The next time you play a non-Command Action card this turn, replay
	// it afterwards."
	// Approximation: the replay rider has no engine hook (no
	// next-Action-played window in ActionPhase), so the extra play is
	// applied immediately to the priority-chosen next non-Command
	// Action in hand (if any) instead of after it is played normally.
	RegisterCard(&Card{ID: "daimyo", Name: "Daimyo", Cost: 0, DebtCost: 6, Types: cardTypes(CardTypeAction, CardTypeCommand), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		var actionPriorities []CardCondition
		if owner.Priorities != nil {
			actionPriorities = owner.Priorities.ActionPlayPriority
		}
		for _, priority := range actionPriorities {
			id := priority.CardID
			if id == "daimyo" || owner.Hand[id] <= 0 || !IsCard(id) {
				continue
			}
			card := MustCard(id)
			if !card.HasType(CardTypeAction) || card.HasType(CardTypeCommand) || card.PlayAction == nil {
				continue
			}
			if priority.Condition(owner, opponent, kingdom) {
				card.PlayAction(owner, opponent, kingdom)
				break
			}
		}
	}})

	// Fishmonger $2, Action/Shadow. Real text: "+1 Buy, +1 Coin. You can
	// play this from your deck as if in your hand." Immediate effects
	// exact; deck play is handled by the engine (see header).
	RegisterCard(&Card{ID: "fishmonger", Name: "Fishmonger", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeShadow), HasCoinInText: true, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Buys += 1
		owner.Coins += 1
	}})

	// Gold Mine $5, Action. Real text: "+1 Card, +1 Action, +1 Buy. You
	// may gain a Gold and get +4 Debt." Wave-5: the optional gain is
	// MayDo("gold_mine", default true), preserving the old always-take
	// heuristic when no MayPriority entry names gold_mine; the 4 Debt
	// is taken only on an allowed, successful gain (wiki FAQ: cannot
	// gain the Gold without taking the Debt).
	RegisterCard(&Card{ID: "gold_mine", Name: "Gold Mine", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Buys += 1
		if owner.MayDo("gold_mine", opponent, kingdom, true) && owner.Gain(kingdom, "gold", 1) {
			owner.Debt += 4
		}
	}})

	// Imperial Envoy $5, Action. Real text: "+5 Cards, +1 Buy, +2 Debt."
	// Faithful.
	RegisterCard(&Card{ID: "imperial_envoy", Name: "Imperial Envoy", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(5)
		owner.Buys += 1
		owner.Debt += 2
	}})

	// Kitsune $5, Action/Attack/Omen. Real text: "+1 [Sun]. Choose two
	// different options: +2 Actions; +2 Coin; each other player gains a
	// Curse; gain a Silver." The +1 Sun tick happens first, as printed.
	// Wave-5 mode vocabulary: "actions", "coin", "curse", "silver"
	// (any other mode string is replaced by that slot's default).
	// Kitsune chooses TWO different options, but ModePriority encodes
	// ONE mode per card ID (first-true entry wins), so a single
	// strategy entry drives both ChooseMode calls below: it returns
	// the same mode twice, and the collision is deduped by falling
	// back to the heuristic pick for the other slot (defaultSecond,
	// then defaultFirst if that is still the same mode). A strategy
	// therefore cannot directly request a pair such as actions+coin;
	// it forces one option and the heuristic supplies a different
	// second one. With no ModePriority entry the defaults reproduce
	// the pre-Wave-5 heuristic exactly: +2 Actions if another Action
	// is in hand else +2 Coin, plus gain a Silver if available else
	// (unblocked) the opponent gains a Curse. Both policy queries run
	// before any option is applied, so conditions see the pre-choice
	// state for both slots. The Curse option is skipped when the
	// attack is blocked (AttackBlocked).
	RegisterCard(&Card{ID: "kitsune", Name: "Kitsune", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeOmen), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.AdvanceSun(opponent, kingdom, 1)
		hasOtherAction := false
		for id, n := range owner.Hand {
			if n > 0 && id != "kitsune" && IsCard(id) && MustCard(id).HasType(CardTypeAction) {
				hasOtherAction = true
				break
			}
		}
		defaultFirst := "coin"
		if hasOtherAction {
			defaultFirst = "actions"
		}
		silverAvailable := kingdom != nil && kingdom.PileAvailable("silver")
		defaultSecond := "silver"
		if !silverAvailable && opponent != nil && !AttackBlocked(opponent) {
			defaultSecond = "curse"
		}
		kitsuneMode := func(mode, fallback string) string {
			switch mode {
			case "actions", "coin", "curse", "silver":
				return mode
			default:
				return fallback
			}
		}
		first := kitsuneMode(owner.ChooseMode("kitsune", opponent, kingdom, defaultFirst), defaultFirst)
		second := kitsuneMode(owner.ChooseMode("kitsune", opponent, kingdom, defaultSecond), defaultSecond)
		if second == first {
			second = defaultSecond
			if second == first {
				second = defaultFirst
			}
		}
		applyKitsuneMode := func(mode string) {
			switch mode {
			case "actions":
				owner.Actions += 2
			case "coin":
				owner.Coins += 2
			case "silver":
				_ = owner.Gain(kingdom, "silver", 1)
			case "curse":
				if opponent != nil && !AttackBlocked(opponent) {
					_ = opponent.Gain(kingdom, "curse", 1)
				}
			}
		}
		applyKitsuneMode(first)
		applyKitsuneMode(second)
		risingsunAfterAttack(owner, kingdom)
	}})

	// Litter $5, Action. Real text: "+2 Cards, +2 Actions, +1 Debt."
	// Faithful.
	RegisterCard(&Card{ID: "litter", Name: "Litter", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(2)
		owner.Actions += 2
		owner.Debt += 1
	}})

	// Mountain Shrine $5 Debt, Action/Omen. Real text: "+1 [Sun], +2 Coin.
	// You may trash a card from your hand. Then if there are any Action
	// cards in the trash, +2 Cards." The +1 Sun tick happens first, as
	// printed. Wave-5: the optional trash is MayDo("mountain_shrine",
	// default true), preserving the old always-trash-the-beneficial-pick
	// heuristic; the conditional draw (any Action in the trash,
	// including a card just trashed this way, or one already there) is
	// faithful and is not gated by the may choice.
	RegisterCard(&Card{ID: "mountain_shrine", Name: "Mountain Shrine", Cost: 0, DebtCost: 5, Types: cardTypes(CardTypeAction, CardTypeOmen), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.AdvanceSun(opponent, kingdom, 1)
		owner.Coins += 2
		if owner.MayDo("mountain_shrine", opponent, kingdom, true) {
			if trash := owner.chooseTrashFromHand(opponent, kingdom, true); trash != "" {
				_ = owner.TrashCardFromHand(kingdom, trash, 1)
			}
		}
		if risingsunHasActionInTrash(kingdom) {
			owner.Draw(2)
		}
	}})

	// Ninja $4, Action/Attack/Shadow. Real text: "+1 Card. Each other
	// player discards down to 3 cards in hand. You can play this from your
	// deck as if in your hand." Immediate effects exact (shared
	// discardDownTo, skipped when the attack is blocked); deck play is
	// handled by the engine (see header).
	RegisterCard(&Card{ID: "ninja", Name: "Ninja", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack, CardTypeShadow), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		if opponent != nil && !AttackBlocked(opponent) {
			discardDownTo(opponent, owner, kingdom, 3)
		}
		risingsunAfterAttack(owner, kingdom)
	}})

	// Poet $4, Action/Omen. Real text: "+1 [Sun], +1 Card, +1 Action.
	// Reveal the top card of your deck. If it costs $3 or less, put it
	// into your hand." The +1 Sun tick happens first, as printed.
	// "Costs $3 or less" excludes Debt/Potion costs (wiki Debt rules:
	// "up to $3 Coin" does not include costs with Debt). Otherwise the
	// revealed card is put back on top of the deck (faithful order: it
	// was the top card).
	RegisterCard(&Card{ID: "poet", Name: "Poet", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeOmen), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.AdvanceSun(opponent, kingdom, 1)
		owner.Draw(1)
		owner.Actions += 1
		id, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		card := MustCard(id)
		if card.Cost <= 3 && card.DebtCost == 0 && card.PotionCost == 0 {
			owner.Hand[id]++
		} else {
			owner.Deck = append([]string{id}, owner.Deck...)
		}
	}})

	// Rice $7, Treasure. Real text: "+1 Buy, +1 Coin per different type
	// among cards you have in play." Faithful amounts: +1 Buy per Rice
	// played, +1 Coin per Rice per distinct type in play (Rice itself
	// counts as Treasure in play, matching real timing; the engine calls
	// PlayTreasure before appending played treasures to CardsInPlay).
	// Coin field is 1, the minimum possible value (Treasure type itself).
	RegisterCard(&Card{ID: "rice", Name: "Rice", Cost: 7, Types: cardTypes(CardTypeTreasure), Coin: 1, PlayTreasure: func(owner *Player, quantity int) {
		types := risingsunDistinctTypesInPlay(owner)
		if countInPlay(owner, "rice") == 0 {
			types++ // Rice itself is a Treasure in play.
		}
		owner.Buys += quantity
		owner.Coins += quantity * types
	}})

	// Rice Broker $5, Action. Real text: "+1 Action. Trash a card from
	// your hand. If it's a Treasure, +2 Cards. If it's an Action, +5
	// Cards." Faithful; trash choice via beneficial priorities.
	RegisterCard(&Card{ID: "rice_broker", Name: "Rice Broker", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		card := MustCard(trash)
		if card.HasType(CardTypeTreasure) {
			owner.Draw(2)
		}
		if card.HasType(CardTypeAction) {
			owner.Draw(5)
		}
	}})

	// River Shrine $4, Action/Omen. Real text: "+1 [Sun]. Trash up to 2
	// cards from your hand. At the start of Clean-up, if you didn't gain
	// any cards in your Buy phase this turn, gain a card costing up to
	// $4." The +1 Sun tick happens first, as printed. "Up to 2" is
	// approximated as always trashing up to 2 (beneficial priorities);
	// the Clean-up gain has no engine hook and is approximated at play
	// time — it checks gains so far this turn (GainedThisTurn) instead
	// of gains in the coming Buy phase, which the engine cannot yet
	// know. Gain destination (discard) and the up-to-$4 constraint are
	// faithful.
	RegisterCard(&Card{ID: "river_shrine", Name: "River Shrine", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeOmen), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.AdvanceSun(opponent, kingdom, 1)
		owner.TrashUpToNCardsInHand(opponent, kingdom, 2)
		if len(owner.GainedThisTurn) == 0 {
			_ = GainUpToCost(owner, opponent, kingdom, 4, GainOptions{}, GainToDiscard)
		}
	}})

	// Riverboat $3, Action/Duration. Real text: "At the start of your
	// next turn, play the set-aside card, leaving it there. Setup: Set
	// aside an unused non-Duration Action card costing $5." Deviation:
	// the engine has no Setup phase or set-aside card state, so there is
	// no card to replay (a DurationEffect hook alone cannot supply one).
	// The effect is registered (for Supply/cost/types fidelity) but
	// PlayAction intentionally does nothing rather than faking a
	// benefit. Flagged here and in the task report.
	RegisterCard(&Card{ID: "riverboat", Name: "Riverboat", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(_, _ *Player, _ *Kingdom) {
		// No-op: set-aside Setup card replay is not modelled (see above).
	}})

	// Ronin $5, Action/Shadow. Real text: "Draw until you have 7 cards in
	// hand. You can play this from your deck as if in your hand."
	// Immediate effect exact; deck play is handled by the engine (see
	// header).
	RegisterCard(&Card{ID: "ronin", Name: "Ronin", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeShadow), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		for totalInHand(owner) < 7 {
			before := totalInHand(owner)
			owner.Draw(1)
			if totalInHand(owner) == before {
				break
			}
		}
	}})

	// Root Cellar $3, Action. Real text: "+3 Cards, +1 Action, +3 Debt."
	// Faithful (no discard, unlike Cellar).
	RegisterCard(&Card{ID: "root_cellar", Name: "Root Cellar", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(3)
		owner.Actions += 1
		owner.Debt += 3
	}})

	// Rustic Village $4, Action/Omen. Real text: "+1 [Sun], +1 Card, +2
	// Actions. You may discard 2 cards for +1 Card." The +1 Sun tick
	// happens first, as printed. Wave-5: the optional discard is
	// MayDo("rustic_village", default junk>=2), where the default is
	// the old heuristic (at least 2 Curse/Victory cards in hand, to
	// cycle dead cards); a strategy entry can force or refuse the
	// discard regardless of junk. Discards use the mandatory discard
	// choice, as before.
	RegisterCard(&Card{ID: "rustic_village", Name: "Rustic Village", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeOmen), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.AdvanceSun(opponent, kingdom, 1)
		owner.Draw(1)
		owner.Actions += 2
		junk := 0
		for id, n := range owner.Hand {
			if n > 0 && IsCard(id) && (id == "curse" || MustCard(id).HasType(CardTypeVictory)) {
				junk += n
			}
		}
		if !owner.MayDo("rustic_village", opponent, kingdom, junk >= 2) {
			return
		}
		for i := 0; i < 2; i++ {
			id := chooseDiscardCard(owner, opponent, kingdom, false)
			if id == "" || !owner.DiscardCardFromHand(id, 1) {
				return
			}
		}
		owner.Draw(1)
	}})

	// Samurai $6, Action/Duration/Attack. Real text: "Each other player
	// discards down to 3 cards in hand (once). At the start of each of
	// your turns this game, +1 Coin. (This stays in play.)" Faithful via
	// the Duration mat: PlayAction appends a mat entry (never removed,
	// so Cleanup retains the copy in play permanently) and
	// DurationEffect gives +1 Coin at each later turn start. The attack
	// is skipped when blocked (AttackBlocked).
	RegisterCard(&Card{ID: "samurai", Name: "Samurai", Cost: 6, Types: cardTypes(CardTypeAction, CardTypeDuration, CardTypeAttack), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if opponent != nil && !AttackBlocked(opponent) {
			discardDownTo(opponent, owner, kingdom, 3)
		}
		risingsunAfterAttack(owner, kingdom)
		owner.DurationMat = append(owner.DurationMat, "samurai")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins++
	}})

	// Snake Witch $2, Action/Attack. Real text: "+1 Card, +1 Action. If
	// your hand has no duplicate cards, you may reveal it and return this
	// to its pile, to have each other player gain a Curse." Faithful
	// condition/effect; Wave-5: the optional return is
	// MayDo("snake_witch", default true) around the return+curse
	// branch, preserving the old always-take behaviour. Returning
	// removes the copy from hand/ownership and restores one to the
	// supply pile when present in hand (engine PlayActionFromHand
	// append/decrement afterwards is a known simplification shared by
	// other self-removing cards).
	RegisterCard(&Card{ID: "snake_witch", Name: "Snake Witch", Cost: 2, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		if risingsunHandHasDuplicate(owner) || owner.Hand["snake_witch"] <= 0 {
			return
		}
		if !owner.MayDo("snake_witch", opponent, kingdom, true) {
			return
		}
		owner.Hand["snake_witch"]--
		owner.Cards["snake_witch"]--
		if pile := kingdom.Supply["snake_witch"]; pile != nil {
			pile.Count++
		}
		if opponent != nil && !AttackBlocked(opponent) {
			_ = opponent.Gain(kingdom, "curse", 1)
		}
		risingsunAfterAttack(owner, kingdom)
	}})

	// Tanuki $5, Action/Shadow. Real text: "Trash a card from your hand.
	// Gain a card costing up to $2 more than it. You can play this from
	// your deck as if in your hand." Immediate effects faithful; gain
	// choice via GainUpToCost (BuyPriority, then highest-cost fallback).
	// Deviation: the common picker skips debt-cost cards, so the wiki
	// corner case (trash an $8 Debt card, gain a Debt card costing up to
	// $2 more in Coin) is not modelled. Deck play is handled by the
	// engine (see header).
	RegisterCard(&Card{ID: "tanuki", Name: "Tanuki", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeShadow), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := owner.chooseTrashFromHand(opponent, kingdom, true)
		if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		_ = GainUpToCost(owner, opponent, kingdom, MustCard(trash).Cost+2, GainOptions{}, GainToDiscard)
	}})

	// Tea House $5, Action/Omen. Real text: "+1 [Sun], +1 Card, +1 Action,
	// +2 Coin." Faithful; the +1 Sun tick happens first, as printed.
	RegisterCard(&Card{ID: "tea_house", Name: "Tea House", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeOmen), HasCoinInText: true, PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.AdvanceSun(opponent, kingdom, 1)
		owner.Draw(1)
		owner.Actions += 1
		owner.Coins += 2
	}})

	registerRisingsunPropheciesAndEvents()
}

// risingsunSunThreshold2P is the wiki Prophecy setup count for
// 2 players (5 Sun tokens; 8 for 3 players, 10 for 4, 12 for 5, 13 for
// 6). Every Prophecy below uses it: the engine threshold is one fixed
// SunCost per card and this simulator deals 2-player games.
const risingsunSunThreshold2P = 5

// registerRisingsunPropheciesAndEvents registers the 15 Rising Sun
// Prophecies and 10 Events (wiki-verified per card; see the per-card
// comments). Player.AdvanceSun records activation in
// Kingdom.ActivatedProphecies and fires ProphecyEffect once. Ongoing
// rules are wired through the Wave-3 TurnStartEffect (activated
// prophecies only) and WatchGainEffect (shared landscape:
// owner == other == actor, activation checked in-hook) where those
// hooks honestly fit; Divine Wind's re-setup lives in its
// ProphecyEffect. Where no such hook exists (treasure-play /
// after-Action-play / discard-from-play observers, landscape
// Clean-up, treasure-as-Action intercept, current-turn context in
// watch dispatch) the registration is a documented no-op — the
// activation itself is recorded, nothing is faked. Approaching Army
// stays enforced locally by this file's Attack cards via
// risingsunAfterAttack.
func registerRisingsunPropheciesAndEvents() {
	// Approaching Army. Real text: "After you play an Attack card,
	// +1 Coin." Setup (add an Attack pile) is not modelled: the
	// engine's supply already contains every registered pile. The
	// +1 Coin is applied by this file's Attack cards
	// (risingsunAfterAttack); other expansions' Attacks do not check
	// it (no shared after-attack hook). Nothing happens at activation.
	RegisterCard(&Card{ID: "approaching_army", Name: "Approaching Army", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, ProphecyEffect: func(_, _ *Player, _ *Kingdom) {
		// Ongoing rule, enforced in this file's Attack cards.
	}})

	// Biding Time. Real text: "At the start of your Clean-up, set aside
	// your hand face down. At the start of your next turn, put those
	// cards into your hand." Deferred: the missing hook is a landscape
	// CleanupEffect fired at the start of cleanup for activated
	// prophecies (cleanup only fires CleanupEffects for in-play
	// cards), plus plumbing to divert the Hand to SetAside instead of
	// discarding it and return it at the next TurnStartEffect.
	// TurnStartEffect alone arrives too late (the hand was already
	// discarded and 5 new cards drawn). Activation is recorded only.
	RegisterCard(&Card{ID: "biding_time", Name: "Biding Time", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, ProphecyEffect: func(_, _ *Player, _ *Kingdom) {
		// No-op: landscape Clean-up rule is not modelled (see above).
	}})

	// Bureaucracy. Real text: "When you gain a card that doesn't cost
	// $0, gain a Copper." Implemented via WatchGainEffect (shared
	// landscape: owner == other == actor; activation checked
	// in-hook). "Doesn't cost $0" uses the printed cost: a card with
	// any Coin, Potion or Debt cost qualifies (rulebook: Debt-cost
	// cards don't cost exactly $0, so they come with a Copper), a
	// pure-$0 card (Copper, Curse) does not. The Copper is gained
	// normally (to discard). Deviation: WatchGainEffect fires once
	// per gain call, so gaining n>1 copies in one Gain(n) call pays
	// one Copper here, not one per copy.
	RegisterCard(&Card{ID: "bureaucracy", Name: "Bureaucracy", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner != other || owner == nil || kingdom == nil || !IsCard(gainedID) {
			return
		}
		if !risingsunProphecyActivated(kingdom, "bureaucracy") {
			return
		}
		gained := MustCard(gainedID)
		if gained.Cost == 0 && gained.PotionCost == 0 && gained.DebtCost == 0 {
			return
		}
		_ = other.Gain(kingdom, "copper", 1)
	}, ProphecyEffect: func(_, _ *Player, _ *Kingdom) {
		// Ongoing rule, enforced in WatchGainEffect above.
	}})

	// Divine Wind. Real text: "When you remove the last Sun, remove
	// all Kingdom card piles from the Supply, and set up 10 new
	// random piles." Implemented in ProphecyEffect (fires exactly
	// once, on activation, for the player who removed the last Sun):
	// risingsunDivineWind prunes the selectable Kingdom piles and
	// deals 10 new seeded piles via addSupply, keeping Basics and
	// the non-Kingdom extra piles (wiki FAQ), restoring
	// EmptyPilesTo for deleted empty slots, and leaving every
	// player's owned cards untouched. Deviations (see the helper):
	// seeded-from-supply-state selection (Kingdom has no RNG) and no
	// printed Setup for the new piles.
	RegisterCard(&Card{ID: "divine_wind", Name: "Divine Wind", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, ProphecyEffect: func(_, _ *Player, kingdom *Kingdom) {
		risingsunDivineWind(kingdom)
	}})

	// Enlightenment. Real text: "Treasures are also Actions. When you
	// play a Treasure in an Action phase, instead of following its
	// instructions, +1 Card and +1 Action." Deferred: the missing
	// hook is an ActionPhase treasure-as-Action intercept — Types are
	// static per card, PlayActionFromHand requires the Action type,
	// and no landscape hook can play a Treasure in the Action phase
	// (in place of its instructions) or retype Treasures for other
	// effects. Activation is recorded only.
	RegisterCard(&Card{ID: "enlightenment", Name: "Enlightenment", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, ProphecyEffect: func(_, _ *Player, _ *Kingdom) {
		// No-op: treasure-as-Action rule is not modelled (see above).
	}})

	// Flourishing Trade. Real text: "Cards cost 1 Coin less. You may
	// use Action plays as Buys." Cost reduction implemented via
	// CostReduction, reapplied every turn start (TurnStartEffect,
	// owner = current turn player): Cleanup resets CostReduction, so
	// each player's reduction lasts exactly their turn. ProphecyEffect
	// also grants the activator the reduction for the rest of the
	// activation turn (the rule applies immediately; the opponent
	// gets it from their next turn start). PurchasePhase applies the
	// reduction to the Coin cost only (floored at 0), so Debt/Potion
	// costs are unchanged — per the rulebook this is why Flourishing
	// Trade has no effect on Daimyo's cost ($0 Coin + 6 Debt).
	// Deferred clause: "use Action plays as Buys" — PurchasePhase has
	// no Actions-as-Buys conversion hook for landscapes (leftover
	// Actions are simply unused).
	RegisterCard(&Card{ID: "flourishing_trade", Name: "Flourishing Trade", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, TurnStartEffect: func(owner, _ *Player, _ *Kingdom) {
		if owner != nil {
			owner.CostReduction++
		}
	}, ProphecyEffect: func(owner, _ *Player, _ *Kingdom) {
		if owner != nil {
			owner.CostReduction++
		}
	}})

	// Good Harvest. Real text: "The first time you play each
	// differently named Treasure each turn, first, +1 Buy and +1
	// Coin." Deferred: the missing hook is a treasure-play observer
	// (a WatchPlayTreasure fired from the central PlayTreasures path)
	// with per-turn first-play-of-each-named-Treasure tracking.
	// PlayTreasureFull is a per-card self-hook only, so a landscape
	// cannot react to Treasure plays. Activation is recorded only.
	RegisterCard(&Card{ID: "good_harvest", Name: "Good Harvest", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, ProphecyEffect: func(_, _ *Player, _ *Kingdom) {
		// No-op: Treasure-play rule is not modelled (see above).
	}})

	// Great Leader. Real text: "After each Action card you play,
	// +1 Action." Deferred: the missing hook is an after-Action-play
	// landscape observer. The Watch* hooks cover gain/trash/buy only,
	// and CallReserve("after_action") fires solely for TavernMat
	// entries — a Prophecy landscape is none of those. Activation is
	// recorded only.
	RegisterCard(&Card{ID: "great_leader", Name: "Great Leader", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, ProphecyEffect: func(_, _ *Player, _ *Kingdom) {
		// No-op: after-Action-play rule is not modelled (see above).
	}})

	// Growth. Real text: "When you gain a Treasure, gain a cheaper
	// card." Implemented via WatchGainEffect (owner == other ==
	// actor; activation checked in-hook) plus the manual chain loop
	// in risingsunGrowthChain (wiki: the chain continues while the
	// cheaper card gained is a Treasure). Deviation: gains made
	// inside the watch hook are under the hookDepth guard, so the
	// chained gains' OnGain/watcher reactions are suppressed (the
	// gains themselves land); and one Gain(n) call counts once.
	RegisterCard(&Card{ID: "growth", Name: "Growth", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner != other || owner == nil || kingdom == nil || !IsCard(gainedID) {
			return
		}
		if !risingsunProphecyActivated(kingdom, "growth") {
			return
		}
		if !MustCard(gainedID).HasType(CardTypeTreasure) {
			return
		}
		risingsunGrowthChain(other, kingdom, gainedID)
	}, ProphecyEffect: func(_, _ *Player, _ *Kingdom) {
		// Ongoing rule, enforced in WatchGainEffect above.
	}})

	// Harsh Winter. Real text: "When you gain a card on your turn, if
	// there's a Debt token on its pile, take it; otherwise put 2 Debt
	// on its pile." Deferred, precisely: pile state now exists
	// (SupplyPile.Counter via Kingdom.AddPileCounter/PileCounter —
	// putting 2 tokens, taking the pile's tokens as Debt would both
	// fit), but WatchGainEffect's signature (owner, other, kingdom,
	// gainedID) carries no current-turn player and Kingdom tracks
	// none, so the "on your turn" condition (wiki FAQ: gains on
	// another player's turn neither place nor take tokens) cannot be
	// enforced from the landscape watcher. Implementing it for every
	// gain would wrongly toggle piles on attack-forced gains.
	// Activation is recorded only.
	RegisterCard(&Card{ID: "harsh_winter", Name: "Harsh Winter", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, ProphecyEffect: func(_, _ *Player, _ *Kingdom) {
		// No-op: turn-player context is missing from watch dispatch.
	}})

	// Kind Emperor. Real text: "At the start of your turn, and when
	// you remove the last Sun: Gain an Action to your hand." Both
	// clauses implemented: the activation gain (the player who
	// removed the last Sun, i.e. the AdvanceSun owner, in
	// ProphecyEffect) and the start-of-turn gain (TurnStartEffect,
	// owner = turn player, once activated). "Any Action regardless
	// of cost" is honoured by risingsunGainActionToHand, with the
	// choice approximated there (ActionPlayPriority, then most
	// expensive Action in supply).
	RegisterCard(&Card{ID: "kind_emperor", Name: "Kind Emperor", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, TurnStartEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		_ = risingsunGainActionToHand(owner, opponent, kingdom)
	}, ProphecyEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		_ = risingsunGainActionToHand(owner, opponent, kingdom)
	}})

	// Panic. Real text: "When you play a Treasure, +2 Buys, and when
	// you discard one from play, return it to its pile." Deferred:
	// both clauses need hooks that do not exist — a treasure-play
	// observer for the +2 Buys (PlayTreasureFull is a per-card
	// self-hook), and a landscape discard-from-play/Clean-up hook to
	// return each Treasure discarded from play to its pile
	// (CleanupEffect fires only for in-play cards' own hooks).
	// Activation is recorded only.
	RegisterCard(&Card{ID: "panic", Name: "Panic", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, ProphecyEffect: func(_, _ *Player, _ *Kingdom) {
		// No-op: ongoing Treasure-play rule is not modelled (see above).
	}})

	// Progress. Real text: "When you gain a card, put it onto your
	// deck." Implemented via WatchGainEffect (owner == other ==
	// actor; activation checked in-hook): TopdeckGainedCard
	// moves the just-gained copy onto the deck top from wherever the
	// gain landed it (discard/hand/deck-top/exile/set-aside). This
	// applies on any player's turn, as printed. Deviations:
	// WatchGainEffect passes no gain destination (zone search
	// heuristic in the helper) and fires once per gain call, so a
	// Gain(n>1) topdecks one copy here, not n.
	RegisterCard(&Card{ID: "progress", Name: "Progress", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner != other || owner == nil || kingdom == nil {
			return
		}
		if !risingsunProphecyActivated(kingdom, "progress") {
			return
		}
		_ = TopdeckGainedCard(other, gainedID)
	}, ProphecyEffect: func(_, _ *Player, _ *Kingdom) {
		// Ongoing rule, enforced in WatchGainEffect above.
	}})

	// Rapid Expansion. Real text: "When you gain an Action or
	// Treasure, set it aside, and play it at the start of your next
	// turn." Implemented via WatchGainEffect (set the gained copy
	// aside in the SetAside zone wherever it landed) and
	// TurnStartEffect (play each set-aside Action/Treasure for free
	// at the owner's turn start; see risingsunPlaySetAsideAtTurnStart).
	// Deviations: (1) Player.SetAside is an untagged shared zone — a
	// tagged per-Prophecy queue does not exist, so Action/Treasures
	// set aside by other effects and still present at TurnStart are
	// played too (other effects' DurationEffects run first and
	// reclaim their next-turn cards, but long-lived pooled set-asides
	// e.g. Crypt's Treasures would also be played); (2) WatchGain
	// passes no gain destination (zone-search heuristic) and fires
	// once per gain call, not per copy; (3) start-of-turn ordering
	// vs other start effects is fixed (after DurationEffects).
	RegisterCard(&Card{ID: "rapid_expansion", Name: "Rapid Expansion", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, TurnStartEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		risingsunPlaySetAsideAtTurnStart(owner, opponent, kingdom)
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner != other || owner == nil || kingdom == nil || !IsCard(gainedID) {
			return
		}
		if !risingsunProphecyActivated(kingdom, "rapid_expansion") {
			return
		}
		gained := MustCard(gainedID)
		if !gained.HasType(CardTypeAction) && !gained.HasType(CardTypeTreasure) {
			return
		}
		risingsunSetAsideGained(other, gainedID)
	}, ProphecyEffect: func(_, _ *Player, _ *Kingdom) {
		// Ongoing rule, enforced in WatchGainEffect/TurnStartEffect.
	}})

	// Sickness. Real text: "At the start of your turn, choose one:
	// Gain a Curse onto your deck; or discard 3 cards." Implemented
	// via TurnStartEffect. Wave-5: the choice is
	// ChooseMode("sickness", defaultMode) with modes "discard" and
	// "curse_topdeck" (any other mode falls back to the default).
	// The default is the old heuristic: discard 3 when the hand is
	// larger than the usual 5 (so at least 5 remain to start the
	// turn), otherwise gain a Curse onto the deck; if the Curse pile
	// is empty, discard up to 3 instead (wiki FAQ: either option may
	// be chosen even when impossible — discarding then discards as
	// many as possible). Discard choice uses the mandatory discard
	// priorities.
	RegisterCard(&Card{ID: "sickness", Name: "Sickness", Cost: 0, Types: cardTypes(CardTypeProphecy), SunCost: risingsunSunThreshold2P, TurnStartEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner == nil || kingdom == nil {
			return
		}
		defaultMode := "curse_topdeck"
		if totalInHand(owner) > 5 {
			defaultMode = "discard"
		}
		mode := owner.ChooseMode("sickness", opponent, kingdom, defaultMode)
		if mode != "discard" && mode != "curse_topdeck" {
			mode = defaultMode
		}
		if mode == "discard" {
			_ = risingsunDiscardUpTo(owner, opponent, kingdom, 3)
			return
		}
		if owner.GainToTopDeck(kingdom, "curse", 1) {
			return
		}
		// Curse pile empty: discard as many as possible (up to 3).
		_ = risingsunDiscardUpTo(owner, opponent, kingdom, 3)
	}, ProphecyEffect: func(_, _ *Player, _ *Kingdom) {
		// Ongoing rule, enforced in TurnStartEffect above.
	}})

	// Amass $2, Event. Real text: "If you have no Action cards in
	// play, gain an Action card costing up to $5." Choice via
	// GainUpToCost (BuyPriority, then most expensive).
	RegisterCard(&Card{ID: "amass", Name: "Amass", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if risingsunCountActionsInPlay(owner) > 0 {
			return
		}
		_ = GainUpToCost(owner, opponent, kingdom, 5, GainOptions{Accept: func(c *Card) bool {
			return c.HasType(CardTypeAction)
		}}, GainToDiscard)
	}})

	// Asceticism $2, Event. Real text: "Pay any amount of Coin to
	// trash that many cards from your hand." The landscape buy path
	// has already paid the $2 base cost (EventEffect takes no amount
	// parameter), so the "any amount" is approximated as spending ALL
	// remaining Coins, trashing one card per Coin spent (wiki FAQ:
	// pay an additional $3, trash 3). Trash choices via beneficial
	// priorities.
	RegisterCard(&Card{ID: "asceticism", Name: "Asceticism", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		n := owner.Coins
		if inHand := totalInHand(owner); n > inHand {
			n = inHand
		}
		owner.Coins -= n
		for i := 0; i < n; i++ {
			id := owner.chooseTrashFromHand(opponent, kingdom, true)
			if id == "" || !owner.TrashCardFromHand(kingdom, id, 1) {
				break
			}
		}
	}})

	// Continue $8 Debt, Event. Real text: "Once per turn: Gain a
	// non-Attack Action card costing up to $4. Return to your Action
	// phase and play it. +1 Action and +1 Buy." Approximations: the
	// landscape buy path charges raw Cost in coins only, so the $8
	// Debt is taken here in the effect; "return to your Action phase"
	// has no engine hook, so the gained card (gained to hand) is
	// played immediately via PlayActionFromHand after granting the
	// +1 Action/+1 Buy (the play itself consumes the granted Action,
	// netting the printed "+1 Action" feel of a free play — the real
	// card does not use up an Action play). Once-per-turn is enforced
	// by the landscape buy path's once-per-Event-per-PurchasePhase.
	RegisterCard(&Card{ID: "continue", Name: "Continue", Cost: 0, DebtCost: 8, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Debt += 8
		owner.Actions++
		owner.Buys++
		id := ChooseGainUpToCost(owner, opponent, kingdom, 4, GainOptions{Accept: func(c *Card) bool {
			return c.HasType(CardTypeAction) && !c.HasType(CardTypeAttack)
		}})
		if id == "" || !owner.GainToHand(kingdom, id, 1) {
			return
		}
		_ = owner.PlayActionFromHand(id, opponent, kingdom)
	}})

	// Credit $2, Event. Real text: "Gain an Action or Treasure
	// costing up to $8. +Debt equal to its cost." Debt-cost and
	// Potion-cost cards cannot be gained ("up to $8 Coin" excludes
	// them, and the common picker skips them). Debt is taken only on a
	// successful gain, equal to the gained card's coin cost.
	RegisterCard(&Card{ID: "credit", Name: "Credit", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		id := ChooseGainUpToCost(owner, opponent, kingdom, 8, GainOptions{Accept: func(c *Card) bool {
			return c.HasType(CardTypeAction) || c.HasType(CardTypeTreasure)
		}})
		if id != "" && owner.Gain(kingdom, id, 1) {
			owner.Debt += MustCard(id).Cost
		}
	}})

	// Foresight $2, Event. Real text: "Reveal cards from your deck
	// until revealing an Action. Set it aside and discard the rest.
	// Put it into your hand at end of turn." Approximation: the found
	// Action is put on top of the deck instead of being set aside to
	// the post-Cleanup hand — Cleanup draws 5 from the top, so it
	// lands in the next hand as printed, unless the deck is shuffled
	// first. Non-Actions revealed are discarded. The reveal loop is
	// bounded (reshuffles can re-reveal discarded cards).
	RegisterCard(&Card{ID: "foresight", Name: "Foresight", Cost: 2, Types: cardTypes(CardTypeEvent), EventEffect: func(owner *Player, _ *Player, _ *Kingdom) {
		limit := 2*(len(owner.Deck)+len(owner.Discard)) + 10
		found := ""
		for i := 0; i < limit; i++ {
			id, ok := owner.RemoveTopDeck()
			if !ok {
				break
			}
			if MustCard(id).HasType(CardTypeAction) {
				found = id
				break
			}
			owner.Discard = append(owner.Discard, id)
		}
		if found != "" {
			owner.Deck = append([]string{found}, owner.Deck...)
		}
	}})

	// Gather $7, Event. Real text: "Gain a card costing exactly $3, a
	// card costing exactly $4, and a card costing exactly $5." Gained
	// in that order, none optional; a cost with no available pile is
	// skipped (wiki FAQ). Choice among same-cost piles is the shared
	// gainByExactCost heuristic.
	RegisterCard(&Card{ID: "gather", Name: "Gather", Cost: 7, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, _ *Player, kingdom *Kingdom) {
		for _, cost := range []int{3, 4, 5} {
			if id := gainByExactCost(kingdom, cost); id != "" {
				_ = owner.Gain(kingdom, id, 1)
			}
		}
	}})

	// Kintsugi $3, Event. Real text: "Trash a card from your hand. If
	// you've gained a Gold this game, gain a card costing up to $2
	// more than the trashed card." The engine keeps no gained-this-
	// game history, so the Gold condition is approximated as owning a
	// Gold or having gained one this turn. Trash choice via beneficial
	// priorities; gain via GainUpToCost (debt cards skipped).
	RegisterCard(&Card{ID: "kintsugi", Name: "Kintsugi", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		id := owner.chooseTrashFromHand(opponent, kingdom, true)
		if id == "" || !owner.TrashCardFromHand(kingdom, id, 1) {
			return
		}
		if owner.Cards["gold"] <= 0 && !risingsunHasGainedThisTurn(owner, "gold") {
			return
		}
		_ = GainUpToCost(owner, opponent, kingdom, MustCard(id).Cost+2, GainOptions{}, GainToDiscard)
	}})

	// Practice $3, Event. Real text: "You may play an Action card
	// from your hand twice." Approximation: there is no Action-phase
	// return in the Buy phase, so the priority-chosen Action in hand
	// has its PlayAction invoked twice in place (the card is not moved
	// hand-to-play, mirroring the Daimyo approximation). Choice:
	// first ActionPlayPriority entry held with a true condition.
	RegisterCard(&Card{ID: "practice", Name: "Practice", Cost: 3, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if owner.Priorities == nil {
			return
		}
		for _, priority := range owner.Priorities.ActionPlayPriority {
			id := priority.CardID
			if owner.Hand[id] <= 0 || !IsCard(id) {
				continue
			}
			card := MustCard(id)
			if !card.HasType(CardTypeAction) || card.PlayAction == nil {
				continue
			}
			if priority.Condition == nil || priority.Condition(owner, opponent, kingdom) {
				card.PlayAction(owner, opponent, kingdom)
				card.PlayAction(owner, opponent, kingdom)
				return
			}
		}
	}})

	// Receive Tribute $5, Event. Real text: "If you've gained at
	// least 3 cards this turn, gain up to 3 differently named Action
	// cards you don't have copies of in play." Choice heuristic:
	// most expensive first, ties alphabetical (deterministic);
	// gains stop at 3 or when no candidates remain. GainedThisTurn
	// counts this turn's gains (Event buys are not gains, correctly).
	RegisterCard(&Card{ID: "receive_tribute", Name: "Receive Tribute", Cost: 5, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if len(owner.GainedThisTurn) < 3 {
			return
		}
		inPlay := map[string]bool{}
		for _, id := range owner.CardsInPlay {
			inPlay[id] = true
		}
		candidates := make([]string, 0)
		for _, id := range kingdom.candidateSupplyIDs() {
			if !kingdom.PileAvailable(id) || inPlay[id] || !IsCard(id) {
				continue
			}
			if MustCard(id).HasType(CardTypeAction) {
				candidates = append(candidates, id)
			}
		}
		sort.Slice(candidates, func(i, j int) bool {
			ci, cj := MustCard(candidates[i]), MustCard(candidates[j])
			if ci.Cost != cj.Cost {
				return ci.Cost > cj.Cost
			}
			return candidates[i] < candidates[j]
		})
		gained := 0
		for _, id := range candidates {
			if gained >= 3 {
				break
			}
			if owner.Gain(kingdom, id, 1) {
				gained++
			}
		}
	}})

	// Sea Trade $4, Event. Real text: "+1 Card per Action card you
	// have in play. Trash up to that many cards from your hand."
	// Draw first, then trash (wiki FAQ); "up to" is approximated as
	// always trashing that many when possible (beneficial priorities).
	RegisterCard(&Card{ID: "sea_trade", Name: "Sea Trade", Cost: 4, Types: cardTypes(CardTypeEvent), EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		n := risingsunCountActionsInPlay(owner)
		owner.Draw(n)
		owner.TrashUpToNCardsInHand(opponent, kingdom, n)
	}})
}
