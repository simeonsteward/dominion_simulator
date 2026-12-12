package core

import "testing"

func TestHaremScoresAndPlaysTreasure(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Cards["harem"] = 1
	if vp := p.VP(); vp != 2 {
		t.Fatalf("expected 2 VP from harem, got %d", vp)
	}
	p.Hand["harem"] = 1
	if !p.PlayTreasureFromHand("harem", 1) {
		t.Fatal("expected to play harem")
	}
	if p.Coins != 2 {
		t.Fatalf("expected +2 coins from harem, got %d", p.Coins)
	}
}

func TestBridgeReducesPurchaseCost(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["bridge"] = 1
	p.Cards["bridge"] = 1
	p.Coins = 7
	p.Actions = 1
	p.Buys = 1
	MustCard("bridge").PlayAction(p, o, k)
	if p.CostReduction != 1 {
		t.Fatalf("expected cost reduction 1, got %d", p.CostReduction)
	}
	// Gold costs 6, should cost 5 with Bridge.
	p.Priorities.BuyPriority = []CardCondition{{CardID: "gold", Condition: func(_ *Player, _ *Player, _ *Kingdom) bool { return true }}}
	p.PurchasePhase(o, k)
	if p.Coins != 3 {
		t.Fatalf("expected to spend 5 coins on gold after +1 from bridge, got remaining=%d", p.Coins)
	}
}

func TestMiningVillageCleanupTrashesForCoins(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper"}
	p.Cards["mining_village"] = 1
	p.CardsInPlay = append(p.CardsInPlay, "mining_village")
	// PlayAction now only draws/actions; the trash+$2 happens at cleanup.
	MustCard("mining_village").PlayAction(p, o, k)
	if p.Coins != 0 || p.Cards["mining_village"] != 1 {
		t.Fatalf("play should not cash out yet: coins=%d cards=%d", p.Coins, p.Cards["mining_village"])
	}
	MustCard("mining_village").CleanupEffect(p, o, k)
	if p.Coins != 2 {
		t.Fatalf("expected +2 coins from cleanup trash, got %d", p.Coins)
	}
	if p.Cards["mining_village"] != 0 {
		t.Fatalf("expected mining village ownership dropped, got %d", p.Cards["mining_village"])
	}
	if k.Trash["mining_village"] != 1 {
		t.Fatalf("expected mining village in trash, got %d", k.Trash["mining_village"])
	}
	for _, id := range p.CardsInPlay {
		if id == "mining_village" {
			t.Fatal("expected mining village removed from play")
		}
	}
}

func TestMiningVillageFullTurnTrashesAtCleanup(t *testing.T) {
	// Full Turn (not a direct CleanupEffect call): Mining Village is
	// played, then Wave-3 cleanup must honour its CleanupEffect so the
	// copy goes to the trash exactly once and NOT also to discard.
	// (Its +$2 is granted inside CleanupEffect, then cleanup resets
	// Coins to 0 as usual, so Coins is not asserted here.)
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{
		Name:                 "p",
		ActionPlayPriority:   []CardCondition{{CardID: "mining_village", Condition: always()}},
		TreasurePlayPriority: []CardCondition{{CardID: "copper", Condition: always()}},
	}
	p.Hand["mining_village"] = 1
	p.Cards["mining_village"] = 1
	p.Deck = obsDeckOf("copper", 10)
	p.Actions = 1
	p.Turn(o, k)
	if k.Trash["mining_village"] != 1 || p.Cards["mining_village"] != 0 {
		t.Fatalf("mining village should be trashed once: trash=%d cards=%v", k.Trash["mining_village"], p.Cards)
	}
	if countID(p.Discard, "mining_village") != 0 || countID(p.Deck, "mining_village") != 0 || p.Hand["mining_village"] != 0 {
		t.Fatalf("mining village must not be in discard/deck/hand: discard=%v deck=%v hand=%v", p.Discard, p.Deck, p.Hand)
	}
}

