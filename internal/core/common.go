package core

import "sort"

// This file is the COMMON mechanics layer extracted from the duplicated
// prefixed helpers that used to live (one variant per expansion file) in
// cards_*.go. See docs/common-mechanics.md for the full inventory, the
// old->new mapping with the exact GainOptions combinations per call-site
// family, and every documented semantic deviation between the old
// variants and the canonical versions below. The old prefixed helpers are
// intentionally still present; sweep waves rewire call sites file by file
// and delete the old helpers once their callers have moved.

// GainOptions filters a gain pick (ChooseGainUpToCost / GainUpToCost).
// The zero value is "any card up to the cost limit".
type GainOptions struct {
	// TreasureOnly restricts the pick to Treasure cards.
	TreasureOnly bool
	// ActionOnly restricts the pick to Action cards.
	ActionOnly bool
	// ExcludeID excludes this one card ID from the pick; "" excludes
	// nothing.
	ExcludeID string
	// Accept is an extra predicate on the candidate card; nil means any
	// card passes. It is honoured in both the BuyPriority phase and the
	// fallback phase.
	Accept func(*Card) bool
	// Cheapest changes only the FALLBACK phase: pick the lowest Cost
	// instead of the highest. The BuyPriority phase is unaffected (a
	// priority hit still wins first).
	Cheapest bool
}

// GainDestination names where a card gained through GainUpToCost lands.
// The zero value is GainToDiscard. The names are deliberately distinct
// from the Player methods GainToHand / GainToTopDeck.
type GainDestination int

const (
	// GainToDiscard gains into the discard pile (Player.Gain).
	GainToDiscard GainDestination = iota
	// GainToHandDest gains into hand (Player.GainToHand).
	GainToHandDest
	// GainToTopDeckDest gains onto the deck (Player.GainToTopDeck).
	GainToTopDeckDest
)

// gainEligible reports whether card (ID id) may be gained up to
// maxCost under opts. Gaining is not buying: cards with a PotionCost or
// DebtCost are always skipped (see Player.chooseBuyUpToCost in
// player.go), because a gain effect never pays potion/debt. Wave 6:
// the cost comparison uses the kingdom's trait-adjusted EffectiveCost
// (nil kingdom = printed Cost), so a Cheap-traited pile is gainable
// "up to $3" at its printed $4.
func gainEligible(kingdom *Kingdom, card *Card, id string, maxCost int, opts GainOptions) bool {
	if card == nil {
		return false
	}
	if id == opts.ExcludeID {
		return false
	}
	if kingdom.EffectiveCost(id) > maxCost {
		return false
	}
	if card.PotionCost > 0 || card.DebtCost > 0 {
		return false
	}
	if opts.TreasureOnly && !card.HasType(CardTypeTreasure) {
		return false
	}
	if opts.ActionOnly && !card.HasType(CardTypeAction) {
		return false
	}
	if opts.Accept != nil && !opts.Accept(card) {
		return false
	}
	return true
}

// gainPriorityHit scans owner's BuyPriority in order (the
// chooseBuyUpToCost-equivalent phase, extended with opts) and returns
// the first eligible entry whose Condition holds. A nil Condition
// counts as true (chooseBuyUpToCost itself would panic on a nil
// Condition; the common layer is deliberately nil-safe there). Unknown
// priority IDs are skipped rather than panicking via MustCard.
func gainPriorityHit(owner, opponent *Player, kingdom *Kingdom, maxCost int, opts GainOptions) string {
	if owner == nil || owner.Priorities == nil {
		return ""
	}
	for _, priority := range owner.Priorities.BuyPriority {
		id := priority.CardID
		if !IsCard(id) {
			continue
		}
		if !kingdom.PileAvailable(id) {
			continue
		}
		if !gainEligible(kingdom, MustCard(id), id, maxCost, opts) {
			continue
		}
		if priority.Condition == nil || priority.Condition(owner, opponent, kingdom) {
			return id
		}
	}
	return ""
}

