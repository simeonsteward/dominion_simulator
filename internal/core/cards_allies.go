package core

import "sort"

// Allies (2022) — Kingdom cards only. Names, costs, types and texts were
// verified card-by-card against dominionstrategy.miraheze.org (individual
// pages for every card below, plus the Augur/Clash/Fort/Odyssey/Townsfolk/
// Wizard split-pile pages and the set page). The official box contents are
// 31 Kingdom piles: 25 normal piles (250 cards) plus 6 split piles. Split
// piles are registered here as separate cards with their own supply piles
// (documented simplification: paper setup stacks cheaper-on-top with only
// the top card buyable/gainable, and rotation moves the top group to the
// bottom; neither is modelled).
//
// Verified table (Coin cost; all Allies Kingdom cards cost Coin only):
//
//	Normal: Barbarian $5 Action/Attack; Bauble $2 Treasure/Liaison;
//	Broker $4 Action/Liaison; Capital City $5 Action; Carpenter $4 Action;
//	Contract $5 Treasure/Duration/Liaison; Courier $4 Action;
//	Emissary $5 Action/Liaison; Galleria $5 Action;
//	Guildmaster $5 Action/Liaison; Highwayman $5 Action/Duration/Attack;
//	Hunter $5 Action; Importer $3 Action/Duration/Liaison;
//	Innkeeper $4 Action; Marquis $6 Action; Merchant Camp $3 Action;
//	Modify $5 Action; Royal Galley $4 Action/Duration; Sentinel $3 Action;
//	Skirmisher $5 Action/Attack; Specialist $5 Action;
//	Sycophant $2 Action/Liaison; Swap $5 Action; Town $4 Action;
//	Underling $3 Action/Liaison.
//	Augurs (split): Herb Gatherer $3, Acolyte $4, Sorceress $5,
//	Sibyl $6 — all Action/Augur (Sorceress also Attack).
//	Clashes (split): Battle Plan $3 Action/Clash, Archer $4
//	Action/Attack/Clash, Warlord $5 Action/Duration/Attack/Clash,
//	Territory $6 Victory/Clash.
//	Forts (split): Tent $3 Action/Fort, Garrison $4 Action/Duration/Fort,
//	Hill Fort $5 Action/Fort, Stronghold $6 Action/Victory/Duration/Fort.
//	Odysseys (split): Old Map $3 Action/Odyssey, Voyage $4
//	Action/Duration/Odyssey, Sunken Treasure $5 Treasure/Odyssey,
//	Distant Shore $6 Action/Victory/Odyssey.
//	Townsfolk (split): Town Crier $2, Blacksmith $3, Miller $4, Elder $5
//	— all Action/Townsfolk.
//	Wizards (split): Student $3 Action/Wizard/Liaison, Conjurer $4
//	Action/Duration/Wizard, Sorcerer $5 Action/Attack/Wizard, Lich $6
//	Action/Wizard.
//
// Ally landscape cards (the 23 Allies) are registered at the end of
// registerAlliesCards (see registerAlliesLandscapes): the Architects'
// Guild, Band of Nomads, etc. use CardTypeLandmark as a stand-in type
// (there is no Ally type constant in types.go) purely so auto-supply
// skips them (no supply piles, KingdomPileIDs excludes them;
// LandmarkScore is nil, so they score 0). Wave 3 added the favor
// route: PurchasePhase spends exactly 1 favor per FavorEffect
// landscape per phase when Priorities.SpendFavors is set
// (landscapes.go spendFavorEffects, right after the coffers
// conversion) and then calls FavorEffect. Each Ally below sets
// FavorEffect from its wiki text; printed favor costs differ per ally
// (0 to 5, or any number), so where the printed cost is not 1 the
// entry comments document the engine's fixed 1-favor charge (effects
// needing a higher printed cost guard on the pre-spend favor count;
// see alliesFavorPreSpend). Favor gains printed on Kingdom cards
// increment Player.Favors exactly where the wiki text grants them.
// Wave-5B: the eight clearest printed "you may spend..." allies gate
// their FavorEffect on the choice policy (alliesFavorMayDo, MayDo
// default true with a refund of the engine's pre-charge on deny);
// the rest of the inventory is documented at registerAlliesLandscapes.
//
// Engine approximations (effects otherwise follow wiki text):
//   - CardType constants for Liaison, Augur, Clash, Fort, Odyssey,
//     Townsfolk, Wizard and Ally do not exist in types.go, so those
//     secondary types are omitted from Types sets (Attack and Duration
//     ARE used). Liaison is only a flag type in paper Dominion: it
//     grants Favors solely via each card's own printed text, modelled.
//   - Self-hooks and Wave-3 observer (watch) hooks are available
//     (docs/mechanics-hooks.md) and are used where the printed trigger
//     fits: Sycophant on-gain/on-trash Favors, Lich on-trash, Territory
//     on-gain Golds, Merchant Camp/Tent/Student CleanupEffect topdeck
//     (see their entries). "This turn, when you gain..." riders
//     (Galleria, Guildmaster, Skirmisher, Garrison) now use
//     WatchGainEffect with an in-play guard: the watcher scan also
//     visits Hand, so each hook additionally requires the card in
//     CardsInPlay (and, for Garrison, a pending DurationMat entry),
//     requires owner == other (only the owner's own gains trigger),
//     and multiplies by the in-play copy count because the engine
//     dedups watchers to once per unique card ID per event. PlayAction
//     runs while the played card is still in Hand (PlayActionFromHand
//     moves it afterwards).
//   - Split-pile rotation ("You may rotate the Augurs" etc., and Battle
//     Plan's "rotate any Supply pile") cannot be expressed: each split
//     card has its own pile, so the rotate clauses are omitted. Ordered
//     split piles (only the top card available, rotation moving the top
//     group to the bottom) are deferred pending an ordered-pile type;
//     this file keeps the own-pile simplification until that lands.
//   - Duration next-turn effects now use DurationMat + DurationEffect
//     (Highwayman, Warlord, Garrison, Importer, Conjurer, Stronghold)
//     instead of NextTurnCards: the card stays in play across Cleanup
//     and its DurationEffect fires at the start of the next Turn.
//     Opponent-phase restrictions (Highwayman's Treasure suppression,
//     Warlord's play restriction) still need opponent-phase hooks in
//     the shared engine and remain documented omissions.
//   - Sunken Treasure now uses PlayTreasureFull (kingdom-aware) to gain
//     an Action not in play; direct PlayTreasureFromHand calls pass a
//     nil kingdom, so the gain is skipped there (documented).
//   - Importer Setup ("Each player gets +4 Favors", i.e. 5 starting
//     Favors instead of 1) is a game-setup ability, not a play effect.
//     It IS now wired in RunGame setup (game.go grants +4 Favors to
//     each player when an importer pile is in the kingdom), so no
//     caveat remains and it is not faked in Importer's PlayAction.

func init() {
	registerAlliesCards()
}

// alliesEffectiveHand returns the number of cards in p's hand excluding one
// copy of selfID when present. PlayAction runs while the played card is
// still in Hand, whereas in paper Dominion it is already in play; effects
// that count cards in hand (Marquis, Blacksmith, Capital City) use this to
// match the printed count.
func alliesEffectiveHand(p *Player, selfID string) int {
	n := totalInHand(p)
	if p.Hand[selfID] > 0 {
		n--
	}
	return n
}

