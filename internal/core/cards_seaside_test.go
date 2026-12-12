package core

import "testing"

func TestWharfSetsNextTurnBonuses(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "silver", "gold", "estate"}
	before := totalInHand(p)
	MustCard("wharf").PlayAction(p, o, k)
	if totalInHand(p) != before+2 {
		t.Fatalf("expected +2 cards now from wharf")
	}
	if p.Buys < 1 || p.NextTurnCards != 2 || p.NextTurnBuys != 1 {
		t.Fatalf("unexpected wharf duration state: buys=%d nextCards=%d nextBuys=%d", p.Buys, p.NextTurnCards, p.NextTurnBuys)
	}
}

func TestIslandExilesHandCardAndSelf(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["estate"] = 1
	p.Cards["estate"] = 1
	p.Cards["island"] = 1
	MustCard("island").PlayAction(p, o, k)
	if p.Hand["estate"] != 0 || len(p.Exile) != 1 || p.Exile[0] != "estate" {
		t.Fatalf("hand card should be exiled (Island mat stand-in), hand=%v exile=%v", p.Hand, p.Exile)
	}
	if k.Trash["estate"] != 0 || p.Cards["estate"] != 1 {
		t.Fatal("exiled card must not be trashed and stays owned")
	}
	// Engine moves the played Island to CardsInPlay after PlayAction.
	p.CardsInPlay = append(p.CardsInPlay, "island")
	MustCard("island").CleanupEffect(p, o, k)
	foundIsland := false
	for _, id := range p.Exile {
		if id == "island" {
			foundIsland = true
		}
	}
	if !foundIsland {
		t.Fatalf("island should be in Exile after cleanup, exile=%v", p.Exile)
	}
	for _, id := range p.CardsInPlay {
		if id == "island" {
			t.Fatal("island should no longer be in play")
		}
	}
	// VP still counts: Island 2 + Estate 1, all ownership unchanged.
	if p.Cards["island"] != 1 || p.VP() != 3 {
		t.Fatalf("expected VP 3 from owned island+estate, got cards=%d vp=%d", p.Cards["island"], p.VP())
	}
}

func TestIslandFullTurnExilesIslandAndChosenCard(t *testing.T) {
	// Full Turn (not a direct CleanupEffect call): Island exiles the
	// chosen Estate at play, and Wave-3 cleanup must honour Island's
	// CleanupEffect removal so the Island copy lands in Exile exactly
	// once and NOT also in the discard pile.
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{
		Name:                 "p",
		ActionPlayPriority:   []CardCondition{{CardID: "island", Condition: always()}},
		TreasurePlayPriority: []CardCondition{{CardID: "copper", Condition: always()}},
		TrashPriority:        []CardCondition{{CardID: "estate", Condition: always()}},
	}
	p.Hand["island"] = 1
	p.Hand["estate"] = 1
	p.Cards["island"] = 1
	p.Cards["estate"] = 1
	p.Deck = obsDeckOf("copper", 10)
	p.Actions = 1
	p.Turn(o, k)
	if countID(p.Exile, "estate") != 1 || countID(p.Exile, "island") != 1 {
		t.Fatalf("island+estate should each be in Exile exactly once, exile=%v", p.Exile)
	}
	if countID(p.Discard, "estate") != 0 || countID(p.Discard, "island") != 0 {
		t.Fatalf("neither card may be in discard, discard=%v", p.Discard)
	}
	if k.Trash["estate"] != 0 || k.Trash["island"] != 0 {
		t.Fatalf("neither card may be trashed, trash=%v", k.Trash)
	}
	if p.Cards["island"] != 1 || p.Cards["estate"] != 1 || p.VP() != 3 {
		t.Fatalf("ownership/VP unchanged: cards=%v vp=%d", p.Cards, p.VP())
	}
	if len(p.CardsInPlay) != 0 {
		t.Fatalf("no cards should remain in play, got %v", p.CardsInPlay)
	}
}