// ChooseGainUpToCost picks a card to gain costing at most maxCost.
//
// Canonical semantics:
//   - A nil kingdom picks nothing (""). A nil owner simply has no
//     BuyPriority phase; a nil opponent is passed through to priority
//     Conditions as-is.
//   - Piles that are absent or empty are skipped, as are cards with
//     EffectiveCost > maxCost (Wave 6), PotionCost > 0 or DebtCost > 0 (gaining is not
//     buying), the ExcludeID card, cards failing the TreasureOnly /
//     ActionOnly type filters, and cards failing Accept.
//   - FIRST phase: the owner's BuyPriority order (honouring all of
//     opts; see gainPriorityHit).
//   - FALLBACK phase (no priority hit): the highest Cost card
//     (lowest Cost when opts.Cheapest is set), with an alphabetical
//     tie-break so the result is deterministic.
//
// Returns "" when nothing qualifies.
func ChooseGainUpToCost(owner, opponent *Player, kingdom *Kingdom, maxCost int, opts GainOptions) string {
	if kingdom == nil {
		return ""
	}
	if id := gainPriorityHit(owner, opponent, kingdom, maxCost, opts); id != "" {
		return id
	}
	best := ""
	bestCost := 0
	// Supply IDs plus ordered-queue fronts, sorted (see ordered.go).
	for _, id := range kingdom.candidateSupplyIDs() {
		if !kingdom.PileAvailable(id) || !IsCard(id) {
			continue
		}
		card := MustCard(id)
		if !gainEligible(kingdom, card, id, maxCost, opts) {
			continue
		}
		// Wave 6: the fallback ranks by EffectiveCost, like the
		// priority phase above (identical when no trait is attached).
		cost := kingdom.EffectiveCost(id)
		if best == "" {
			best, bestCost = id, cost
			continue
		}
		// IDs are visited alphabetically, so a strict comparison keeps
		// the alphabetical winner on ties.
		if opts.Cheapest {
			if cost < bestCost {
				best, bestCost = id, cost
			}
		} else if cost > bestCost {
			best, bestCost = id, cost
		}
	}
	return best
}

// GainUpToCost gains one ChooseGainUpToCost pick (see its semantics for
// the pick rules) into dest and reports whether a card was gained. A
// nil owner or kingdom gains nothing. Note the destination methods
// (Gain / GainToHand / GainToTopDeck) fire OnGainEffect with a nil
// opponent, exactly as the old prefixed gain helpers did via the same
// public methods.
func GainUpToCost(owner, opponent *Player, kingdom *Kingdom, maxCost int, opts GainOptions, dest GainDestination) bool {
	if owner == nil || kingdom == nil {
		return false
	}
	id := ChooseGainUpToCost(owner, opponent, kingdom, maxCost, opts)
	if id == "" {
		return false
	}
	switch dest {
	case GainToHandDest:
		return owner.GainToHand(kingdom, id, 1)
	case GainToTopDeckDest:
		return owner.GainToTopDeck(kingdom, id, 1)
	default: // GainToDiscard and any out-of-range value
		return owner.Gain(kingdom, id, 1)
	}
}

// ChooseGainExactCost picks a card to gain costing exactly cost.
//
// Canonical semantics: same eligibility as ChooseGainUpToCost except
// the cost must equal cost (and there is no ExcludeID/Accept/Cheapest
// option), plus an optional actionOnly type filter. FIRST phase: the
// owner's BuyPriority order (nil Condition counts as true; unknown IDs
// skipped). FALLBACK phase: the alphabetically first eligible pile —
// this phase matches the existing gainByExactCost (mechanics.go),
// which is kept unchanged and has no priority phase or actionOnly
// filter. A nil kingdom picks nothing; a nil owner skips the priority
// phase. Returns "" when nothing qualifies.
//
// Documented deviations from the sources are listed in
// docs/common-mechanics.md (guildsExactCostAction neither checked
// priority Conditions nor skipped potion/debt cards;
// darkagesGainActionExact had no priority phase and excluded the
// Dark Ages non-supply IDs).
func ChooseGainExactCost(owner, opponent *Player, kingdom *Kingdom, cost int, actionOnly bool) string {
	if kingdom == nil {
		return ""
	}
	eligible := func(id string) bool {
		if !kingdom.PileAvailable(id) || !IsCard(id) {
			return false
		}
		card := MustCard(id)
		// Wave 6: exact-cost matching uses EffectiveCost (see
		// gainByExactCost in mechanics.go, which this mirrors).
		if kingdom.EffectiveCost(id) != cost || card.PotionCost > 0 || card.DebtCost > 0 {
			return false
		}
		if actionOnly && !card.HasType(CardTypeAction) {
			return false
		}
		return true
	}
	if owner != nil && owner.Priorities != nil {
		for _, priority := range owner.Priorities.BuyPriority {
			if eligible(priority.CardID) &&
				(priority.Condition == nil || priority.Condition(owner, opponent, kingdom)) {
				return priority.CardID
			}
		}
	}
	// Supply IDs plus ordered-queue fronts, sorted (see ordered.go).
	for _, id := range kingdom.candidateSupplyIDs() {
		if eligible(id) {
			return id
		}
	}
	return ""
}

