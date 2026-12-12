package core

import (
	"math/rand"
	"slices"
	"sort"
)

func totalInHand(p *Player) int {
	total := 0
	for _, n := range p.Hand {
		total += n
	}
	return total
}

// If no discard priority given, a sensible default is to
// - Discard curse or victory only cards
// - Discard based off of backwards treasure play priority
// - Discard based off of backwards action play priority
// - Discard based off of backwards buy priority
// - Discard arbitrary card
// Otherwise, the player has no cards to discard return ""
func chooseDiscardCard(p *Player, opponent *Player, kingdom *Kingdom, beneficial bool) string {
	var ordered []CardCondition
	if beneficial {
		ordered = p.Priorities.BeneficialDiscardPriority
		if len(ordered) == 0 {
			ordered = p.Priorities.DiscardPriority
		}
	} else {
		ordered = p.Priorities.MandatoryDiscardPriority
		if len(ordered) == 0 {
			ordered = p.Priorities.DiscardPriority
		}
	}
	for _, priority := range ordered {
		if p.Hand[priority.CardID] > 0 && priority.Condition(p, opponent, kingdom) {
			return priority.CardID
		}
	}

	for cardID, count := range p.Hand {
		if count <= 0 {
			continue
		}
		card := MustCard(cardID)
		if card.ID == "curse" || card.HasType(CardTypeVictory) {
			return cardID
		}
	}
	for _, priority := range slices.Backward(p.Priorities.TreasurePlayPriority) {
		if p.Hand[priority.CardID] > 0 && priority.Condition(p, opponent, kingdom) {
			return priority.CardID
		}
	}
	for _, priority := range slices.Backward(p.Priorities.ActionPlayPriority) {
		if p.Hand[priority.CardID] > 0 && priority.Condition(p, opponent, kingdom) {
			return priority.CardID
		}
	}
	for _, priority := range slices.Backward(p.Priorities.BuyPriority) {
		if p.Hand[priority.CardID] > 0 && priority.Condition(p, opponent, kingdom) {
			return priority.CardID
		}
	}
	for cardID, count := range p.Hand {
		if count > 0 {
			return cardID
		}
	}
	return ""
}

func revealTopNCards(p *Player, n int) []string {
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		cardID, ok := p.RemoveTopDeck()
		if !ok {
			break
		}
		out = append(out, cardID)
	}
	return out
}

func gainByExactCost(kingdom *Kingdom, cost int) string {
	candidates := make([]string, 0)
	// Supply pile IDs plus ordered-queue fronts (see ordered.go):
	// only fronts of queued groups are gainable.
	for _, cardID := range kingdom.candidateSupplyIDs() {
		if !kingdom.PileAvailable(cardID) {
			continue
		}
		card := MustCard(cardID)
		// Gaining is not buying: skip potion/debt cards (see chooseBuyUpToCost).
		if card.PotionCost > 0 || card.DebtCost > 0 {
			continue
		}
		// Wave 6: exact match is on the trait-adjusted EffectiveCost,
		// not the printed Cost (a Cheap-traited $4 pile counts as $3).
		if kingdom.EffectiveCost(cardID) == cost {
			candidates = append(candidates, cardID)
		}
	}
	sort.Strings(candidates)
	if len(candidates) == 0 {
		return ""
	}
	return candidates[0]
}

func mostCommonCard(p *Player) string {
	bestID := ""
	bestN := -1
	for id, n := range p.Cards {
		if n > bestN {
			bestN = n
			bestID = id
		}
	}
	return bestID
}

// emptyPileCount returns the number of supply piles with no cards left,
// including emptied ordered queues (each queue counts as one pile; split
// queues count only when fully empty).
func emptyPileCount(k *Kingdom) int {
	if k == nil {
		return 0
	}
	count := 0
	for _, pile := range k.Supply {
		if pile.Count <= 0 {
			count++
		}
	}
	for _, queue := range k.OrderedQueues {
		if len(queue) == 0 {
			count++
		}
	}
	return count
}

// countInPlay counts cards in play for p. With no card IDs it returns the
// total number of cards in play; with one or more card IDs it returns the
// total number of copies of those cards in play.
func countInPlay(p *Player, cardIDs ...string) int {
	if len(cardIDs) == 0 {
		return len(p.CardsInPlay)
	}
	total := 0
	for _, id := range p.CardsInPlay {
		for _, want := range cardIDs {
			if id == want {
				total++
			}
		}
	}
	return total
}