func alliesSortedHandIDs(p *Player) []string {
	ids := make([]string, 0, len(p.Hand))
	for id, n := range p.Hand {
		if n > 0 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func alliesRemoveFromDiscard(p *Player, cardID string) bool {
	for i := len(p.Discard) - 1; i >= 0; i-- {
		if p.Discard[i] == cardID {
			p.Discard = append(p.Discard[:i], p.Discard[i+1:]...)
			return true
		}
	}
	return false
}

// alliesPlayFree plays cardID for free (no Action is spent) from p's hand
// (fromDiscard=false) or discard pile, invoking its Action/Treasure effect.
func alliesPlayFree(owner, opponent *Player, kingdom *Kingdom, cardID string, fromDiscard bool) bool {
	if cardID == "" || !IsCard(cardID) {
		return false
	}
	card := MustCard(cardID)
	if fromDiscard {
		if !alliesRemoveFromDiscard(owner, cardID) {
			return false
		}
	} else {
		if owner.Hand[cardID] < 1 {
			return false
		}
		owner.Hand[cardID]--
	}
	owner.CardsInPlay = append(owner.CardsInPlay, cardID)
	if card.HasType(CardTypeAction) && card.PlayAction != nil {
		card.PlayAction(owner, opponent, kingdom)
	} else if card.HasType(CardTypeTreasure) {
		// Prefer the kingdom-aware full treasure hook (Sunken Treasure);
		// fall back to the legacy owner-only hook.
		if card.PlayTreasureFull != nil {
			card.PlayTreasureFull(owner, opponent, kingdom, 1)
		} else if card.PlayTreasure != nil {
			card.PlayTreasure(owner, 1)
		}
	}
	return true
}

// alliesPickHandAction returns the first Action in owner's hand by
// ActionPlayPriority (optionally excluding one ID and Duration cards), or
// the highest-cost such Action (ties broken by ID) as a fallback.
func alliesPickHandAction(owner *Player, excludeID string, excludeDuration bool) string {
	for _, priority := range owner.Priorities.ActionPlayPriority {
		id := priority.CardID
		if id == excludeID || owner.Hand[id] < 1 || !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if !card.HasType(CardTypeAction) {
			continue
		}
		if excludeDuration && card.HasType(CardTypeDuration) {
			continue
		}
		return id
	}
	best := ""
	bestCost := -1
	for _, id := range alliesSortedHandIDs(owner) {
		if id == excludeID {
			continue
		}
		card := MustCard(id)
		if !card.HasType(CardTypeAction) {
			continue
		}
		if excludeDuration && card.HasType(CardTypeDuration) {
			continue
		}
		if card.Cost > bestCost {
			best, bestCost = id, card.Cost
		}
	}
	return best
}

// alliesPickHandTreasure returns the first Treasure in owner's hand by
// TreasurePlayPriority, or the highest-cost one as a fallback.
func alliesPickHandTreasure(owner *Player) string {
	for _, priority := range owner.Priorities.TreasurePlayPriority {
		id := priority.CardID
		if owner.Hand[id] > 0 && IsCard(id) && MustCard(id).HasType(CardTypeTreasure) {
			return id
		}
	}
	best := ""
	bestCost := -1
	for _, id := range alliesSortedHandIDs(owner) {
		card := MustCard(id)
		if !card.HasType(CardTypeTreasure) {
			continue
		}
		if card.Cost > bestCost {
			best, bestCost = id, card.Cost
		}
	}
	return best
}

// alliesPickFromDiscard returns the best playable card in owner's discard
// pile: Actions before Treasures, each by play priority, falling back to
// the highest-cost Action/Treasure present.
func alliesPickFromDiscard(owner *Player) string {
	present := map[string]bool{}
	for _, id := range owner.Discard {
		present[id] = true
	}
	for _, priority := range owner.Priorities.ActionPlayPriority {
		id := priority.CardID
		if present[id] && IsCard(id) && MustCard(id).HasType(CardTypeAction) {
			return id
		}
	}
	for _, priority := range owner.Priorities.TreasurePlayPriority {
		id := priority.CardID
		if present[id] && IsCard(id) && MustCard(id).HasType(CardTypeTreasure) {
			return id
		}
	}
	best := ""
	bestCost := -1
	for _, id := range owner.Discard {
		if !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if !card.HasType(CardTypeAction) && !card.HasType(CardTypeTreasure) {
			continue
		}
		if card.Cost > bestCost || (card.Cost == bestCost && id < best) {
			best, bestCost = id, card.Cost
		}
	}
	return best
}

func alliesPickTreasureFromDiscard(owner *Player) string {
	present := map[string]bool{}
	for _, id := range owner.Discard {
		present[id] = true
	}
	for _, priority := range owner.Priorities.TreasurePlayPriority {
		id := priority.CardID
		if present[id] && IsCard(id) && MustCard(id).HasType(CardTypeTreasure) {
			return id
		}
	}
	best := ""
	bestCost := -1
	for _, id := range owner.Discard {
		if !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if !card.HasType(CardTypeTreasure) {
			continue
		}
		if card.Cost > bestCost || (card.Cost == bestCost && id < best) {
			best, bestCost = id, card.Cost
		}
	}
	return best
}

// alliesTrashExcluding picks a card to trash from owner's hand via the
// beneficial trash priorities, avoiding excludeID (usually the card being
// played, which the engine still leaves in Hand during its effect).
func alliesTrashExcluding(owner, opponent *Player, kingdom *Kingdom, excludeID string) string {
	id := owner.chooseTrashFromHand(opponent, kingdom, true)
	if id != "" && id != excludeID {
		return id
	}
	for _, cand := range []string{"curse", "estate", "copper"} {
		if cand != excludeID && owner.Hand[cand] > 0 {
			return cand
		}
	}
	for _, cand := range alliesSortedHandIDs(owner) {
		if cand != excludeID {
			return cand
		}
	}
	return ""
}

// alliesTrashByType picks a card to trash from owner's hand restricted to
// the given types (and not excludeID): trash priorities first, then the
// lowest-cost match (ties broken by ID).
func alliesTrashByType(owner, opponent *Player, kingdom *Kingdom, excludeID string, types ...CardType) string {
	matches := func(id string) bool {
		if id == excludeID || owner.Hand[id] < 1 || !IsCard(id) {
			return false
		}
		card := MustCard(id)
		for _, t := range types {
			if card.HasType(t) {
				return true
			}
		}
		return false
	}
	for _, list := range [][]CardCondition{owner.Priorities.BeneficialTrashPriority, owner.Priorities.TrashPriority} {
		for _, priority := range list {
			if matches(priority.CardID) && priority.Condition(owner, opponent, kingdom) {
				return priority.CardID
			}
		}
	}
	best := ""
	bestCost := -1 << 30
	for _, id := range alliesSortedHandIDs(owner) {
		if !matches(id) {
			continue
		}
		cost := MustCard(id).Cost
		if best == "" || cost < bestCost {
			best, bestCost = id, cost
		}
	}
	return best
}

// allies sharesTypeNow reports whether cards a and b share at least one type
// present in the engine's CardType constants.
func alliesSharesType(a, b *Card) bool {
	for _, t := range []CardType{
		CardTypeAction, CardTypeTreasure, CardTypeVictory, CardTypeReaction,
		CardTypeAttack, CardTypeDuration, CardTypeNight, CardTypeReserve,
		CardTypeTraveller, CardTypeLooter, CardTypeKnight, CardTypeRuins,
		CardTypeShelter, CardTypeFate, CardTypeDoom, CardTypeHeirloom,
		CardTypeHorse, CardTypeShadow,
	} {
		if a.HasType(t) && b.HasType(t) {
			return true
		}
	}
	return false
}

// alliesCheaperSharingTypeCard picks (Barbarian) a supply card costing less
// than limit that shares a type with trashedID: the trashed card's owner's
// buy priorities first, then the most expensive such card available.
func alliesCheaperSharingTypeCard(gainer *Player, chooser *Player, kingdom *Kingdom, trashedID string, limit int) string {
	trashed := MustCard(trashedID)
	for _, priority := range gainer.Priorities.BuyPriority {
		id := priority.CardID
		if !IsCard(id) {
			continue
		}
		card := MustCard(id)
		pile := kingdom.Supply[id]
		if pile == nil || pile.Count <= 0 || card.Cost >= limit || card.PotionCost > 0 || card.DebtCost > 0 {
			continue
		}
		if alliesSharesType(card, trashed) && priority.Condition(gainer, chooser, kingdom) {
			return id
		}
	}
	best := ""
	bestCost := -1
	for id, pile := range kingdom.Supply {
		if pile.Count <= 0 || !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if card.Cost >= limit || card.PotionCost > 0 || card.DebtCost > 0 {
			continue
		}
		if !alliesSharesType(card, trashed) {
			continue
		}
		if card.Cost > bestCost || (card.Cost == bestCost && id < best) {
			best, bestCost = id, card.Cost
		}
	}
	return best
}

// alliesDiscardExcluding discards one card from owner's hand (mandatory
// discard choice), avoiding excludeID while any other card is available.
func alliesDiscardExcluding(owner, opponent *Player, kingdom *Kingdom, excludeID string) bool {
	if totalInHand(owner) == 0 {
		return false
	}
	id := chooseDiscardCard(owner, opponent, kingdom, false)
	if id == excludeID {
		for _, cand := range []string{"curse", "estate", "copper"} {
			if cand != excludeID && owner.Hand[cand] > 0 {
				id = cand
				break
			}
		}
		if id == excludeID {
			for _, cand := range alliesSortedHandIDs(owner) {
				if cand != excludeID {
					id = cand
					break
				}
			}
		}
	}
	if id == "" {
		return false
	}
	return owner.DiscardCardFromHand(id, 1)
}

func alliesHighestCostInHand(p *Player, excludeID string) string {
	best := ""
	bestCost := -1
	for _, id := range alliesSortedHandIDs(p) {
		if id == excludeID || !IsCard(id) {
			continue
		}
		cost := MustCard(id).Cost
		if cost > bestCost {
			best, bestCost = id, cost
		}
	}
	return best
}

// alliesRemoveOneFromPlay removes the first copy of cardID from p's
// CardsInPlay. It reports whether a copy was present.
func alliesRemoveOneFromPlay(p *Player, cardID string) bool {
	for i, id := range p.CardsInPlay {
		if id == cardID {
			p.CardsInPlay = append(p.CardsInPlay[:i], p.CardsInPlay[i+1:]...)
			return true
		}
	}
	return false
}

// alliesRemoveOneFromDurationMat removes the first copy of cardID from p's
// DurationMat (DurationEffects own removing their entry; Turn iterates a
// snapshot, so this is safe mid-iteration).
func alliesRemoveOneFromDurationMat(p *Player, cardID string) bool {
	for i, id := range p.DurationMat {
		if id == cardID {
			p.DurationMat = append(p.DurationMat[:i], p.DurationMat[i+1:]...)
			return true
		}
	}
	return false
}

// alliesTopdeckFromPlay moves one in-play copy of cardID onto the top of
// p's deck (used by CleanupEffects: Merchant Camp, Tent, Student).
// Wave-3 cleanup discards the LIVE CardsInPlay remainder after
// CleanupEffects run, so a copy removed here does not also land in the
// discard pile (docs/mechanics-hooks.md Cleanup order). Note the
// topdecked copy is on the deck front before cleanup's draw-5, so a
// full Turn may immediately draw it back into the next hand.
func alliesTopdeckFromPlay(p *Player, cardID string) {
	alliesRemoveOneFromPlay(p, cardID)
	p.Deck = append([]string{cardID}, p.Deck...)
}

// alliesSkirmisherOpponents records, per Skirmisher player, the
// opponent their Skirmisher was played against (see Skirmisher's
// WatchGainEffect entry for why this file-local map exists).
var alliesSkirmisherOpponents = map[*Player]*Player{}

// alliesOnDurationMat reports whether p's DurationMat holds cardID.
func alliesOnDurationMat(p *Player, cardID string) bool {
	for _, id := range p.DurationMat {
		if id == cardID {
			return true
		}
	}
	return false
}

// alliesEffectiveCoinCost is cardID's Coin cost at gain time: printed
// Cost minus the player's CostReduction (floored at 0). Potion/Debt
// cards return -1 (they do not cost a pure Coin amount; see the
// chooseBuyUpToCost convention and Galleria's FAQ).
func alliesEffectiveCoinCost(p *Player, cardID string) int {
	if !IsCard(cardID) {
		return -1
	}
	card := MustCard(cardID)
	if card.PotionCost > 0 || card.DebtCost > 0 {
		return -1
	}
	cost := card.Cost - p.CostReduction
	if cost < 0 {
		cost = 0
	}
	return cost
}

// alliesLastGained returns the most recent card gained this turn
// (GainedThisTurn tail), or "" when nothing was gained. Ally
// FavorEffects fire in PurchasePhase (before any buys), so this is
// the closest available anchor for printed "when you gain..." ally
// triggers, whose gain happened earlier this turn.
func alliesLastGained(p *Player) string {
	if len(p.GainedThisTurn) == 0 {
		return ""
	}
	return p.GainedThisTurn[len(p.GainedThisTurn)-1]
}

// alliesFavorPreSpend returns the favor count the owner had before
// the engine spent 1 favor to call this FavorEffect (spendFavorEffects
// decrements first; FavorEffects therefore implement printed costs
// against this pre-spend total and no-op when it is below the printed
// cost — the already-spent favor is a documented engine loss).
func alliesFavorPreSpend(owner *Player) int {
	return owner.Favors + 1
}

// alliesFavorMayDo reports the Wave-5B choice-policy decision for a
// FavorEffect's printed "you may spend..." (MayDo with default true,
// so it preserves Wave-4 always-spend behaviour when no MayPriority
// entry names allyID) and applies the refund pattern on deny.
//
// Refund rationale: spendFavorEffects (landscapes.go) decrements
// Favors BEFORE invoking FavorEffect (p.Favors--; fn(...)), so a
// plain early return on deny would waste the one favor the engine
// already charged for an effect the strategy refused to take. On
// deny this helper restores that single engine charge
// (owner.Favors++), making a denied ally net-zero via PurchasePhase,
// the canonical caller. Caveat: a direct FavorEffect call (no engine
// charge preceded it) inflates Favors by 1 on deny — kept contained
// and documented here rather than changing the frozen spend order in
// landscapes.go. Allowed-but-inapplicable effects (printed-cost guard
// or no legal pick) keep the Wave-4 behaviour: the charge stands.
func alliesFavorMayDo(owner, opponent *Player, kingdom *Kingdom, allyID string) bool {
	if owner.MayDo(allyID, opponent, kingdom, true) {
		return true
	}
	owner.Favors++
	return false
}

// alliesGainCheaperNonVictory gains a non-Victory supply card with an
// effective Coin cost strictly below anchorID's: owner's buy
// priorities first, then the most expensive such card (ties by ID).
func alliesGainCheaperNonVictory(owner, opponent *Player, kingdom *Kingdom, anchorID string) bool {
	limit := alliesEffectiveCoinCost(owner, anchorID)
	if kingdom == nil || limit <= 0 {
		return false
	}
	eligible := func(id string) bool {
		card := MustCard(id)
		pile := kingdom.Supply[id]
		cost := alliesEffectiveCoinCost(owner, id)
		return !card.HasType(CardTypeVictory) && pile != nil && pile.Count > 0 &&
			cost >= 0 && cost < limit
	}
	for _, priority := range owner.Priorities.BuyPriority {
		if IsCard(priority.CardID) && eligible(priority.CardID) &&
			(priority.Condition == nil || priority.Condition(owner, opponent, kingdom)) {
			return owner.Gain(kingdom, priority.CardID, 1)
		}
	}
	best := ""
	bestCost := -1
	for id := range kingdom.Supply {
		if !IsCard(id) || !eligible(id) {
			continue
		}
		if cost := alliesEffectiveCoinCost(owner, id); cost > bestCost || (cost == bestCost && id < best) {
			best, bestCost = id, cost
		}
	}
	if best == "" {
		return false
	}
	return owner.Gain(kingdom, best, 1)
}

// alliesTakeRoyalGalleyTarget removes and returns the first SetAside
// entry that is a non-Duration Action (the shape Royal Galley's
// PlayAction set aside), or "" when none matches. SetAside entries
// from other effects are left untouched.
func alliesTakeRoyalGalleyTarget(p *Player) string {
	for i, id := range p.SetAside {
		if !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if card.HasType(CardTypeAction) && !card.HasType(CardTypeDuration) {
			p.SetAside = append(p.SetAside[:i], p.SetAside[i+1:]...)
			return id
		}
	}
	return ""
}

// alliesPickCheaperFromTrash picks a card in the kingdom trash costing
// less than limit (Coin cost only; Potion/Debt cards skipped per the
// chooseBuyUpToCost convention): owner's buy priorities first, then the
// most expensive such card (ties broken by ID for determinism).
func alliesPickCheaperFromTrash(owner, opponent *Player, kingdom *Kingdom, limit int) string {
	if kingdom == nil {
		return ""
	}
	for _, priority := range owner.Priorities.BuyPriority {
		id := priority.CardID
		if !IsCard(id) || kingdom.Trash[id] <= 0 {
			continue
		}
		card := MustCard(id)
		if card.Cost >= limit || card.PotionCost > 0 || card.DebtCost > 0 {
			continue
		}
		if priority.Condition == nil || priority.Condition(owner, opponent, kingdom) {
			return id
		}
	}
	ids := make([]string, 0, len(kingdom.Trash))
	for id, n := range kingdom.Trash {
		if n > 0 && IsCard(id) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	best := ""
	bestCost := -1
	for _, id := range ids {
		card := MustCard(id)
		if card.Cost >= limit || card.PotionCost > 0 || card.DebtCost > 0 {
			continue
		}
		if card.Cost > bestCost {
			best, bestCost = id, card.Cost
		}
	}
	return best
}

// alliesPickSunkenAction picks the Action Sunken Treasure gains: a supply
// Action (pile non-empty) of which the owner has no copy in play. Owner's
// buy priorities first, then the most expensive such Action (ties broken
// by ID for determinism). Potion/Debt Actions are skipped (see
// chooseBuyUpToCost convention).
func alliesPickSunkenAction(owner, opponent *Player, kingdom *Kingdom) string {
	if kingdom == nil {
		return ""
	}
	inPlay := map[string]bool{}
	for _, id := range owner.CardsInPlay {
		inPlay[id] = true
	}
	eligible := func(id string) bool {
		if inPlay[id] || !IsCard(id) {
			return false
		}
		card := MustCard(id)
		pile := kingdom.Supply[id]
		return card.HasType(CardTypeAction) && pile != nil && pile.Count > 0 &&
			card.PotionCost == 0 && card.DebtCost == 0
	}
	for _, priority := range owner.Priorities.BuyPriority {
		if eligible(priority.CardID) &&
			(priority.Condition == nil || priority.Condition(owner, opponent, kingdom)) {
			return priority.CardID
		}
	}
	ids := make([]string, 0, len(kingdom.Supply))
	for id := range kingdom.Supply {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	best := ""
	bestCost := -1
	for _, id := range ids {
		if !eligible(id) {
			continue
		}
		if cost := MustCard(id).Cost; cost > bestCost {
			best, bestCost = id, cost
		}
	}
	return best
}

func registerAlliesCards() {
	// --- Normal piles -----------------------------------------------------

	// Sycophant $2, Action/Liaison: +1 Action. Discard 3 cards; if you
	// discarded at least one, +3 Coin. Below the line ("when you gain or
	// trash this, +2 Favors") now fires via the self OnGain/OnTrash
	// hooks (wiki-verified text); gains/trashes must go through
	// Gain*/TrashCardFromHand (direct zone manipulation bypasses them).
	RegisterCard(&Card{ID: "sycophant", Name: "Sycophant", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		discarded := 0
		for discarded < 3 && alliesDiscardExcluding(owner, opponent, kingdom, "sycophant") {
			discarded++
		}
		if discarded >= 1 {
			owner.Coins += 3
		}
	}, OnGainEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Favors += 2
	}, OnTrashEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Favors += 2
	}})

	// Bauble $2, Treasure/Liaison: choose two different options: +1 Buy;
	// +1 Coin; +1 Favor; this turn, when you gain a card, you may put it
	// onto your deck. No base Coin value. Approx: the engine picks +1 Buy
	// and +1 Coin (the on-gain topdeck option needs an on-gain hook).
	RegisterCard(&Card{ID: "bauble", Name: "Bauble", Cost: 2, Types: cardTypes(CardTypeTreasure), Coin: 0, PlayTreasure: func(owner *Player, quantity int) {
		owner.Buys += quantity
		owner.Coins += quantity
	}})

	// Underling $3, Action/Liaison: +1 Card, +1 Action, +1 Favor.
	RegisterCard(&Card{ID: "underling", Name: "Underling", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		owner.Favors += 1
	}})

	// Merchant Camp $3, Action: +2 Actions, +1 Coin. Below the line
	// ("when you discard this from play, you may put it onto your deck")
	// fires via CleanupEffect (always taken; "may" choice approx).
	// Wave-3 cleanup honors the removal, so the copy is not also
	// discarded (see alliesTopdeckFromPlay).
	RegisterCard(&Card{ID: "merchant_camp", Name: "Merchant Camp", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 2
		owner.Coins += 1
	}, CleanupEffect: func(owner, _ *Player, _ *Kingdom) {
		alliesTopdeckFromPlay(owner, "merchant_camp")
	}})

	// Sentinel $3, Action: look at the top 5 cards of your deck; you may
	// trash up to 2 of them; put the rest back in any order. Approx: trash
	// revealed Curses/Estates/Coppers (up to 2), keep the rest on top in
	// their original order.
	RegisterCard(&Card{ID: "sentinel", Name: "Sentinel", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		revealed := revealTopNCards(owner, 5)
		trashed := 0
		junk := map[string]bool{"curse": true, "estate": true, "copper": true}
		rest := make([]string, 0, len(revealed))
		for _, id := range revealed {
			if trashed < 2 && junk[id] {
				kingdom.AddTrash(id, 1)
				owner.Cards[id]--
				trashed++
			} else {
				rest = append(rest, id)
			}
		}
		for i := len(rest) - 1; i >= 0; i-- {
			owner.Deck = append([]string{rest[i]}, owner.Deck...)
		}
	}})

	// Importer $3, Action/Duration/Liaison: at the start of your next
	// turn, gain a card costing up to $5 (now via DurationMat +
	// DurationEffect). Setup (below the line): each player gets +4
	// Favors — a game-setup ability (5 starting Favors instead of 1),
	// not an on-play grant. Wired in RunGame setup (game.go grants +4
	// Favors per player when an importer pile is in the kingdom); not
	// faked here.
	RegisterCard(&Card{ID: "importer", Name: "Importer", Cost: 3, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.DurationMat = append(owner.DurationMat, "importer")
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		alliesRemoveOneFromDurationMat(owner, "importer")
		if kingdom == nil {
			return
		}
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, 5, false); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})

	// Broker $4, Action/Liaison: trash a card from your hand and choose
	// one: +1 Card, +1 Action, +1 Coin or +1 Favor per $1 it costs (Coin
	// cost only; Potion/Debt parts count for nothing). Approx: the engine
	// chooses +1 Card per $1 (falling back to Coins when nothing can be
	// drawn); the +1 Favor per $1 option is never chosen by this
	// heuristic (Favors are spendable via allies, but no mode choice
	// machinery picks it).
	RegisterCard(&Card{ID: "broker", Name: "Broker", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := alliesTrashExcluding(owner, opponent, kingdom, "broker")
		if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		n := MustCard(trash).Cost
		if n <= 0 {
			return
		}
		if len(owner.Deck)+len(owner.Discard) > 0 {
			owner.Draw(n)
		} else {
			owner.Coins += n
		}
	}})

	// Carpenter $4, Action: if no Supply piles are empty, +1 Action and
	// gain a card costing up to $4; otherwise trash a card from your hand
	// and gain a card costing up to $2 more than it.
	RegisterCard(&Card{ID: "carpenter", Name: "Carpenter", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if emptyPileCount(kingdom) == 0 {
			owner.Actions += 1
			if gain := owner.chooseBuyUpToCost(opponent, kingdom, 4, false); gain != "" {
				_ = owner.Gain(kingdom, gain, 1)
			}
			return
		}
		trash := alliesTrashExcluding(owner, opponent, kingdom, "carpenter")
		if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, MustCard(trash).Cost+2, false); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})

	// Courier $4, Action: +1 Coin. Discard the top card of your deck. Look
	// through your discard pile; you may play an Action or Treasure from
	// it. Approx choice: Actions before Treasures, by play priority.
	RegisterCard(&Card{ID: "courier", Name: "Courier", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 1
		if top, ok := owner.RemoveTopDeck(); ok {
			owner.Discard = append(owner.Discard, top)
		}
		if pick := alliesPickFromDiscard(owner); pick != "" {
			alliesPlayFree(owner, opponent, kingdom, pick, true)
		}
	}})

	// Innkeeper $4, Action: +1 Action. Choose one: +1 Card; or +3 Cards
	// then discard 3 cards; or +5 Cards then discard 6 cards. Approx: the
	// engine picks by deck/hand size (see code).
	RegisterCard(&Card{ID: "innkeeper", Name: "Innkeeper", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		draw, discard := 1, 0
		if len(owner.Deck) >= 5 && totalInHand(owner) >= 4 {
			draw, discard = 5, 6
		} else if len(owner.Deck) >= 3 {
			draw, discard = 3, 3
		}
		owner.Draw(draw)
		for i := 0; i < discard; i++ {
			if !alliesDiscardExcluding(owner, opponent, kingdom, "innkeeper") {
				break
			}
		}
	}})

	// Royal Galley $4, Action/Duration: +1 Card. You may play a
	// non-Duration Action from your hand (for free). Set it aside; at the
	// start of your next turn, play it (again) (wiki-verified text).
	// Wave-3 remodel with the SetAside zone: PlayAction draws 1, plays
	// the chosen non-Duration Action twice now (existing behavior:
	// alliesPlayFree moves it to CardsInPlay and invokes it, then it
	// is invoked once more), appends the target ID to owner.SetAside,
	// and appends this card to DurationMat so it is retained across
	// Cleanup. DurationEffect (next turn start) removes the mat entry,
	// removes the first matching SetAside target, appends it to
	// CardsInPlay and invokes its PlayAction once more.
	// Bookkeeping limitation (documented): the set-aside target was
	// already moved to CardsInPlay this turn, so it is also discarded
	// at this turn's Cleanup; the SetAside entry then replays the same
	// physical copy next turn, and that turn's Cleanup discards it
	// again — the discard pile gains a duplicate entry for one owned
	// copy (Cards ownership is unchanged). DurationEffect has no
	// target parameter, so with several Royal Galleys the targets are
	// consumed FIFO from SetAside (first non-Duration Action entry).
	RegisterCard(&Card{ID: "royal_galley", Name: "Royal Galley", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		pick := alliesPickHandAction(owner, "royal_galley", true)
		if pick == "" {
			return
		}
		if !alliesPlayFree(owner, opponent, kingdom, pick, false) {
			return
		}
		if card := MustCard(pick); card.PlayAction != nil {
			card.PlayAction(owner, opponent, kingdom)
		}
		owner.SetAside = append(owner.SetAside, pick)
		owner.DurationMat = append(owner.DurationMat, "royal_galley")
	}, DurationEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		alliesRemoveOneFromDurationMat(owner, "royal_galley")
		target := alliesTakeRoyalGalleyTarget(owner)
		if target == "" {
			return
		}
		owner.CardsInPlay = append(owner.CardsInPlay, target)
		if card := MustCard(target); card.PlayAction != nil {
			card.PlayAction(owner, opponent, kingdom)
		}
	}})

	// Town $4, Action: choose one: +1 Card and +2 Actions; or +1 Buy and
	// +2 Coin. Approx: the cantrip mode while Actions remain, else the
	// money mode.
	RegisterCard(&Card{ID: "town", Name: "Town", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		if owner.Actions >= 1 && len(owner.Deck)+len(owner.Discard) > 0 {
			owner.Draw(1)
			owner.Actions += 2
			return
		}
		owner.Buys += 1
		owner.Coins += 2
	}})

	// Barbarian $5, Action/Attack: +2 Coin. Each other player trashes the
	// top card of their deck. If it costs $3 or more they gain a cheaper
	// card sharing a type with it; otherwise they gain a Curse (including
	// when they trash nothing). Shared-type checks use the engine's
	// available CardTypes (Liaison and the split-group types are not
	// modelled as types).
	RegisterCard(&Card{ID: "barbarian", Name: "Barbarian", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		top, ok := opponent.RemoveTopDeck()
		if !ok {
			_ = opponent.Gain(kingdom, "curse", 1)
			return
		}
		kingdom.AddTrash(top, 1)
		opponent.Cards[top]--
		if MustCard(top).Cost >= 3 {
			if gain := alliesCheaperSharingTypeCard(opponent, owner, kingdom, top, MustCard(top).Cost); gain != "" {
				_ = opponent.Gain(kingdom, gain, 1)
			}
			return
		}
		_ = opponent.Gain(kingdom, "curse", 1)
	}})

	// Capital City $5, Action: +1 Card, +2 Actions. You may discard 2
	// cards for +2 Coin. You may pay 2 Coin for +2 Cards. (In that order;
	// the discard coin can fund the payment.)
	RegisterCard(&Card{ID: "capital_city", Name: "Capital City", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 2
		if alliesEffectiveHand(owner, "capital_city") >= 2 {
			discarded := 0
			for discarded < 2 && alliesDiscardExcluding(owner, opponent, kingdom, "capital_city") {
				discarded++
			}
			if discarded == 2 {
				owner.Coins += 2
			}
		}
		if owner.Coins >= 2 {
			owner.Coins -= 2
			owner.Draw(2)
		}
	}})

	// Contract $5, Treasure/Duration/Liaison: +2 Coin, +1 Favor. You may
	// set aside an Action from your hand to play it at the start of your
	// next turn. Approx: the set-aside Action is put on top of the deck
	// (so it survives Cleanup) and +1 Action is queued for next turn; the
	// engine has no set-aside-to-next-turn play queue.
	RegisterCard(&Card{ID: "contract", Name: "Contract", Cost: 5, Types: cardTypes(CardTypeTreasure, CardTypeDuration), Coin: 2, PlayTreasure: func(owner *Player, quantity int) {
		for i := 0; i < quantity; i++ {
			owner.Coins += 2
			owner.Favors += 1
			if pick := alliesPickHandAction(owner, "contract", false); pick != "" {
				_ = owner.TopDeckFromHand(pick, 1)
				owner.NextTurnActions += 1
			}
		}
	}})

	// Emissary $5, Action/Liaison: +3 Cards. If this made you shuffle (at
	// least one card), +1 Action and +2 Favors.
	RegisterCard(&Card{ID: "emissary", Name: "Emissary", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		shuffled := len(owner.Deck) < 3 && len(owner.Discard) > 0
		owner.Draw(3)
		if shuffled {
			owner.Actions += 1
			owner.Favors += 2
		}
	}})

	// Galleria $5, Action: +3 Coin. This turn, when you gain a card
	// costing $3 or $4, +1 Buy (wiki-verified text). The rider is an
	// observer effect, now WatchGainEffect with guards: only the
	// owner's own gains (owner == other), only while a Galleria copy
	// is in CardsInPlay (the watcher scan also visits Hand), cost is
	// the effective Coin cost at gain time (CostReduction applied;
	// Potion/Debt cards excluded per FAQ). The engine dedups watchers
	// to once per card ID, so the Buy is multiplied by the in-play
	// Galleria count (paper: each copy triggers). FAQ edge omitted:
	// a gain that itself causes a Galleria to be played does not
	// retroactively trigger it here (it was not yet in play).
	RegisterCard(&Card{ID: "galleria", Name: "Galleria", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 3
	}, WatchGainEffect: func(owner, other *Player, _ *Kingdom, gainedID string) {
		if owner == nil || other == nil || owner != other {
			return
		}
		copies := countInPlay(owner, "galleria")
		if copies == 0 {
			return
		}
		if cost := alliesEffectiveCoinCost(owner, gainedID); cost == 3 || cost == 4 {
			owner.Buys += copies
		}
	}})

	// Guildmaster $5, Action/Liaison: +3 Coin. This turn, when you gain a
	// card, +1 Favor (wiki-verified text). Now WatchGainEffect with the
	// same guards as Galleria (own gains only, in-play copies only,
	// multiplied by the in-play Guildmaster count).
	RegisterCard(&Card{ID: "guildmaster", Name: "Guildmaster", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 3
	}, WatchGainEffect: func(owner, other *Player, _ *Kingdom, _ string) {
		if owner == nil || other == nil || owner != other {
			return
		}
		owner.Favors += countInPlay(owner, "guildmaster")
	}})

	// Highwayman $5, Action/Duration/Attack: at the start of your next
	// turn, discard this from play and +3 Cards. Until then, the first
	// Treasure each other player plays each turn does nothing
	// (wiki-verified text). Now remodelled with DurationMat +
	// DurationEffect (replacing NextTurnCards): DurationEffect discards
	// this from play first, then draws 3 (FAQ order matters). The
	// Treasure-suppression attack needs an opponent-phase hook in
	// PlayTreasureFromHand (shared engine) and remains omitted.
	RegisterCard(&Card{ID: "highwayman", Name: "Highwayman", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration, CardTypeAttack), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.DurationMat = append(owner.DurationMat, "highwayman")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		alliesRemoveOneFromDurationMat(owner, "highwayman")
		if alliesRemoveOneFromPlay(owner, "highwayman") {
			owner.Discard = append(owner.Discard, "highwayman")
		}
		owner.Draw(3)
	}})

	// Hunter $5, Action: +1 Action. Reveal the top 3 cards of your deck.
	// From those cards, put an Action, a Treasure, and a Victory card
	// into your hand (in that order). Discard the rest.
	RegisterCard(&Card{ID: "hunter", Name: "Hunter", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		revealed := revealTopNCards(owner, 3)
		used := make([]bool, len(revealed))
		for _, want := range []CardType{CardTypeAction, CardTypeTreasure, CardTypeVictory} {
			for i, id := range revealed {
				if !used[i] && MustCard(id).HasType(want) {
					used[i] = true
					owner.Hand[id]++
					break
				}
			}
		}
		for i, id := range revealed {
			if !used[i] {
				owner.Discard = append(owner.Discard, id)
			}
		}
	}})

	// Modify $5, Action: trash a card from your hand. Choose one: +1 Card
	// and +1 Action; or gain a card costing up to $2 more than the trashed
	// card. Approx: the gain mode when a trashed card costing $2+ has a
	// gainable candidate, else the cantrip mode.
	RegisterCard(&Card{ID: "modify", Name: "Modify", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		trash := alliesTrashExcluding(owner, opponent, kingdom, "modify")
		if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		cost := MustCard(trash).Cost
		if cost >= 2 {
			if gain := owner.chooseBuyUpToCost(opponent, kingdom, cost+2, false); gain != "" {
				_ = owner.Gain(kingdom, gain, 1)
				return
			}
		}
		owner.Draw(1)
		owner.Actions += 1
	}})

	// Skirmisher $5, Action/Attack: +1 Card, +1 Action, +1 Coin. This
	// turn, when you gain an Attack card, each other player discards down
	// to 3 cards in hand (wiki-verified text). Now WatchGainEffect with
	// guards: only the owner's own gains of Attack cards while a
	// Skirmisher copy is in CardsInPlay (Attack detection uses the
	// CardTypeAttack type; base-set attacks registered without it do
	// not trigger). The opponent part is guarded
	// by AttackBlocked (the owner-gain trigger itself is unaffected);
	// per FAQ a Moat revealed when Skirmisher was played would stop
	// the later attack, which AttackBlocked's Moat-in-hand check only
	// approximates. Victim discovery: WatchGainEffect receives only
	// (watcher, actor, kingdom) and Kingdom has no player list, so
	// PlayAction records the opponent it was played against in
	// alliesSkirmisherOpponents (file-local map keyed by the owner
	// *Player; the 2-player engine has exactly one other player, and
	// the entry is overwritten each time that player plays
	// Skirmisher). Gains by a player who put Skirmisher in play
	// without going through PlayAction (direct CardsInPlay setup in
	// tests) have no recorded victim and do not attack.
	RegisterCard(&Card{ID: "skirmisher", Name: "Skirmisher", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, _ *Kingdom) {
		if opponent != nil && opponent != owner {
			alliesSkirmisherOpponents[owner] = opponent
		}
		owner.Draw(1)
		owner.Actions += 1
		owner.Coins += 1
	}, WatchGainEffect: func(owner, other *Player, kingdom *Kingdom, gainedID string) {
		if owner == nil || other == nil || owner != other || !IsCard(gainedID) {
			return
		}
		if countInPlay(owner, "skirmisher") == 0 || !MustCard(gainedID).HasType(CardTypeAttack) {
			return
		}
		victim := alliesSkirmisherOpponents[owner]
		if victim == nil || victim == owner || AttackBlocked(victim) {
			return
		}
		_ = discardDownTo(victim, owner, kingdom, 3)
	}})

	// Specialist $5, Action: you may play an Action or Treasure from your
	// hand (for free). Choose one: play it again; or gain a copy of it.
	// Approx: Actions (by play priority) are preferred and replayed;
	// Treasures are played then a copy is gained.
	RegisterCard(&Card{ID: "specialist", Name: "Specialist", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		pick := alliesPickHandAction(owner, "specialist", false)
		if pick != "" {
			if !alliesPlayFree(owner, opponent, kingdom, pick, false) {
				return
			}
			if card := MustCard(pick); card.PlayAction != nil {
				card.PlayAction(owner, opponent, kingdom)
			}
			return
		}
		pick = alliesPickHandTreasure(owner)
		if pick == "" {
			return
		}
		if alliesPlayFree(owner, opponent, kingdom, pick, false) {
			_ = owner.Gain(kingdom, pick, 1)
		}
	}})

	// Swap $5, Action: +1 Card, +1 Action. You may return an Action from
	// your hand to its pile, to gain to your hand a different Action card
	// costing up to $5. Approx: the cheapest other Action in hand is
	// returned (its supply pile gains a copy back) when a different
	// gainable Action exists; the paper restriction against gaining from
	// a split pile you just returned to is not modelled (own piles).
	RegisterCard(&Card{ID: "swap", Name: "Swap", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		// Cheapest returnable Action in hand (excluding Swap itself).
		ret := ""
		retCost := -1 << 30
		for _, id := range alliesSortedHandIDs(owner) {
			if id == "swap" {
				continue
			}
			card := MustCard(id)
			if card.HasType(CardTypeAction) && (ret == "" || card.Cost < retCost) {
				ret, retCost = id, card.Cost
			}
		}
		if ret == "" {
			return
		}
		gain := ""
		for _, priority := range owner.Priorities.BuyPriority {
			id := priority.CardID
			if id == ret || !IsCard(id) {
				continue
			}
			card := MustCard(id)
			pile := kingdom.Supply[id]
			if pile == nil || pile.Count <= 0 || !card.HasType(CardTypeAction) || card.Cost > 5 || card.PotionCost > 0 || card.DebtCost > 0 {
				continue
			}
			if priority.Condition(owner, opponent, kingdom) {
				gain = id
				break
			}
		}
		if gain == "" {
			// Fallback: most expensive gainable different Action up to $5.
			bestCost := -1
			for id, pile := range kingdom.Supply {
				if pile.Count <= 0 || id == ret || !IsCard(id) {
					continue
				}
				card := MustCard(id)
				if !card.HasType(CardTypeAction) || card.Cost > 5 || card.PotionCost > 0 || card.DebtCost > 0 {
					continue
				}
				if card.Cost > bestCost || (card.Cost == bestCost && id < gain) {
					gain, bestCost = id, card.Cost
				}
			}
		}
		if gain == "" {
			return
		}
		owner.Hand[ret]--
		owner.Cards[ret]--
		if pile := kingdom.Supply[ret]; pile != nil {
			pile.Count++
		} else {
			kingdom.Supply[ret] = &SupplyPile{CardID: ret, Count: 1}
		}
		_ = owner.GainToHand(kingdom, gain, 1)
	}})

	// Marquis $6, Action: +1 Buy. +1 Card per card in your hand. Discard
	// down to 10 cards in hand.
	RegisterCard(&Card{ID: "marquis", Name: "Marquis", Cost: 6, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 1
		owner.Draw(alliesEffectiveHand(owner, "marquis"))
		for alliesEffectiveHand(owner, "marquis") > 10 {
			if !alliesDiscardExcluding(owner, opponent, kingdom, "marquis") {
				break
			}
		}
	}})

	// --- Split piles ------------------------------------------------------
	// Each card below has its own supply pile (documented simplification);
	// rotation clauses are omitted per card where printed.

	// Herb Gatherer $3, Action/Augur: +1 Buy. Put your deck into your
	// discard pile. Look through it and you may play a Treasure from it.
	// You may rotate the Augurs (omitted: own piles).
	RegisterCard(&Card{ID: "herb_gatherer", Name: "Herb Gatherer", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Buys += 1
		owner.Discard = append(owner.Discard, owner.Deck...)
		owner.Deck = nil
		if pick := alliesPickTreasureFromDiscard(owner); pick != "" {
			alliesPlayFree(owner, opponent, kingdom, pick, true)
		}
	}})

	// Acolyte $4, Action/Augur: you may trash an Action or Victory card
	// from your hand to gain a Gold. You may trash this to gain an Augur
	// (the top Augur in paper play; approx: buy-priority Augur, else the
	// cheapest available Augur pile).
	RegisterCard(&Card{ID: "acolyte", Name: "Acolyte", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if trash := alliesTrashByType(owner, opponent, kingdom, "acolyte", CardTypeAction, CardTypeVictory); trash != "" {
			if owner.TrashCardFromHand(kingdom, trash, 1) {
				_ = owner.Gain(kingdom, "gold", 1)
			}
		}
		if owner.Hand["acolyte"] > 0 {
			augurs := []string{"herb_gatherer", "acolyte", "sorceress", "sibyl"}
			gain := ""
			for _, priority := range owner.Priorities.BuyPriority {
				for _, id := range augurs {
					if priority.CardID == id {
						if pile := kingdom.Supply[id]; pile != nil && pile.Count > 0 {
							gain = id
						}
					}
				}
				if gain != "" {
					break
				}
			}
			if gain == "" {
				for _, id := range augurs {
					if pile := kingdom.Supply[id]; pile != nil && pile.Count > 0 {
						gain = id
						break
					}
				}
			}
			if gain != "" && owner.TrashCardFromHand(kingdom, "acolyte", 1) {
				_ = owner.Gain(kingdom, gain, 1)
			}
		}
	}})

	// Sorceress $5, Action/Attack/Augur: +1 Action. Name a card. Reveal
	// the top card of your deck and put it into your hand. If it's the
	// named card, each other player gains a Curse. Approx: names the
	// owner's most common card.
	RegisterCard(&Card{ID: "sorceress", Name: "Sorceress", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		guess := mostCommonCard(owner)
		top, ok := owner.RemoveTopDeck()
		if !ok {
			return
		}
		owner.Hand[top]++
		if top == guess {
			_ = opponent.Gain(kingdom, "curse", 1)
		}
	}})

	// Sibyl $6, Action/Augur: +4 Cards, +1 Action. Put a card from your
	// hand on top of your deck, and another on the bottom.
	RegisterCard(&Card{ID: "sibyl", Name: "Sibyl", Cost: 6, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(4)
		owner.Actions += 1
		top := chooseDiscardCard(owner, opponent, kingdom, false)
		if top != "" {
			_ = owner.TopDeckFromHand(top, 1)
		}
		if bottom := chooseDiscardCard(owner, opponent, kingdom, false); bottom != "" && owner.Hand[bottom] > 0 {
			owner.Hand[bottom]--
			owner.Deck = append(owner.Deck, bottom)
		}
	}})

	// Battle Plan $3, Action/Clash: +1 Card, +1 Action. You may reveal an
	// Attack card from your hand for +1 Card. You may rotate any Supply
	// pile (omitted: own piles, no rotation).
	RegisterCard(&Card{ID: "battle_plan", Name: "Battle Plan", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		for id, n := range owner.Hand {
			if n > 0 && IsCard(id) && MustCard(id).HasType(CardTypeAttack) {
				owner.Draw(1)
				break
			}
		}
	}})

	// Archer $4, Action/Attack/Clash: +2 Coin. Each other player with 5+
	// cards in hand reveals all but one and discards one you choose.
	// Approx: the opponent keeps their top action/treasure priority card
	// (else their most expensive card); you discard their most expensive
	// other card.
	RegisterCard(&Card{ID: "archer", Name: "Archer", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		if totalInHand(opponent) < 5 {
			return
		}
		keep := ""
		for _, priority := range opponent.Priorities.ActionPlayPriority {
			if opponent.Hand[priority.CardID] > 0 {
				keep = priority.CardID
				break
			}
		}
		if keep == "" {
			for _, priority := range opponent.Priorities.TreasurePlayPriority {
				if opponent.Hand[priority.CardID] > 0 {
					keep = priority.CardID
					break
				}
			}
		}
		if keep == "" {
			keep = alliesHighestCostInHand(opponent, "")
		}
		if discard := alliesHighestCostInHand(opponent, keep); discard != "" {
			_ = opponent.DiscardCardFromHand(discard, 1)
		}
		_ = kingdom
	}})

	// Warlord $5, Action/Duration/Attack/Clash: +1 Action. At the start
	// of your next turn, +2 Cards. Until then, other players can't play
	// an Action from their hand that they have 2+ copies of in play
	// (wiki-verified text). Now remodelled with DurationMat +
	// DurationEffect (replacing NextTurnCards); the play restriction
	// needs an opponent-phase hook in ActionPhase (shared engine) and
	// remains omitted.
	RegisterCard(&Card{ID: "warlord", Name: "Warlord", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeDuration, CardTypeAttack), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		owner.DurationMat = append(owner.DurationMat, "warlord")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		alliesRemoveOneFromDurationMat(owner, "warlord")
		owner.Draw(2)
	}})

	// Territory $6, Victory/Clash: worth 1 VP per differently named
	// Victory card you have, AND below the line ("when you gain this,
	// gain a Gold per empty Supply pile") — wiki-verified: BOTH parts
	// are printed (scoring above the line, on-gain below it). The
	// on-gain part now fires via the self OnGainEffect (empty piles
	// counted after this Territory was removed from its pile, so a
	// Territory emptying the Clashes pile counts, per FAQ).
	RegisterCard(&Card{ID: "territory", Name: "Territory", Cost: 6, Types: cardTypes(CardTypeVictory), Points: func(owner *Player) int {
		distinct := 0
		for id, n := range owner.Cards {
			if n > 0 && IsCard(id) && MustCard(id).HasType(CardTypeVictory) {
				distinct++
			}
		}
		return distinct
	}, OnGainEffect: func(owner, _ *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		for n := emptyPileCount(kingdom); n > 0; n-- {
			if !owner.Gain(kingdom, "gold", 1) {
				break
			}
		}
	}})

	// Tent $3, Action/Fort: +2 Coin. You may rotate the Forts (omitted:
	// own piles). Below the line ("when you discard this from play, you
	// may put it onto your deck") fires via CleanupEffect (always
	// taken; "may" choice approx; see alliesTopdeckFromPlay).
	RegisterCard(&Card{ID: "tent", Name: "Tent", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
	}, CleanupEffect: func(owner, _ *Player, _ *Kingdom) {
		alliesTopdeckFromPlay(owner, "tent")
	}})

	// Garrison $4, Action/Duration/Fort: +2 Coin. This turn, when you
	// gain a card, add a token here. At the start of your next turn,
	// remove them for +1 Card each (wiki-verified text; NOT VP — the
	// tokens are spent drawing cards next turn). Implemented with
	// WatchGainEffect plus the per-player NextTurnCards queue as the
	// token counter: each gain while a Garrison copy is in play with a
	// pending DurationMat entry queues one draw per in-play copy
	// (multiplied because the watcher engine dedups to once per ID;
	// Throne Room-style double plays each append a DurationMat entry
	// and count separately). Turn applies NextTurnCards at the next
	// turn start before DurationEffects, matching "remove them for
	// +1 Card each" timing; DurationEffect then only removes the mat
	// entry (the card is discarded at that turn's Cleanup like other
	// durations here). Limitations: gains made by other players'
	// DurationEffects at next turn start may still queue a token
	// (snapshot order; the Garrison entry may not be removed yet),
	// and a Garrison with no tokens is still retained across Cleanup
	// (paper discards it in Clean-up when it has no tokens).
	RegisterCard(&Card{ID: "garrison", Name: "Garrison", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += 2
		owner.DurationMat = append(owner.DurationMat, "garrison")
	}, WatchGainEffect: func(owner, other *Player, _ *Kingdom, _ string) {
		if owner == nil || other == nil || owner != other {
			return
		}
		if copies := countInPlay(owner, "garrison"); copies > 0 && alliesOnDurationMat(owner, "garrison") {
			owner.NextTurnCards += copies
		}
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		alliesRemoveOneFromDurationMat(owner, "garrison")
	}})

	// Hill Fort $5, Action/Fort: gain a card costing up to $4. Choose one:
	// put it into your hand; or +1 Card and +1 Action. Approx: Actions go
	// to hand (playable now); other gains stay in the discard pile with
	// the +1 Card/+1 Action.
	RegisterCard(&Card{ID: "hill_fort", Name: "Hill Fort", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		gain := owner.chooseBuyUpToCost(opponent, kingdom, 4, false)
		if gain == "" {
			return
		}
		if MustCard(gain).HasType(CardTypeAction) {
			_ = owner.GainToHand(kingdom, gain, 1)
			return
		}
		_ = owner.Gain(kingdom, gain, 1)
		owner.Draw(1)
		owner.Actions += 1
	}})

	// Stronghold $6, Action/Victory/Duration/Fort, 2 VP: choose one: +3
	// Coin; or at the start of your next turn, +3 Cards. Approx choice:
	// +3 Coin with a big hand (>=6, spend now), else the next-turn
	// cards — now via DurationMat + DurationEffect (replacing
	// NextTurnCards), so the played copy stays in play until that
	// turn's Clean-up, as printed (FAQ).
	RegisterCard(&Card{ID: "stronghold", Name: "Stronghold", Cost: 6, Types: cardTypes(CardTypeAction, CardTypeVictory, CardTypeDuration), Points: func(*Player) int { return 2 }, PlayAction: func(owner, _ *Player, _ *Kingdom) {
		if totalInHand(owner) >= 6 {
			owner.Coins += 3
			return
		}
		owner.DurationMat = append(owner.DurationMat, "stronghold")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		alliesRemoveOneFromDurationMat(owner, "stronghold")
		owner.Draw(3)
	}})

	// Old Map $3, Action/Odyssey: +1 Card, +1 Action. Discard a card.
	// +1 Card. You may rotate the Odysseys (omitted: own piles).
	RegisterCard(&Card{ID: "old_map", Name: "Old Map", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		_ = alliesDiscardExcluding(owner, opponent, kingdom, "old_map")
		owner.Draw(1)
	}})

	// Voyage $4, Action/Duration/Odyssey: +1 Action. Take an extra turn
	// after this one (but not a 3rd turn in a row), during which you can
	// only play 3 cards from your hand. Approx: +1 Action only now; the
	// extra turn and its play limit need turn-loop hooks the engine does
	// not expose to card effects.
	RegisterCard(&Card{ID: "voyage", Name: "Voyage", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
	}})

	// Sunken Treasure $5, Treasure/Odyssey: gain an Action card you
	// don't have a copy of in play. No Coin value, no cost limit
	// (wiki-verified text). Now implemented via PlayTreasureFull
	// (kingdom-aware) using alliesPickSunkenAction; direct
	// PlayTreasureFromHand calls pass a nil kingdom, so the gain is
	// skipped there (documented limitation of that call site).
	RegisterCard(&Card{ID: "sunken_treasure", Name: "Sunken Treasure", Cost: 5, Types: cardTypes(CardTypeTreasure), Coin: 0, PlayTreasureFull: func(owner, opponent *Player, kingdom *Kingdom, quantity int) {
		if kingdom == nil {
			return
		}
		for i := 0; i < quantity; i++ {
			if pick := alliesPickSunkenAction(owner, opponent, kingdom); pick != "" {
				_ = owner.Gain(kingdom, pick, 1)
			}
		}
	}})

	// Distant Shore $6, Action/Victory/Odyssey, 2 VP: +2 Cards, +1 Action.
	// Gain an Estate.
	RegisterCard(&Card{ID: "distant_shore", Name: "Distant Shore", Cost: 6, Types: cardTypes(CardTypeAction, CardTypeVictory), Points: func(*Player) int { return 2 }, PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		owner.Draw(2)
		owner.Actions += 1
		_ = owner.Gain(kingdom, "estate", 1)
	}})

	// Town Crier $2, Action/Townsfolk: choose one: +2 Coin; or gain a
	// Silver; or +1 Card and +1 Action. You may rotate the Townsfolk
	// (omitted: own piles). Approx: the cantrip mode while an Action
	// remains to spend on it, else +2 Coin.
	RegisterCard(&Card{ID: "town_crier", Name: "Town Crier", Cost: 2, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, kingdom *Kingdom) {
		if owner.Actions >= 1 && len(owner.Deck)+len(owner.Discard) > 0 {
			owner.Draw(1)
			owner.Actions += 1
			return
		}
		owner.Coins += 2
		_ = kingdom
	}})

	// Blacksmith $3, Action/Townsfolk: choose one: draw until you have 6
	// cards in hand; or +2 Cards; or +1 Card and +1 Action. Approx: draw
	// to 6 with a hand of 4 or fewer (effective hand, excluding the
	// Blacksmith itself), else +1 Card/+1 Action.
	RegisterCard(&Card{ID: "blacksmith", Name: "Blacksmith", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		hand := alliesEffectiveHand(owner, "blacksmith")
		if hand <= 4 {
			owner.Draw(6 - hand)
			return
		}
		owner.Draw(1)
		owner.Actions += 1
	}})

	// Miller $4, Action/Townsfolk: +1 Action. Look at the top 4 cards of
	// your deck. Put one into your hand and discard the rest. Approx pick:
	// best Action by play priority, else best Treasure, else most
	// expensive revealed card.
	RegisterCard(&Card{ID: "miller", Name: "Miller", Cost: 4, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Actions += 1
		revealed := revealTopNCards(owner, 4)
		if len(revealed) == 0 {
			return
		}
		present := map[string]int{}
		for i, id := range revealed {
			present[id] = i
		}
		pickIdx := -1
		for _, priority := range owner.Priorities.ActionPlayPriority {
			if idx, ok := present[priority.CardID]; ok && MustCard(priority.CardID).HasType(CardTypeAction) {
				pickIdx = idx
				break
			}
		}
		if pickIdx < 0 {
			for _, priority := range owner.Priorities.TreasurePlayPriority {
				if idx, ok := present[priority.CardID]; ok && MustCard(priority.CardID).HasType(CardTypeTreasure) {
					pickIdx = idx
					break
				}
			}
		}
		if pickIdx < 0 {
			bestCost := -1
			for i, id := range revealed {
				if cost := MustCard(id).Cost; cost > bestCost {
					pickIdx, bestCost = i, cost
				}
			}
		}
		for i, id := range revealed {
			if i == pickIdx {
				owner.Hand[id]++
			} else {
				owner.Discard = append(owner.Discard, id)
			}
		}
	}})

	// Elder $5, Action/Townsfolk: +2 Coin. You may play an Action card
	// from your hand (for free). When it gives you a choice of abilities
	// ("choose") this turn, you may choose an extra (different) option.
	// Approx: the free play is modelled; the extra-choice rider is
	// omitted (engine choices are folded heuristics with no
	// choice-resolution hook to add an option to).
	RegisterCard(&Card{ID: "elder", Name: "Elder", Cost: 5, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Coins += 2
		if pick := alliesPickHandAction(owner, "elder", false); pick != "" {
			alliesPlayFree(owner, opponent, kingdom, pick, false)
		}
	}})

	// Student $3, Action/Wizard/Liaison: +1 Action. You may rotate the
	// Wizards (omitted: own piles). Trash a card from your hand. If it's
	// a Treasure, +1 Favor and put this onto your deck (wiki-verified).
	// Approx: trashes a Treasure when one is held (else the worst card by
	// trash priority) and grants the Favor. The self-topdeck is modelled
	// at Cleanup via CleanupEffect (always taken) instead of
	// immediately during play: PlayAction runs before
	// PlayActionFromHand moves the played card Hand->CardsInPlay, so an
	// immediate self-topdeck cannot be expressed cleanly, and the engine
	// has no storage for "Treasure was trashed this play" to condition
	// the CleanupEffect on. Consequences (documented): the topdeck is
	// late (not redraw-able this turn), and it fires even when a
	// non-Treasure was trashed (real Student would stay in play and be
	// discarded normally).
	RegisterCard(&Card{ID: "student", Name: "Student", Cost: 3, Types: cardTypes(CardTypeAction), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Actions += 1
		trash := ""
		// Prefer trashing a Treasure (cheapest first via priorities).
		for _, priority := range owner.Priorities.TreasurePlayPriority {
			id := priority.CardID
			if id != "student" && owner.Hand[id] > 0 && IsCard(id) && MustCard(id).HasType(CardTypeTreasure) {
				trash = id
				break
			}
		}
		if trash == "" {
			for _, id := range alliesSortedHandIDs(owner) {
				if id != "student" && MustCard(id).HasType(CardTypeTreasure) {
					trash = id
					break
				}
			}
		}
		if trash == "" {
			trash = alliesTrashExcluding(owner, opponent, kingdom, "student")
		}
		if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		if MustCard(trash).HasType(CardTypeTreasure) {
			owner.Favors += 1
		}
	}, CleanupEffect: func(owner, _ *Player, _ *Kingdom) {
		alliesTopdeckFromPlay(owner, "student")
	}})

	// Conjurer $4, Action/Duration/Wizard: gain a card costing up to $4.
	// At the start of your next turn, put this into your hand. Now
	// remodelled with DurationMat + DurationEffect: DurationEffect
	// removes the mat entry, removes this copy from play, and puts it
	// into hand.
	RegisterCard(&Card{ID: "conjurer", Name: "Conjurer", Cost: 4, Types: cardTypes(CardTypeAction, CardTypeDuration), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, 4, false); gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
		owner.DurationMat = append(owner.DurationMat, "conjurer")
	}, DurationEffect: func(owner, _ *Player, _ *Kingdom) {
		alliesRemoveOneFromDurationMat(owner, "conjurer")
		if alliesRemoveOneFromPlay(owner, "conjurer") {
			owner.Hand["conjurer"]++
		}
	}})

	// Sorcerer $5, Action/Attack/Wizard: +1 Card, +1 Action. Each other
	// player names a card, then reveals the top card of their deck. If
	// wrong, they gain a Curse; either way the card returns to the top.
	// Approx: each player names their most common card.
	RegisterCard(&Card{ID: "sorcerer", Name: "Sorcerer", Cost: 5, Types: cardTypes(CardTypeAction, CardTypeAttack), PlayAction: func(owner, opponent *Player, kingdom *Kingdom) {
		owner.Draw(1)
		owner.Actions += 1
		if len(opponent.Deck) == 0 && len(opponent.Discard) > 0 {
			opponent.shuffle()
		}
		if len(opponent.Deck) == 0 {
			return
		}
		top := opponent.Deck[0]
		if mostCommonCard(opponent) != top {
			_ = opponent.Gain(kingdom, "curse", 1)
		}
	}})

	// Lich $6, Action/Wizard: +6 Cards, +2 Actions. Skip a turn. Below the
	// line ("when you trash this, discard it and gain a cheaper card from
	// the trash") now fires via OnTrashEffect (wiki-verified text: there
	// is no Coin/Favor part). Discarding Lich from the trash is NOT a
	// gain (no GainedThisTurn entry, no OnGainEffect), while gaining the
	// cheaper card from the trash is (addToDiscard records it; its
	// OnGainEffect is suppressed by the hookDepth guard while this hook
	// runs — deferred shared-engine limitation). Target pick heuristic:
	// owner's buy priorities, else most expensive cheaper card in trash
	// (<$6, see alliesPickCheaperFromTrash). Skipping a turn needs a
	// turn-loop hook and remains omitted.
	RegisterCard(&Card{ID: "lich", Name: "Lich", Cost: 6, Types: cardTypes(CardTypeAction), PlayAction: func(owner, _ *Player, _ *Kingdom) {
		owner.Draw(6)
		owner.Actions += 2
	}, OnTrashEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		if kingdom.RemoveFromTrash("lich", 1) {
			owner.Cards["lich"]++
			owner.Discard = append(owner.Discard, "lich")
		}
		if pick := alliesPickCheaperFromTrash(owner, opponent, kingdom, 6); pick != "" &&
			kingdom.RemoveFromTrash(pick, 1) {
			owner.addToDiscard(pick, 1)
		}
	}})

	registerAlliesLandscapes()
}