// RemoveOneFromPlay removes the first copy of cardID from p's
// CardsInPlay and reports whether one was removed. A nil player
// removes nothing.
func RemoveOneFromPlay(p *Player, cardID string) bool {
	if p == nil {
		return false
	}
	for i, id := range p.CardsInPlay {
		if id == cardID {
			p.CardsInPlay = append(p.CardsInPlay[:i], p.CardsInPlay[i+1:]...)
			return true
		}
	}
	return false
}

// RemoveDurationEntry removes the first copy of cardID from p's
// DurationMat. A missing ID (or a nil player) is a no-op.
func RemoveDurationEntry(p *Player, cardID string) {
	if p == nil {
		return
	}
	for i, id := range p.DurationMat {
		if id == cardID {
			p.DurationMat = append(p.DurationMat[:i], p.DurationMat[i+1:]...)
			return
		}
	}
}

// PopSetAside removes and returns the first card in p's SetAside zone
// satisfying pred (a nil pred matches any card). It returns
// ("", false) when no card matches, SetAside is empty, or p is nil.
func PopSetAside(p *Player, pred func(string) bool) (string, bool) {
	if p == nil {
		return "", false
	}
	for i, id := range p.SetAside {
		if pred == nil || pred(id) {
			p.SetAside = append(p.SetAside[:i], p.SetAside[i+1:]...)
			return id, true
		}
	}
	return "", false
}