// distinctInPlayCount returns the number of distinct card IDs in play for p.
// If one or more card types are given, only cards of those types are counted
// (unknown IDs are skipped rather than panicking via MustCard).
func distinctInPlayCount(p *Player, types ...CardType) int {
	seen := map[string]bool{}
	for _, id := range p.CardsInPlay {
		if len(types) > 0 {
			if !IsCard(id) {
				continue
			}
			card := MustCard(id)
			matches := false
			for _, t := range types {
				if card.HasType(t) {
					matches = true
					break
				}
			}
			if !matches {
				continue
			}
		}
		seen[id] = true
	}
	return len(seen)
}

// discardDownTo discards cards from p's hand (using the mandatory discard
// priorities via chooseDiscardCard) until p's hand has n cards or cannot be
// reduced further. It returns the number of cards discarded.
func discardDownTo(p *Player, opponent *Player, kingdom *Kingdom, n int) int {
	discarded := 0
	for totalInHand(p) > n {
		cardID := chooseDiscardCard(p, opponent, kingdom, false)
		if cardID == "" || !p.discardCardFromHand(cardID, 1, opponent, kingdom) {
			break
		}
		discarded++
	}
	return discarded
}

// AttackBlocked reports whether attacks should be treated as blocked for
// defender. Heuristic scope (string checks only; never panics on unknown
// IDs): true if defender's Hand contains "moat", or defender's CardsInPlay
// or DurationMat contains "lighthouse", "guardian", or "champion". A moat in
// play, or a lighthouse/guardian/champion only in hand, does not block. A
// nil defender is never blocked. Card files call this at the start of an
// attack effect to decide whether to apply the attack to the opponent.
func AttackBlocked(defender *Player) bool {
	if defender == nil {
		return false
	}
	if defender.Hand["moat"] > 0 {
		return true
	}
	for _, id := range defender.CardsInPlay {
		switch id {
		case "lighthouse", "guardian", "champion":
			return true
		}
	}
	for _, id := range defender.DurationMat {
		switch id {
		case "lighthouse", "guardian", "champion":
			return true
		}
	}
	return false
}

// BoonDeckIDs and HexDeckIDs list the wiki Boon/Hex card IDs for the
// Boon/Hex decks. Plug-in (card file) init() functions append their IDs
// here; the engine only shuffles a copy into each Kingdom on first use
// (see ensureBoonHexDecks) and pops IDs via DrawBoon/DrawHex. The cards
// themselves are registered by the plug-in phase.
var BoonDeckIDs []string
var HexDeckIDs []string

func shuffledCopy(ids []string) []string {
	out := append([]string{}, ids...)
	rand.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// ensureBoonHexDecks lazily populates k.Boons/k.Hexes with shuffled copies
// of BoonDeckIDs/HexDeckIDs, once per kingdom. Kingdoms created before any
// IDs were registered still pick them up if no draw has happened yet.
func (k *Kingdom) ensureBoonHexDecks() {
	if k == nil {
		return
	}
	if !k.boonDeckOK {
		k.Boons = shuffledCopy(BoonDeckIDs)
		k.boonDeckOK = true
	}
	if !k.hexDeckOK {
		k.Hexes = shuffledCopy(HexDeckIDs)
		k.hexDeckOK = true
	}
}

// DrawBoon pops (removes) one Boon ID from k's Boon deck — the front of the
// slice is the top, matching the deck convention — and returns it. It
// returns false if the deck is empty or no Boon IDs are registered. p is
// reserved for future use (who drew); the mechanism only pops an ID.
func DrawBoon(p *Player, k *Kingdom) (string, bool) {
	if k == nil {
		return "", false
	}
	k.ensureBoonHexDecks()
	if len(k.Boons) == 0 {
		return "", false
	}
	id := k.Boons[0]
	k.Boons = k.Boons[1:]
	return id, true
}

// DrawHex pops (removes) one Hex ID from k's Hex deck. See DrawBoon.
func DrawHex(p *Player, k *Kingdom) (string, bool) {
	if k == nil {
		return "", false
	}
	k.ensureBoonHexDecks()
	if len(k.Hexes) == 0 {
		return "", false
	}
	id := k.Hexes[0]
	k.Hexes = k.Hexes[1:]
	return id, true
}

// topDeckFromDiscard moves one copy of cardID from p's discard pile to the
// top of p's deck. The most recently discarded copy is moved. Cards (total
// owned) is unchanged, as the card is already owned.
func topDeckFromDiscard(p *Player, cardID string) bool {
	for i := len(p.Discard) - 1; i >= 0; i-- {
		if p.Discard[i] == cardID {
			p.Discard = append(p.Discard[:i], p.Discard[i+1:]...)
			p.Deck = append([]string{cardID}, p.Deck...)
			return true
		}
	}
	return false
}