func TestMinionChoicePolicyDefaultCoinsBelowFive(t *testing.T) {
	// Default heuristic: Coins < 5 chooses the "coins" mode.
	p, o, k := newTestPlayers()
	p.Coins = 4
	p.Hand["copper"] = 1
	p.Hand["silver"] = 1
	p.Cards["copper"], p.Cards["silver"] = 1, 1
	p.Deck = obsDeckOf("copper", 10)
	o.Hand["copper"] = 5
	MustCard("minion").PlayAction(p, o, k)
	if p.Actions != 1 || p.Coins != 6 {
		t.Fatalf("default minion (coins<5): expected +1 Action and +$2, actions=%d coins=%d", p.Actions, p.Coins)
	}
	if p.Hand["copper"] != 1 || p.Hand["silver"] != 1 || len(p.Discard) != 0 || len(p.Deck) != 10 {
		t.Fatalf("default minion (coins<5) must not discard hand, hand=%v discard=%v deck=%d", p.Hand, p.Discard, len(p.Deck))
	}
	if totalInHand(o) != 5 {
		t.Fatalf("default minion (coins<5) must not attack, opponent hand=%v", o.Hand)
	}
}

func TestMinionChoicePolicyDefaultDiscardHandAtFive(t *testing.T) {
	// Default heuristic: Coins >= 5 chooses the "discard_hand" mode.
	p, o, k := newTestPlayers()
	p.Coins = 5
	for _, id := range []string{"estate", "duchy", "copper", "silver", "gold"} {
		p.Hand[id] = 1
		p.Cards[id] = 1
	}
	p.Deck = obsDeckOf("copper", 10)
	o.Hand["copper"] = 5
	o.Cards["copper"] = 5
	o.Deck = obsDeckOf("silver", 10)
	MustCard("minion").PlayAction(p, o, k)
	if p.Actions != 1 || p.Coins != 5 {
		t.Fatalf("default minion (coins>=5): expected no coins, actions=%d coins=%d", p.Actions, p.Coins)
	}
	for _, id := range []string{"estate", "duchy", "copper", "silver", "gold"} {
		if countID(p.Discard, id) != 1 {
			t.Fatalf("default minion (coins>=5) must discard %s, discard=%v", id, p.Discard)
		}
	}
	if p.Hand["copper"] != 4 || totalInHand(p) != 4 {
		t.Fatalf("default minion (coins>=5) must draw 4 after discarding, hand=%v", p.Hand)
	}
	// Attack part: opponent with 5 cards discards and redraws 4.
	if countID(o.Discard, "copper") != 5 || o.Hand["silver"] != 4 {
		t.Fatalf("default minion attack must make opponent discard+redraw, hand=%v discard=%v", o.Hand, o.Discard)
	}
}

func TestMinionChoicePolicyOverrideCoinsAtFive(t *testing.T) {
	// Override: ModePriority "coins" forces +$2 even with >= 5 coins,
	// where the default heuristic would discard the hand.
	p, o, k := newTestPlayers()
	p.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "minion", Condition: always()}, Mode: "coins"},
	}
	p.Coins = 5
	p.Hand["copper"] = 1
	p.Hand["silver"] = 1
	p.Cards["copper"], p.Cards["silver"] = 1, 1
	p.Deck = obsDeckOf("copper", 10)
	o.Hand["copper"] = 5
	MustCard("minion").PlayAction(p, o, k)
	if p.Actions != 1 || p.Coins != 7 {
		t.Fatalf("minion coins override: expected +1 Action and +$2, actions=%d coins=%d", p.Actions, p.Coins)
	}
	if p.Hand["copper"] != 1 || p.Hand["silver"] != 1 || len(p.Discard) != 0 || len(p.Deck) != 10 {
		t.Fatalf("minion coins override must keep hand and deck, hand=%v discard=%v deck=%d", p.Hand, p.Discard, len(p.Deck))
	}
	if totalInHand(o) != 5 || len(o.Discard) != 0 {
		t.Fatalf("minion coins override must not attack, opponent hand=%v discard=%v", o.Hand, o.Discard)
	}
}

