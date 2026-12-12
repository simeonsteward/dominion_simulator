package core

import "testing"

func TestFairgroundsScoresDistinctCards(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Cards = map[string]int{
		"fairgrounds": 1,
		"copper":      1,
		"silver":      1,
		"gold":        1,
		"estate":      1,
		"duchy":       1,
		"province":    1,
		"village":     1,
		"smithy":      1,
		"market":      1,
		"festival":    1,
	}
	if vp := MustCard("fairgrounds").Points(p); vp != 4 {
		t.Fatalf("expected fairgrounds VP 4, got %d", vp)
	}
}

func TestFortuneTellerTopdecksVictory(t *testing.T) {
	p, o, k := newTestPlayers()
	o.Deck = []string{"copper", "silver", "estate", "gold"}
	MustCard("fortune_teller").PlayAction(p, o, k)
	if len(o.Deck) == 0 || o.Deck[0] != "estate" {
		t.Fatalf("expected estate to be topdecked, got %v", o.Deck)
	}
}

func TestHornOfPlentyGainsUpToDistinctNamedCount(t *testing.T) {
	// Wiki: worth $0; gain a card costing up to $1 per differently
	// *named* card in play, counting Horn itself. Cards in play here:
	// village x2 + smithy = 2 distinct names, + Horn = limit 3.
	// (Distinct *types* would be only 2 — Action + Treasure — and would
	// gain nothing under the test BuyPriority, so this also pins
	// names-not-types and up-to-not-exactly.)
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"village", "village", "smithy"}
	MustCard("horn_of_plenty").PlayTreasureFull(p, o, k, 1)
	if p.Coins != 0 {
		t.Fatalf("horn of plenty is worth $0, got %d coins", p.Coins)
	}
	if p.Cards["silver"] != 1 {
		t.Fatalf("expected silver (cost 3, at the limit) gained, cards=%v discard=%v", p.Cards, p.Discard)
	}
}

func TestMultiTypeCardsAreCountedForVP(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Cards["harem"] = 1
	p.Cards["nobles"] = 1
	p.Cards["mill"] = 1
	p.Cards["island"] = 1
	if vp := p.VP(); vp != 7 {
		t.Fatalf("expected multi-type VP total 7, got %d", vp)
	}
}
