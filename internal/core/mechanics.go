package core

import (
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
func chooseDiscardCard(p *Player, opponent *Player, kingdom *Kingdom) string {
	for _, priority := range p.Priorities.DiscardPriority {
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
	for cardID, pile := range kingdom.Supply {
		if pile.Count > 0 && MustCard(cardID).Cost == cost {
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