// SortedHandIDs returns the distinct card IDs in p's hand with a
// positive count, sorted alphabetically. A nil player returns nil.
func SortedHandIDs(p *Player) []string {
	if p == nil {
		return nil
	}
	ids := make([]string, 0, len(p.Hand))
	for id, n := range p.Hand {
		if n > 0 {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// SortedSupplyIDs returns every supply pile ID in k (including empty
// piles), sorted alphabetically. A nil kingdom returns nil.
func SortedSupplyIDs(k *Kingdom) []string {
	if k == nil {
		return nil
	}
	ids := make([]string, 0, len(k.Supply))
	for id := range k.Supply {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// TopdeckGainedCard moves one just-gained copy of gainedID onto the
// top of p's deck and reports whether the card ends up on top.
//
// Canonical order (the risingsunTopDeckGained order):
//  1. Discard: the most recently discarded copy moves to the deck top
//     (the usual gain destination; see topDeckFromDiscard).
//  2. Hand: one copy topdecks via TopDeckFromHand.
//  3. Already on top of the deck: nothing moves, but the result is
//     true (the desired end state already holds).
//  4. Exile, then 5. SetAside: the first matching copy moves to the
//     deck top.
//
// Anything else (card nowhere to be found, nil player, empty ID)
// returns false. Steps 4-5 extend the shorthand chain in the original
// extraction spec ("Discard, else Hand, else already-on-top, else
// false") to cover the Exile/SetAside landing spots that
// risingsunTopDeckGained and plunderMoveGainedToDeckTop handled; see
// docs/common-mechanics.md for the plunder ordering deviation (plunder
// checked Exile before the deck-top test). Unlike
// risingsunTopDeckGained this does not require gainedID to be a
// registered card: it is a pure string-zone move (as in plunder).
func TopdeckGainedCard(p *Player, gainedID string) bool {
	if p == nil || gainedID == "" {
		return false
	}
	if topDeckFromDiscard(p, gainedID) {
		return true
	}
	if p.Hand[gainedID] > 0 && p.TopDeckFromHand(gainedID, 1) {
		return true
	}
	if len(p.Deck) > 0 && p.Deck[0] == gainedID {
		return true
	}
	for i, id := range p.Exile {
		if id == gainedID {
			p.Exile = append(p.Exile[:i], p.Exile[i+1:]...)
			p.Deck = append([]string{gainedID}, p.Deck...)
			return true
		}
	}
	for i, id := range p.SetAside {
		if id == gainedID {
			p.SetAside = append(p.SetAside[:i], p.SetAside[i+1:]...)
			p.Deck = append([]string{gainedID}, p.Deck...)
			return true
		}
	}
	return false
}

// PlayCardFromHandFree plays one action card from hand for free: it
// removes the card from Hand, appends it to CardsInPlay, and only then
// invokes its PlayAction effect (the allies/plunder free-play order).
// It consumes no Action and does not fire CallReserve("after_action").
// It returns false — without mutating anything — when the owner or the
// card is nil/unknown, the card is not in hand, or the card is not an
// Action (treasure and other types are rejected here; see
// PlayCardFromDiscardFree for the discard variant, which also accepts
// Treasures).
//
// Documented deviations (docs/common-mechanics.md): Player.
// PlayActionFromHand and renaissancePlayFromHandFree invoke PlayAction
// before the Hand/CardsInPlay move and fire the after_action reserve;
// alliesPlayFree had no Action-type requirement from hand.
func PlayCardFromHandFree(owner, opponent *Player, kingdom *Kingdom, cardID string) bool {
	if owner == nil || !IsCard(cardID) || owner.Hand[cardID] < 1 {
		return false
	}
	card := MustCard(cardID)
	if !card.HasType(CardTypeAction) {
		return false
	}
	owner.Hand[cardID]--
	owner.CardsInPlay = append(owner.CardsInPlay, cardID)
	if card.PlayAction != nil {
		card.PlayAction(owner, opponent, kingdom)
	}
	return true
}

// PlayCardFromDiscardFree plays one card from the discard pile for
// free: it removes the most recently discarded copy, appends it to
// CardsInPlay, and then invokes its effect — PlayAction for Actions,
// PlayTreasureFull (falling back to PlayTreasure) for Treasures. It
// consumes no Action and does not fire CallReserve("after_action").
// It returns false — without mutating anything — when the owner or the
// card is nil/unknown, no copy is in the discard pile, or the card is
// neither an Action nor a Treasure.
//
// This is the fromDiscard half of alliesPlayFree, which differs
// materially from the hand half (treasure support, most-recent-copy
// removal), hence the separate entry point. Documented deviation:
// alliesPlayFree appended non-Action/non-Treasure cards and returned
// true; this canonical version rejects them before mutating.
func PlayCardFromDiscardFree(owner, opponent *Player, kingdom *Kingdom, cardID string) bool {
	if owner == nil || !IsCard(cardID) {
		return false
	}
	card := MustCard(cardID)
	isAction := card.HasType(CardTypeAction)
	isTreasure := card.HasType(CardTypeTreasure)
	if !isAction && !isTreasure {
		return false
	}
	idx := -1
	for i := len(owner.Discard) - 1; i >= 0; i-- {
		if owner.Discard[i] == cardID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}
	owner.Discard = append(owner.Discard[:idx], owner.Discard[idx+1:]...)
	owner.CardsInPlay = append(owner.CardsInPlay, cardID)
	if isAction {
		if card.PlayAction != nil {
			card.PlayAction(owner, opponent, kingdom)
		}
	} else if card.PlayTreasureFull != nil {
		card.PlayTreasureFull(owner, opponent, kingdom, 1)
	} else if card.PlayTreasure != nil {
		card.PlayTreasure(owner, 1)
	}
	return true
}

// JunkRank returns the Dark Ages junk rank of a card (verbatim
// darkagesJunkRank semantics): Curse and Ruins rank 0, Victory and
// Shelter rank 1, everything else ranks 2. Unknown IDs rank 2
// instead of panicking (darkagesJunkRank called MustCard).
//
// Note JunkRank<=1 is NOT the same predicate as IsJunkTrash: the
// canonical junk predicate below is the union of three old variants
// and additionally counts Copper and any card costing <=$2. See
// docs/common-mechanics.md.
func JunkRank(id string) int {
	if id == "curse" {
		return 0
	}
	if !IsCard(id) {
		return 2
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

// IsJunkTrash is the ONE canonical junk predicate: the union of the
// three old hand-trash heuristics —
//
//   - darkagesIsJunk (JunkRank<=1): Curse, Ruins, any Victory, Shelter;
//   - darkagesIsLowValueTrash: Curse, Estate, Copper, Ruins, Shelter,
//     or any card with Cost <={$2};
//   - the inline Chapel predicate in cards_base.go: Curse, Estate,
//     Copper, Ruins, Shelter, or Victory with Cost <={$2}.
//
// The union simplifies to: Curse or Copper (by ID), or a Ruins /
// Shelter / Victory card, or any card costing <={$2}. Unknown IDs are
// never junk. Consequences worth knowing (full deviation table in
// docs/common-mechanics.md): Duchy/Province/Gardens count as junk
// (Victory at any cost, from darkagesIsJunk), and cheap Actions such
// as Pawn/Chapel/Moat count as junk (Cost<={$2}, from
// darkagesIsLowValueTrash) even though neither darkagesIsJunk nor the
// Chapel predicate counted them.
func IsJunkTrash(id string) bool {
	switch id {
	case "curse", "copper":
		return true
	}
	if !IsCard(id) {
		return false
	}
	card := MustCard(id)
	if card.HasType(CardTypeRuins) || card.HasType(CardTypeShelter) || card.HasType(CardTypeVictory) {
		return true
	}
	return card.Cost <= 2
}

// JunkCountInHand returns the number of cards in p's hand satisfying
// IsJunkTrash. A nil player counts 0.
func JunkCountInHand(p *Player) int {
	if p == nil {
		return 0
	}
	total := 0
	for id, n := range p.Hand {
		if n > 0 && IsJunkTrash(id) {
			total += n
		}
	}
	return total
}

// DiscardJunkUpTo discards up to n junk cards from owner's hand and
// returns how many were discarded. Canonical order is the Dark Ages
// one: repeatedly take the alphabetically first junk card in hand
// (SortedHandIDs order, IsJunkTrash predicate) and discard one copy.
// It stops early when no junk remains or a discard fails; n<=0 or a
// nil owner discards nothing.
//
// Deviation from darkagesDiscardJunkUpTo: the predicate is the union
// IsJunkTrash (the old code used darkagesIsJunk, which excludes
// Copper and cheap non-Victory cards), and the discard goes through
// the internal discardCardFromHand so OnDiscardEffect sees the real
// opponent/kingdom (the old code used the public DiscardCardFromHand,
// which passes nil for both). Discard priorities are deliberately NOT
// consulted — junk-first alphabetical is the Dark Ages behaviour the
// strategy was tuned against; see docs/common-mechanics.md.
func DiscardJunkUpTo(owner, opponent *Player, kingdom *Kingdom, n int) int {
	if owner == nil || n <= 0 {
		return 0
	}
	discarded := 0
	for discarded < n {
		found := ""
		for _, id := range SortedHandIDs(owner) {
			if IsJunkTrash(id) {
				found = id
				break
			}
		}
		if found == "" || !owner.discardCardFromHand(found, 1, opponent, kingdom) {
			break
		}
		discarded++
	}
	return discarded
}

// WeakestInHand returns the heuristically weakest card in p's hand
// using renaissanceWeakestInHand's scoring verbatim: score =
// Cost*10, minus 1000 for Curse, minus 100 for Victory cards, minus
// 50 for Copper; the lowest score wins and ties break alphabetically.
// Unknown hand IDs are skipped. A nil player or an empty hand returns
// "". (Weakest is a ranking, not the IsJunkTrash predicate: a Silver
// can be the weakest card in hand without being junk.)
func WeakestInHand(p *Player) string {
	if p == nil {
		return ""
	}
	best := ""
	bestScore := 1 << 30
	for cardID, count := range p.Hand {
		if count <= 0 || !IsCard(cardID) {
			continue
		}
		card := MustCard(cardID)
		score := card.Cost * 10
		switch {
		case cardID == "curse":
			score -= 1000
		case card.HasType(CardTypeVictory):
			score -= 100
		case cardID == "copper":
			score -= 50
		}
		if score < bestScore || (score == bestScore && cardID < best) {
			best, bestScore = cardID, score
		}
	}
	return best
}