func TestStewardChoicePolicyDefaultTrashAndDraw(t *testing.T) {
	// Default heuristic: >= 2 trashable (Curse/Estate/Copper) -> trash
	// 2 via the junk-first trash priorities; otherwise draw 2.
	p, o, k := newTestPlayers()
	p.Hand["curse"] = 1
	p.Hand["estate"] = 1
	p.Hand["copper"] = 1
	p.Cards["curse"], p.Cards["estate"], p.Cards["copper"] = 1, 1, 1
	p.Deck = []string{"silver", "silver", "silver"}
	MustCard("steward").PlayAction(p, o, k)
	if k.Trash["curse"] != 1 || k.Trash["estate"] != 1 || k.Trash["copper"] != 0 {
		t.Fatalf("default steward must trash curse+estate, trash=%v", k.Trash)
	}
	if p.Hand["copper"] != 1 || p.Hand["silver"] != 0 || len(p.Deck) != 3 || p.Coins != 0 {
		t.Fatalf("default steward trash mode must not draw, hand=%v deck=%v coins=%d", p.Hand, p.Deck, p.Coins)
	}

	p2, o2, k2 := newTestPlayers()
	p2.Hand["silver"] = 1
	p2.Hand["gold"] = 1
	p2.Cards["silver"], p2.Cards["gold"] = 1, 1
	p2.Deck = []string{"copper", "copper", "copper"}
	MustCard("steward").PlayAction(p2, o2, k2)
	if len(k2.Trash) != 0 || p2.Hand["copper"] != 2 || len(p2.Deck) != 1 || p2.Coins != 0 {
		t.Fatalf("default steward draw mode must draw 2 and trash nothing, hand=%v deck=%v trash=%v coins=%d", p2.Hand, p2.Deck, k2.Trash, p2.Coins)
	}
}

func TestStewardChoicePolicyOverrideCoins(t *testing.T) {
	// Override: ModePriority "coins" forces +$2 even with >= 2
	// trashable cards, where the default heuristic would trash 2.
	p, o, k := newTestPlayers()
	p.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "steward", Condition: always()}, Mode: "coins"},
	}
	p.Hand["curse"] = 1
	p.Hand["estate"] = 1
	p.Hand["copper"] = 1
	p.Cards["curse"], p.Cards["estate"], p.Cards["copper"] = 1, 1, 1
	p.Deck = []string{"silver", "silver"}
	MustCard("steward").PlayAction(p, o, k)
	if p.Coins != 2 || len(k.Trash) != 0 {
		t.Fatalf("steward coins override: expected +$2 and no trash, coins=%d trash=%v", p.Coins, k.Trash)
	}
	if p.Hand["curse"] != 1 || p.Hand["estate"] != 1 || p.Hand["copper"] != 1 || len(p.Deck) != 2 {
		t.Fatalf("steward coins override must keep hand and deck, hand=%v deck=%v", p.Hand, p.Deck)
	}
}

func TestMiningVillageChoicePolicyDeny(t *testing.T) {
	// Deny: a MayPriority entry whose condition is false refuses the
	// optional trash, leaving the copy in play (cleanup then discards
	// it normally) with no trash and no coins.
	p, o, k := newTestPlayers()
	p.Priorities.MayPriority = []CardCondition{{CardID: "mining_village", Condition: neverCond()}}
	p.Cards["mining_village"] = 1
	p.CardsInPlay = []string{"mining_village"}
	MustCard("mining_village").CleanupEffect(p, o, k)
	if p.Coins != 0 || len(k.Trash) != 0 {
		t.Fatalf("denied mining village must not trash or pay coins, coins=%d trash=%v", p.Coins, k.Trash)
	}
	if p.Cards["mining_village"] != 1 || countID(p.CardsInPlay, "mining_village") != 1 {
		t.Fatalf("denied mining village must stay owned and in play, cards=%v inPlay=%v", p.Cards, p.CardsInPlay)
	}
}

func TestDukeScoresByDuchies(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Cards["duke"] = 1
	p.Cards["duchy"] = 3
	if vp := MustCard("duke").Points(p); vp != 3 {
		t.Fatalf("expected duke to score 3, got %d", vp)
	}
}