// registerAlliesLandscapes registers the 23 Ally landscape cards. Each is
// registered with CardTypeLandmark as a stand-in type (types.go has no
// Ally constant): the Landmark type is used ONLY for pile-skip —
// auto-supply (Kingdom.Initialize) and KingdomPileIDs skip
// Event/Project/Landmark/Way/Prophecy types, so Allies never get supply
// piles and are never selectable Kingdom piles. LandmarkScore stays nil
// (deliberately unchanged), so LandmarkVP sums 0 for them. Cost is 0
// (Allies have no cost and cannot be bought).
//
// FavorEffect wiring (Wave 3): PurchasePhase spends exactly 1 favor
// per landscape with a FavorEffect per phase when the player's
// Priorities.SpendFavors is set, then calls FavorEffect (the spend
// happens right after the coffers conversion, before buys). That is
// the ONLY calling context allies get, so printed triggers that fire
// on gains, turn starts, shuffles, cleanups or after playing a card
// are implemented at buy-phase time against current state as the
// closest available rendition, with the timing shift documented per
// ally. Printed favor costs (wiki-verified per ally below): several
// allies cost 0 (passive thresholds), 1, 2, 3 or 5 favors, or any
// number; the engine always charges 1, so effects with a printed cost
// above 1 guard on alliesFavorPreSpend (the count before the engine's
// deduction) and no-op below it, and 0-cost threshold allies measure
// thresholds against the pre-spend count. "Repeat as desired" allies
// fire once (one engine charge per phase). Choices ("may", which
// card, which mode) are heuristic always-take documented per ally.
// Allies that cannot be expressed even approximately at buy phase
// (Coastal Haven's clean-up keep, Plateau Shepherds' scoring) set a
// documented no-op FavorEffect; Plateau Shepherds' scoring remains
// unmodelled because LandmarkScore stays nil.
//
// Wave-5B inventory: eight allies with a clear printed "you may
// spend..." gate their FavorEffect body on alliesFavorMayDo (MayDo
// default true; deny refunds the engine's pre-charge — see that
// helper): architects_guild, cave_dwellers, desert_guides,
// market_towns, mountain_folk, peaceful_cult, trappers_lodge and
// woodworkers_guild. With no MayPriority entry they behave exactly
// as in Wave 4. Deliberately left unconditional: the 0-cost passive
// thresholds (league_of_bankers, league_of_shopkeepers); the
// documented no-ops (coastal_haven, gang_of_pickpockets,
// plateau_shepherds); and the remaining "may spend" allies
// (band_of_nomads, circle_of_witches, city_state, crafters_guild,
// family_of_inventors, fellowship_of_scribes, forest_dwellers,
// island_folk, order_of_astrologers, order_of_masons), whose
// renditions hinge on a threshold/guard or a pre-positioning
// approximation — each can adopt the same gate when strategy entries
// for it are wanted. Kingdom-card decisions with no printed "may" on
// the decision itself also stay unconditional: the Galleria /
// Guildmaster / Skirmisher WatchGainEffect riders (mandatory when
// triggered), Royal Galley's set-aside target pick (priority-driven),
// Student's Treasure-trash favor, Conjurer's return-to-hand
// DurationEffect and Importer's gain pick (priority-driven).
func registerAlliesLandscapes() {
	// Architects' Guild: "When you gain a card, you may spend 2 Favors
	// to gain a cheaper non-Victory card." Printed cost 2 (engine
	// charges 1; guarded). Buy-phase rendition: anchor is the last
	// card gained this turn (gains earlier in the turn, before the
	// buy phase); no anchor or no cheaper non-Victory pile = no-op.
	// Paper chaining (the gained card re-triggering the Guild) is
	// not modelled (one FavorEffect call per phase). Wave-5B: gated
	// on MayDo("architects_guild", default true); a deny refunds the
	// engine charge via alliesFavorMayDo, while an allowed call that
	// fails the printed-cost guard below keeps the Wave-4 loss.
	RegisterCard(&Card{ID: "architects_guild", Name: "Architects' Guild", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if !alliesFavorMayDo(owner, opponent, kingdom, "architects_guild") {
			return
		}
		if alliesFavorPreSpend(owner) < 2 {
			return
		}
		if anchor := alliesLastGained(owner); anchor != "" {
			_ = alliesGainCheaperNonVictory(owner, opponent, kingdom, anchor)
		}
	}})
	// Band of Nomads: "When you gain a card costing $3 or more, you may
	// spend a Favor, for +1 Card, or +1 Action, or +1 Buy." Printed
	// cost 1. Buy-phase rendition: if the last card gained this turn
	// effectively costs $3+, take the +1 Card mode (heuristic always
	// this mode; +1 Action/+1 Buy modes not chosen).
	RegisterCard(&Card{ID: "band_of_nomads", Name: "Band of Nomads", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, _ *Player, _ *Kingdom) {
		if alliesEffectiveCoinCost(owner, alliesLastGained(owner)) >= 3 {
			owner.Draw(1)
		}
	}})
	// Cave Dwellers: "At the start of your turn, you may spend a Favor,
	// to discard a card then draw a card. Repeat as desired." Printed
	// cost 1 per repeat. Buy-phase rendition (once): discard one card
	// (mandatory-discard heuristic) then draw 1 (drawn even when no
	// discard was possible, per rulebook FAQ). Wave-5B: MayDo gate
	// (default true); deny refunds and skips discard+draw.
	RegisterCard(&Card{ID: "cave_dwellers", Name: "Cave Dwellers", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if !alliesFavorMayDo(owner, opponent, kingdom, "cave_dwellers") {
			return
		}
		_ = alliesDiscardExcluding(owner, opponent, kingdom, "")
		owner.Draw(1)
	}})
	// Circle of Witches: "After playing a Liaison, you may spend 3
	// Favors to have each other player gain a Curse." Printed cost 3
	// (guarded; engine charges 1). Buy-phase rendition: the
	// after-Liaison trigger (favors just gained from that Liaison
	// included) cannot be observed here, so the curse is granted on
	// any SpendFavors phase, guarded by AttackBlocked (heuristic:
	// paper Moat timing for non-Attack-card effects is not modelled,
	// so a blocked opponent simply gains nothing).
	RegisterCard(&Card{ID: "circle_of_witches", Name: "Circle of Witches", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if alliesFavorPreSpend(owner) < 3 || opponent == nil || AttackBlocked(opponent) {
			return
		}
		_ = opponent.Gain(kingdom, "curse", 1)
	}})
	// City-state: "When you gain an Action card during your turn, you
	// may spend 2 Favors to play it." Printed cost 2 (guarded).
	// Buy-phase rendition: the last card gained this turn, if an
	// Action, is played for free from hand (or from the discard pile
	// when the gain went there; paper plays it from wherever the gain
	// put it, normally hand).
	RegisterCard(&Card{ID: "city_state", Name: "City-state", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if alliesFavorPreSpend(owner) < 2 {
			return
		}
		gained := alliesLastGained(owner)
		if gained == "" || !IsCard(gained) || !MustCard(gained).HasType(CardTypeAction) {
			return
		}
		if owner.Hand[gained] > 0 {
			alliesPlayFree(owner, opponent, kingdom, gained, false)
		} else {
			alliesPlayFree(owner, opponent, kingdom, gained, true)
		}
	}})
	// Coastal Haven: "When discarding your hand in Clean-up, you may
	// spend any number of Favors to keep that many cards in hand for
	// next turn (you still draw 5)." NOT expressible here: the
	// trigger is the clean-up hand discard and no landscape hook
	// fires there (CleanupEffect is for cards in play; TurnStartEffect
	// is Projects/prophecies only). Documented no-op FavorEffect: the
	// engine's 1-favor charge is wasted. Keeping cards in hand across
	// Cleanup needs a shared-engine cleanup landscape hook.
	RegisterCard(&Card{ID: "coastal_haven", Name: "Coastal Haven", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(_, _ *Player, _ *Kingdom) {
	}})
	// Crafters' Guild: "At the start of your turn, you may spend 2
	// Favors to gain a card costing up to $4 onto your deck." Printed
	// cost 2 (guarded). Buy-phase rendition: gain up to $4 to the top
	// of the deck (buy-priority pick via chooseBuyUpToCost).
	RegisterCard(&Card{ID: "crafters_guild", Name: "Crafters' Guild", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if alliesFavorPreSpend(owner) < 2 || kingdom == nil {
			return
		}
		if gain := owner.chooseBuyUpToCost(opponent, kingdom, 4, false); gain != "" {
			_ = owner.GainToTopDeck(kingdom, gain, 1)
		}
	}})
	// Desert Guides: "At the start of your turn, you may spend a Favor
	// to discard your hand and draw 5 cards. Repeat as desired."
	// Printed cost 1. Buy-phase rendition (once): discard hand, draw
	// 5. (Treasures are already played and Coins banked by buy phase,
	// so the shifted timing mostly discards leftover actions.)
	// Wave-5B: MayDo gate (default true); deny refunds the engine
	// charge and leaves hand/deck untouched.
	RegisterCard(&Card{ID: "desert_guides", Name: "Desert Guides", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if !alliesFavorMayDo(owner, opponent, kingdom, "desert_guides") {
			return
		}
		owner.DiscardHand()
		owner.Draw(5)
	}})
	// Family of Inventors: "At the start of your Buy phase, you may put
	// a Favor token you have on a non-Victory Supply pile. Cards cost
	// less per Favor token on their piles." Printed cost 1 token
	// (matches the engine charge: the spent favor IS the token).
	// Timing matches (start of Buy phase). The token is recorded with
	// Kingdom.AddPileCounter on the chosen pile (heuristic: owner's
	// first buy-priority non-Victory pile, else most expensive
	// non-Victory pile). Limitation: PurchasePhase does not read pile
	// counters for Family discounts, so the cost reduction itself is
	// unmodelled in the buy path.
	RegisterCard(&Card{ID: "family_of_inventors", Name: "Family of Inventors", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if kingdom == nil {
			return
		}
		pick := ""
		for _, priority := range owner.Priorities.BuyPriority {
			id := priority.CardID
			if !IsCard(id) || MustCard(id).HasType(CardTypeVictory) {
				continue
			}
			if pile := kingdom.Supply[id]; pile != nil && pile.Count > 0 &&
				(priority.Condition == nil || priority.Condition(owner, opponent, kingdom)) {
				pick = id
				break
			}
		}
		if pick == "" {
			bestCost := -1
			for id, pile := range kingdom.Supply {
				if pile.Count <= 0 || !IsCard(id) || MustCard(id).HasType(CardTypeVictory) {
					continue
				}
				if cost := MustCard(id).Cost; cost > bestCost || (cost == bestCost && id < pick) {
					pick, bestCost = id, cost
				}
			}
		}
		if pick != "" {
			kingdom.AddPileCounter(pick, 1)
		}
	}})
	// Fellowship of Scribes: "After playing an Action, if you have 4 or
	// fewer cards in hand, you may spend a Favor for +1 Card." Printed
	// cost 1. Buy-phase rendition: the after-Action trigger is not
	// observable here, so the hand-size condition is checked at buy
	// phase; draws 1 when hand has 4 or fewer cards.
	RegisterCard(&Card{ID: "fellowship_of_scribes", Name: "Fellowship of Scribes", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, _ *Player, _ *Kingdom) {
		if totalInHand(owner) <= 4 {
			owner.Draw(1)
		}
	}})
	// Forest Dwellers: "At the start of your turn, you may spend a Favor
	// to look at the top 3 cards of your deck, discard any number and put
	// the rest back in any order." Printed cost 1. Buy-phase rendition:
	// revealed Curses/Estates/Coppers are discarded (heuristic "any
	// number"), the rest go back on top in their original order.
	RegisterCard(&Card{ID: "forest_dwellers", Name: "Forest Dwellers", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, _ *Player, _ *Kingdom) {
		revealed := revealTopNCards(owner, 3)
		junk := map[string]bool{"curse": true, "estate": true, "copper": true}
		rest := make([]string, 0, len(revealed))
		for _, id := range revealed {
			if junk[id] {
				owner.Discard = append(owner.Discard, id)
			} else {
				rest = append(rest, id)
			}
		}
		for i := len(rest) - 1; i >= 0; i-- {
			owner.Deck = append([]string{rest[i]}, owner.Deck...)
		}
	}})
	// Gang of Pickpockets: "At the start of your turn, discard down to 4
	// cards in hand unless you spend a Favor." Printed cost 1 (to
	// avoid the discard). Closest rendition: documented no-op with
	// the avoidance semantics only — spending (which the engine does
	// every SpendFavors phase) means no discard, and the forced
	// discard-down itself needs a turn-start landscape hook that
	// does not exist for allies (TurnStartEffect is Projects/
	// prophecies only), so hands are never forced down to 4 here.
	RegisterCard(&Card{ID: "gang_of_pickpockets", Name: "Gang of Pickpockets", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(_, _ *Player, _ *Kingdom) {
	}})
	// Island Folk: "At the end of your turn, you may spend 5 Favors to
	// take an extra turn after this one (but not a 3rd turn in a row)."
	// Printed cost 5 (guarded). Buy-phase rendition: queues an extra
	// turn via ExtraTurns (RunGame's turn queue consumes it after
	// this turn). The not-a-3rd-turn-in-a-row restriction is not
	// tracked (no consecutive-extra-turn state).
	RegisterCard(&Card{ID: "island_folk", Name: "Island Folk", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, _ *Player, _ *Kingdom) {
		if alliesFavorPreSpend(owner) >= 5 {
			owner.ExtraTurns++
		}
	}})
	// League of Bankers: "At the start of your Buy phase, +$1 per 4
	// Favors you have (round down)." Printed cost 0 (passive; nothing
	// is spent). Timing matches exactly. The engine nevertheless
	// charges 1 favor before calling, so thresholds are measured
	// against the pre-spend count (alliesFavorPreSpend) to match the
	// printed amount; that 1-favor charge is a documented engine loss.
	RegisterCard(&Card{ID: "league_of_bankers", Name: "League of Bankers", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, _ *Player, _ *Kingdom) {
		owner.Coins += alliesFavorPreSpend(owner) / 4
	}})
	// League of Shopkeepers: "After playing a Liaison, if you have 5 or
	// more Favors, +$1, and if 10 or more, +1 Action and +1 Buy."
	// Printed cost 0 (passive thresholds; nothing is spent).
	// Buy-phase rendition: the after-Liaison trigger is not
	// observable here; thresholds are measured against the pre-spend
	// count (compensating the engine's 1-favor charge, a documented
	// engine loss).
	RegisterCard(&Card{ID: "league_of_shopkeepers", Name: "League of Shopkeepers", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, _ *Player, _ *Kingdom) {
		if pre := alliesFavorPreSpend(owner); pre >= 5 {
			owner.Coins += 1
			if pre >= 10 {
				owner.Actions += 1
				owner.Buys += 1
			}
		}
	}})
	// Market Towns: "At the start of your Buy phase, you may spend a
	// Favor to play an Action card from your hand. Repeat as desired."
	// Printed cost 1 per play (matches the engine charge).
	// Timing matches (start of Buy phase); plays once (the repeat
	// loop collapses to the single engine charge). The played
	// Action's effects apply in the buy phase as printed. Wave-5B:
	// MayDo gate (default true); deny refunds and plays nothing.
	RegisterCard(&Card{ID: "market_towns", Name: "Market Towns", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if !alliesFavorMayDo(owner, opponent, kingdom, "market_towns") {
			return
		}
		if pick := alliesPickHandAction(owner, "", false); pick != "" {
			alliesPlayFree(owner, opponent, kingdom, pick, false)
		}
	}})
	// Mountain Folk: "At the start of your turn, you may spend 5 Favors
	// for +3 Cards." Printed cost 5 (guarded). Buy-phase rendition:
	// draws 3 at buy phase instead of turn start. Wave-5B: MayDo gate
	// (default true) before the guard; deny refunds the engine charge,
	// an allowed call below the printed cost keeps the Wave-4 loss.
	RegisterCard(&Card{ID: "mountain_folk", Name: "Mountain Folk", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if !alliesFavorMayDo(owner, opponent, kingdom, "mountain_folk") {
			return
		}
		if alliesFavorPreSpend(owner) >= 5 {
			owner.Draw(3)
		}
	}})
	// Order of Astrologers: "When shuffling, you may pick one card per
	// Favor you spend to go on top." Printed cost 1 per card picked.
	// Buy-phase pre-positioning rendition: moves one card from the
	// discard pile to the top of the deck (best playable by
	// alliesPickFromDiscard heuristic), as if picked to go on top at
	// the next shuffle. The shuffle trigger itself (OnShuffleEffect
	// is Projects-only) is not observed.
	RegisterCard(&Card{ID: "order_of_astrologers", Name: "Order of Astrologers", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if pick := alliesPickFromDiscard(owner); pick != "" && alliesRemoveFromDiscard(owner, pick) {
			owner.Deck = append([]string{pick}, owner.Deck...)
		}
		_ = opponent
		_ = kingdom
	}})
	// Order of Masons: "When shuffling, you may pick up to 2 cards per
	// Favor you spend to put into your discard pile." Printed cost 1
	// per 2 cards. Buy-phase pre-positioning rendition: moves up to 2
	// cards from the top of the deck into the discard pile (the
	// literal destination), before any shuffle happens. The shuffle
	// trigger itself is not observed (see Astrologers).
	RegisterCard(&Card{ID: "order_of_masons", Name: "Order of Masons", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, _ *Player, _ *Kingdom) {
		for i := 0; i < 2 && len(owner.Deck) > 0; i++ {
			owner.Discard = append(owner.Discard, owner.Deck[0])
			owner.Deck = owner.Deck[1:]
		}
	}})
	// Peaceful Cult: "At the start of your Buy phase, you may spend any
	// number of Favors to trash that many cards from your hand."
	// Printed cost any number (1 favor per card). Timing matches;
	// the engine's single charge trashes exactly 1 card (beneficial
	// trash heuristic pick). Wave-5B: MayDo gate (default true) on
	// spending at all; deny refunds and trashes nothing. (The
	// how-many amount stays at the engine's single charge.)
	RegisterCard(&Card{ID: "peaceful_cult", Name: "Peaceful Cult", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if !alliesFavorMayDo(owner, opponent, kingdom, "peaceful_cult") {
			return
		}
		if trash := alliesTrashExcluding(owner, opponent, kingdom, ""); trash != "" {
			_ = owner.TrashCardFromHand(kingdom, trash, 1)
		}
	}})
	// Plateau Shepherds: "When scoring, pair up your Favors with cards
	// you have costing $2, for 2 VP per pair." Scoring-only Ally:
	// nothing is ever spent, so the FavorEffect is a documented
	// no-op (registering it uniformly still incurs the engine's
	// 1-favor charge on SpendFavors phases — a documented engine
	// loss). The scoring itself is NOT wired: LandmarkScore stays
	// nil per this file's constraints.
	RegisterCard(&Card{ID: "plateau_shepherds", Name: "Plateau Shepherds", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(_, _ *Player, _ *Kingdom) {
	}})
	// Trappers' Lodge: "When you gain a card, you may spend a Favor to
	// put it onto your deck." Printed cost 1. Buy-phase rendition:
	// the last card gained this turn is moved to the deck top (from
	// the discard pile or hand; no-op when it is elsewhere). Wave-5B:
	// MayDo gate (default true); deny refunds and leaves the gain put.
	RegisterCard(&Card{ID: "trappers_lodge", Name: "Trappers' Lodge", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if !alliesFavorMayDo(owner, opponent, kingdom, "trappers_lodge") {
			return
		}
		gained := alliesLastGained(owner)
		if gained == "" {
			return
		}
		if alliesRemoveFromDiscard(owner, gained) {
			owner.Deck = append([]string{gained}, owner.Deck...)
		} else if owner.Hand[gained] > 0 {
			_ = owner.TopDeckFromHand(gained, 1)
		}
	}})
	// Woodworkers' Guild: "At the start of your Buy phase, you may spend
	// a Favor to trash an Action card from your hand. If you did, gain
	// an Action card." Printed cost 1. Timing matches. Heuristic
	// always-take: trash an Action (trash priorities, lowest-cost
	// fallback), then gain an Action (buy-priority Action pile, else
	// most expensive Action pile; no cost limit printed). Wave-5B:
	// MayDo gate (default true; the pick heuristics above remain the
	// defaults); deny refunds and neither trashes nor gains.
	RegisterCard(&Card{ID: "woodworkers_guild", Name: "Woodworkers' Guild", Cost: 0, Types: cardTypes(CardTypeLandmark), FavorEffect: func(owner, opponent *Player, kingdom *Kingdom) {
		if !alliesFavorMayDo(owner, opponent, kingdom, "woodworkers_guild") {
			return
		}
		if kingdom == nil {
			return
		}
		trash := alliesTrashByType(owner, opponent, kingdom, "", CardTypeAction)
		if trash == "" || !owner.TrashCardFromHand(kingdom, trash, 1) {
			return
		}
		gain := ""
		for _, priority := range owner.Priorities.BuyPriority {
			id := priority.CardID
			if !IsCard(id) || !MustCard(id).HasType(CardTypeAction) {
				continue
			}
			if pile := kingdom.Supply[id]; pile != nil && pile.Count > 0 &&
				MustCard(id).PotionCost == 0 && MustCard(id).DebtCost == 0 &&
				(priority.Condition == nil || priority.Condition(owner, opponent, kingdom)) {
				gain = id
				break
			}
		}
		if gain == "" {
			bestCost := -1
			for id, pile := range kingdom.Supply {
				if pile.Count <= 0 || !IsCard(id) {
					continue
				}
				card := MustCard(id)
				if !card.HasType(CardTypeAction) || card.PotionCost > 0 || card.DebtCost > 0 {
					continue
				}
				if card.Cost > bestCost || (card.Cost == bestCost && id < gain) {
					gain, bestCost = id, card.Cost
				}
			}
		}
		if gain != "" {
			_ = owner.Gain(kingdom, gain, 1)
		}
	}})
}