func TestHavenSetAsideAndDurationReturnsCard(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["haven"] = 1
	p.Hand["estate"] = 1
	p.Cards["haven"] = 1
	p.Cards["estate"] = 1
	p.Deck = []string{"silver"}
	MustCard("haven").PlayAction(p, o, k)
	// Drew the Silver, set the Estate aside, Haven on DurationMat.
	if p.Hand["estate"] != 0 || len(p.SetAside) != 1 || p.SetAside[0] != "estate" {
		t.Fatalf("chosen card should be set aside: hand=%v setAside=%v", p.Hand, p.SetAside)
	}
	if len(p.DurationMat) != 1 || p.DurationMat[0] != "haven" {
		t.Fatalf("haven itself should be on DurationMat, got %v", p.DurationMat)
	}
	if p.NextTurnCards != 0 {
		t.Fatalf("haven must not use NextTurnCards any more, got %d", p.NextTurnCards)
	}
	if p.Cards["estate"] != 1 || p.Actions != 1 || p.Hand["silver"] != 1 {
		t.Fatalf("play bonuses/ownership wrong: actions=%d hand=%v cards=%v", p.Actions, p.Hand, p.Cards)
	}
	// Next-turn DurationEffect returns the first SetAside entry and
	// removes the mat entry.
	MustCard("haven").DurationEffect(p, o, k)
	if p.Hand["estate"] != 1 || len(p.SetAside) != 0 || len(p.DurationMat) != 0 {
		t.Fatalf("duration should return card and drop mat entry: hand=%v setAside=%v mat=%v", p.Hand, p.SetAside, p.DurationMat)
	}
}

func TestHavenFullTurnsReturnSetAsideCard(t *testing.T) {
	// Two full Turns: Turn 1 plays Haven (Estate set aside, Haven
	// retained on DurationMat across cleanup); Turn 2's DurationEffect
	// returns the Estate to hand, after which it is discarded at
	// Turn 2 cleanup. Deck is all Coppers (deep enough to avoid a
	// reshuffle) so the Estate's zones are unambiguous.
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{
		Name:                 "p",
		ActionPlayPriority:   []CardCondition{{CardID: "haven", Condition: always()}},
		TreasurePlayPriority: []CardCondition{{CardID: "copper", Condition: always()}},
		TrashPriority:        []CardCondition{{CardID: "estate", Condition: always()}},
	}
	p.Hand["haven"] = 1
	p.Hand["estate"] = 1
	p.Cards["haven"] = 1
	p.Cards["estate"] = 1
	p.Deck = obsDeckOf("copper", 20)
	p.Actions = 1
	p.Turn(o, k)
	if len(p.SetAside) != 1 || p.SetAside[0] != "estate" {
		t.Fatalf("after turn 1 estate should be set aside, got %v", p.SetAside)
	}
	if len(p.DurationMat) != 1 || p.DurationMat[0] != "haven" || p.NextTurnCards != 0 {
		t.Fatalf("after turn 1 haven mat/nextTurn wrong: mat=%v next=%d", p.DurationMat, p.NextTurnCards)
	}
	if len(p.CardsInPlay) != 1 || p.CardsInPlay[0] != "haven" {
		t.Fatalf("haven copy should be retained in play, got %v", p.CardsInPlay)
	}
	if totalInHand(p) != 5 || p.Hand["estate"] != 0 {
		t.Fatalf("after turn 1 hand should be the drawn 5 without estate, hand=%v", p.Hand)
	}
	p.Turn(o, k)
	if len(p.SetAside) != 0 || len(p.DurationMat) != 0 {
		t.Fatalf("after turn 2 set-aside/mat should be empty: setAside=%v mat=%v", p.SetAside, p.DurationMat)
	}
	// The returned Estate was in hand at Turn 2 start and discarded at
	// Turn 2 cleanup; the Haven copy (mat entry gone) is discarded too.
	if countID(p.Discard, "estate") != 1 || countID(p.Discard, "haven") != 1 {
		t.Fatalf("estate+haven should be in discard exactly once each, discard=%v", p.Discard)
	}
	if p.Hand["estate"] != 0 {
		t.Fatalf("estate should have been discarded at turn-2 cleanup, hand=%v", p.Hand)
	}
}

func TestSeaHagBlockedByMoat(t *testing.T) {
	p, o, k := newTestPlayers()
	o.Hand["moat"] = 1
	o.Deck = []string{"copper"}
	MustCard("sea_hag").PlayAction(p, o, k)
	if len(o.Deck) != 1 || o.Deck[0] != "copper" || o.Cards["curse"] != 0 {
		t.Fatalf("moat should block sea hag entirely, deck=%v curse=%d", o.Deck, o.Cards["curse"])
	}
}

func TestSeaHagTopdecksCurse(t *testing.T) {
	p, o, k := newTestPlayers()
	o.Deck = []string{"copper"}
	MustCard("sea_hag").PlayAction(p, o, k)
	if len(o.Deck) == 0 || o.Deck[0] != "curse" {
		t.Fatalf("expected curse on top of opponent deck, got %v", o.Deck)
	}
}
