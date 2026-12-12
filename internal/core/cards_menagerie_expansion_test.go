package core

import "testing"

// Horse: "+2 Cards, +1 Action" (return-to-pile approximated away).
func TestMenagerieHorseDrawsTwoAndAction(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "silver", "gold"}
	p.Hand = map[string]int{}
	MustCard("horse").PlayAction(p, o, k)
	if p.Actions != 1 {
		t.Fatalf("expected +1 Action, got %d actions", p.Actions)
	}
	if p.Hand["copper"] != 1 || p.Hand["silver"] != 1 {
		t.Fatalf("expected to draw copper+silver, hand=%v", p.Hand)
	}
}

// Bounty Hunter: exile-from-hand gives +$3 only when it is the sole copy
// of that card on the Exile mat.
func TestMenagerieBountyHunterExileCoinCondition(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["curse"] = 1
	p.Cards["curse"] = 1
	MustCard("bounty_hunter").PlayAction(p, o, k)
	if p.Coins != 3 {
		t.Fatalf("expected +3 coins for first exiled copy, got %d", p.Coins)
	}
	if menagerieExileCount(p, "curse") != 1 {
		t.Fatalf("expected curse on exile mat, exile=%v", p.Exile)
	}

	p2, o2, k2 := newTestPlayers()
	p2.Hand["curse"] = 1
	p2.Cards["curse"] = 1
	p2.Exile = []string{"curse"} // already a copy on the mat
	MustCard("bounty_hunter").PlayAction(p2, o2, k2)
	if p2.Coins != 0 {
		t.Fatalf("expected no coins when a copy is already exiled, got %d", p2.Coins)
	}
	if menagerieExileCount(p2, "curse") != 2 {
		t.Fatalf("expected second curse exiled, exile=%v", p2.Exile)
	}
}

// Sanctuary: "+1 Card, +1 Action, +1 Buy. You may Exile a card from your hand."
func TestMenagerieSanctuaryExilesFromHand(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["curse"] = 1
	p.Cards["curse"] = 1
	p.Deck = []string{"copper", "silver", "gold"}
	MustCard("sanctuary").PlayAction(p, o, k)
	// PlayAction is called directly, so Actions/Buys start at 0.
	if p.Actions != 1 || p.Buys != 1 {
		t.Fatalf("expected +1 Action/+1 Buy, got actions=%d buys=%d", p.Actions, p.Buys)
	}
	if menagerieExileCount(p, "curse") != 1 {
		t.Fatalf("expected curse exiled from hand, exile=%v hand=%v", p.Exile, p.Hand)
	}
	if p.Hand["copper"] < 1 {
		t.Fatalf("expected the +1 Card draw, hand=%v", p.Hand)
	}
}

// Black Cat: approximated PlayAction gives the opponent a Curse.
func TestMenagerieBlackCatGivesCurse(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "silver", "gold"}
	p.Hand = map[string]int{}
	before := o.Cards["curse"]
	MustCard("black_cat").PlayAction(p, o, k)
	if o.Cards["curse"] != before+1 {
		t.Fatalf("expected opponent to gain a curse, got %d", o.Cards["curse"]-before)
	}
	if p.Hand["copper"] != 1 || p.Hand["silver"] != 1 {
		t.Fatalf("expected +2 Cards, hand=%v", p.Hand)
	}
}

// Cavalry on-gain rider: gaining Cavalry draws 2 and gives +1 Buy
// (return-to-Action-phase half omitted — no ActionPhase hook).
func TestMenagerieCavalryOnGainDraws(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "silver", "gold"}
	p.Hand = map[string]int{}
	if !p.Gain(k, "cavalry", 1) {
		t.Fatal("gain cavalry should succeed")
	}
	if p.Cards["cavalry"] != 1 {
		t.Fatalf("expected to own cavalry, cards=%v", p.Cards)
	}
	if p.Buys != 1 {
		t.Fatalf("expected +1 Buy from on-gain, got %d", p.Buys)
	}
	if p.Hand["copper"] != 1 || p.Hand["silver"] != 1 {
		t.Fatalf("expected on-gain draw of copper+silver, hand=%v", p.Hand)
	}
	_ = o
}

// Stockpile: CleanupEffect exiles the played copy itself (removed from
// CardsInPlay, appended to Exile, Cards ownership unchanged).
func TestMenagerieStockpileCleanupExiles(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Cards["stockpile"] = 1
	p.CardsInPlay = []string{"stockpile"}
	MustCard("stockpile").CleanupEffect(p, o, k)
	if len(p.CardsInPlay) != 0 {
		t.Fatalf("expected stockpile removed from play, inPlay=%v", p.CardsInPlay)
	}
	if menagerieExileCount(p, "stockpile") != 1 {
		t.Fatalf("expected stockpile exiled at cleanup, exile=%v", p.Exile)
	}
	if p.Cards["stockpile"] != 1 {
		t.Fatalf("expected Cards unchanged (still owned), cards=%v", p.Cards)
	}

	// End-to-end through Cleanup(): the hook fires and the copy lands
	// on the Exile mat only — Wave-3 live-remainder cleanup does not
	// also discard it.
	p2, _, _ := newTestPlayers()
	p2.Cards["stockpile"] = 1
	p2.CardsInPlay = []string{"stockpile"}
	p2.Cleanup()
	if menagerieExileCount(p2, "stockpile") != 1 {
		t.Fatalf("expected stockpile exiled through Cleanup, exile=%v", p2.Exile)
	}
	if countID(p2.Discard, "stockpile") != 0 {
		t.Fatalf("expected no stockpile in discard after Cleanup, discard=%v", p2.Discard)
	}
}

// Supplies (full treasure): gains a Horse onto the deck through the
// supply (GainToTopDeck), not a hand-counted increment.
func TestMenagerieSuppliesGainsHorseToDeck(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper"}
	before := k.Supply["horse"].Count
	MustCard("supplies").PlayTreasureFull(p, o, k, 1)
	if p.Coins != 1 {
		t.Fatalf("expected $1 from Supplies, got %d coins", p.Coins)
	}
	if len(p.Deck) == 0 || p.Deck[0] != "horse" {
		t.Fatalf("expected horse on top of deck, deck=%v", p.Deck)
	}
	if p.Cards["horse"] != 1 {
		t.Fatalf("expected to own the gained horse, cards=%v", p.Cards)
	}
	if got := k.Supply["horse"].Count; got != before-1 {
		t.Fatalf("expected horse pile to lose one, before=%d after=%d", before, got)
	}
}

// Black Cat reaction inside Cardinal: the defender plays Black Cat
// from hand before the attack (draws 2), so the attacker gains a Curse.
// Reactions resolve before the AttackBlocked check.
func TestMenagerieBlackCatReactionInsideCardinal(t *testing.T) {
	p, o, k := newTestPlayers()
	o.Hand["black_cat"] = 1
	o.Cards["black_cat"] = 1
	o.Deck = []string{"copper", "silver", "gold", "estate"}
	before := p.Cards["curse"]
	MustCard("cardinal").PlayAction(p, o, k)
	if p.Cards["curse"] != before+1 {
		t.Fatalf("expected attacker to gain a curse from Black Cat reaction, got %d curses", p.Cards["curse"])
	}
	if o.Hand["black_cat"] != 0 {
		t.Fatalf("expected Black Cat played out of hand, hand=%v", o.Hand)
	}
	found := false
	for _, id := range o.CardsInPlay {
		if id == "black_cat" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected Black Cat in defender's play area, inPlay=%v", o.CardsInPlay)
	}
	if o.Hand["copper"] < 1 || o.Hand["silver"] < 1 {
		t.Fatalf("expected defender to draw 2 from Black Cat, hand=%v", o.Hand)
	}
}

// One Way via PlayViaWay: Way of the Sheep gives +$2 instead of the
// played Action's effect (PlayViaWay consumes no Action itself).
func TestMenagerieWayOfTheSheepViaPlayViaWay(t *testing.T) {
	p, o, k := newTestPlayers()
	if !PlayViaWay(p, o, k, "way_of_the_sheep", "village") {
		t.Fatal("PlayViaWay should succeed for Way of the Sheep")
	}
	if p.Coins != 2 {
		t.Fatalf("expected +$2 from Way of the Sheep, got %d coins", p.Coins)
	}
}

// One Event buy: Ride ($2) bought through PurchasePhase gains a Horse
// and is not recorded as a gained/bought card.
func TestMenagerieRideEventBuy(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("ride")
	p.Priorities.BuyPriority = nil
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p.Priorities.EventBuyPriority = []CardCondition{{CardID: "ride", Condition: always}}
	p.Coins = 2
	p.Buys = 1
	p.PurchasePhase(o, k)
	if p.Cards["horse"] != 1 {
		t.Fatalf("expected Ride to gain a Horse, cards=%v", p.Cards)
	}
	if p.Coins != 0 || p.Buys != 0 {
		t.Fatalf("expected $2 and 1 Buy spent, coins=%d buys=%d", p.Coins, p.Buys)
	}
	if p.Cards["ride"] != 0 {
		t.Fatal("event must not be gained into Cards")
	}
}

// Barge duration half: with a big hand the +3 Cards/+1 Buy defers to
// DurationEffect at the start of next turn.
func TestMenagerieBargeDurationDefers(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["copper"] = 6
	p.Cards["copper"] = 6
	p.Deck = []string{"silver", "gold", "estate"}
	MustCard("barge").PlayAction(p, o, k)
	if p.Buys != 0 || totalInHand(p) != 6 {
		t.Fatalf("expected deferred Barge (no immediate draw/buy), buys=%d hand=%v", p.Buys, p.Hand)
	}
	found := false
	for _, id := range p.DurationMat {
		if id == "barge" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected barge on DurationMat, mat=%v", p.DurationMat)
	}
	MustCard("barge").DurationEffect(p, o, k)
	if p.Buys != 1 {
		t.Fatalf("expected +1 Buy from DurationEffect, got %d", p.Buys)
	}
	if p.Hand["silver"] != 1 || p.Hand["gold"] != 1 || p.Hand["estate"] != 1 {
		t.Fatalf("expected +3 Cards from DurationEffect, hand=%v", p.Hand)
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected DurationMat entry consumed, mat=%v", p.DurationMat)
	}
}

// Village Green discard reaction: discarding Village Green outside
// Clean-up (via DiscardCardFromHand) reveals and plays it.
func TestMenagerieVillageGreenDiscardReaction(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Hand["village_green"] = 1
	p.Cards["village_green"] = 1
	p.Hand["copper"] = 3
	p.Cards["copper"] = 3
	p.Deck = []string{"silver", "gold"}
	if !p.DiscardCardFromHand("village_green", 1) {
		t.Fatal("discard village_green should succeed")
	}
	if p.Actions != 2 {
		t.Fatalf("expected +2 Actions from played Village Green, got %d", p.Actions)
	}
	if p.Hand["silver"] != 1 {
		t.Fatalf("expected +1 Card draw from Village Green, hand=%v", p.Hand)
	}
	for _, id := range p.Discard {
		if id == "village_green" {
			t.Fatalf("expected Village Green played, not left in discard, discard=%v", p.Discard)
		}
	}
}

// Stockpile full Turn: played as a Treasure during Turn, then at
// Cleanup it is in Exile and NOT in Discard (Wave-3 live cleanup
// honours the CleanupEffect removal from CardsInPlay).
func TestMenagerieStockpileFullTurnCleanup(t *testing.T) {
	p, o, k := newTestPlayers()
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p.Actions = 1
	p.Buys = 1
	p.Hand["stockpile"] = 1
	p.Cards["stockpile"] = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	p.Priorities.TreasurePlayPriority = []CardCondition{{CardID: "stockpile", Condition: always}}
	p.Priorities.ActionPlayPriority = nil
	p.Priorities.BuyPriority = nil
	p.Turn(o, k)
	if menagerieExileCount(p, "stockpile") != 1 {
		t.Fatalf("expected stockpile in Exile after full Turn, exile=%v discard=%v", p.Exile, p.Discard)
	}
	if countID(p.Discard, "stockpile") != 0 {
		t.Fatalf("expected stockpile NOT in discard after full Turn, discard=%v", p.Discard)
	}
	if len(p.CardsInPlay) != 0 {
		t.Fatalf("expected nothing left in play after Turn cleanup, inPlay=%v", p.CardsInPlay)
	}
	if p.Cards["stockpile"] != 1 {
		t.Fatalf("expected stockpile still owned, cards=%v", p.Cards)
	}
}

// Falconer WatchGain: gaining a 2+-type card plays a Falconer from
// hand (removed from hand, appended to play, gains a card costing
// at most $4 to hand); a single-type gain does not trigger it. The
// reaction gain itself is nested under hookDepth, so it cannot
// chain another Falconer reaction.
func TestMenagerieFalconerWatchGainMultiType(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["falconer"] = 1
	p.Cards["falconer"] = 1
	if !p.Gain(k, "falconer", 1) {
		t.Fatal("gain falconer (Action-Reaction, 2 types) should succeed")
	}
	if p.Hand["falconer"] != 0 {
		t.Fatalf("expected Falconer played from hand on multi-type gain, hand=%v", p.Hand)
	}
	found := false
	for _, id := range p.CardsInPlay {
		if id == "falconer" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected Falconer in play after reaction, inPlay=%v", p.CardsInPlay)
	}
	if p.Hand["silver"] != 1 {
		t.Fatalf("expected Falconer reaction to gain a Silver to hand, hand=%v", p.Hand)
	}

	// Single-type gain: no reaction.
	p2, _, k2 := newTestPlayers()
	p2.Hand["falconer"] = 1
	p2.Cards["falconer"] = 1
	if !p2.Gain(k2, "silver", 1) {
		t.Fatal("gain silver should succeed")
	}
	if p2.Hand["falconer"] != 1 || len(p2.CardsInPlay) != 0 {
		t.Fatalf("expected no Falconer reaction on single-type gain, hand=%v inPlay=%v", p2.Hand, p2.CardsInPlay)
	}
	_ = o
}

// Falconer WatchGain cross-player: an opponent BUYING a multi-type
// card (PurchasePhase threads both players) triggers the owner's
// Falconer in hand.
func TestMenagerieFalconerWatchGainOpponentBuy(t *testing.T) {
	p, o, k := newTestPlayers()
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p.Hand["falconer"] = 1
	p.Cards["falconer"] = 1
	o.Priorities.BuyPriority = []CardCondition{{CardID: "falconer", Condition: always}}
	o.Coins = 5
	o.Buys = 1
	o.PurchasePhase(p, k)
	if o.Cards["falconer"] != 1 {
		t.Fatalf("expected opponent to have bought a Falconer, cards=%v", o.Cards)
	}
	if p.Hand["falconer"] != 0 {
		t.Fatalf("expected owner's Falconer played from hand on opponent buy, hand=%v", p.Hand)
	}
	if p.Hand["silver"] != 1 {
		t.Fatalf("expected Falconer reaction to gain a Silver to hand, hand=%v", p.Hand)
	}
}

// Livery WatchGain: own gain of a $4+ card gains a Horse per Livery
// in play; a cheaper gain, or a Livery only in hand, gains none.
func TestMenagerieLiveryWatchGainHorse(t *testing.T) {
	p, _, k := newTestPlayers()
	p.CardsInPlay = []string{"livery", "livery"}
	p.Cards["livery"] = 2
	if !p.Gain(k, "gold", 1) {
		t.Fatal("gain gold should succeed")
	}
	if p.Cards["horse"] != 2 {
		t.Fatalf("expected 2 Horses (one per Livery in play) after gaining Gold, cards=%v", p.Cards)
	}

	p2, _, k2 := newTestPlayers()
	p2.CardsInPlay = []string{"livery"}
	p2.Cards["livery"] = 1
	if !p2.Gain(k2, "silver", 1) {
		t.Fatal("gain silver should succeed")
	}
	if p2.Cards["horse"] != 0 {
		t.Fatalf("expected no Horse for a $3 gain, cards=%v", p2.Cards)
	}

	p3, _, k3 := newTestPlayers()
	p3.Hand["livery"] = 1
	p3.Cards["livery"] = 1
	if !p3.Gain(k3, "gold", 1) {
		t.Fatal("gain gold should succeed")
	}
	if p3.Cards["horse"] != 0 {
		t.Fatalf("expected no Horse when Livery is only in hand, cards=%v", p3.Cards)
	}
}

// Goatherd WatchTrash (prospective remodel): the other player
// trashing a card via a both-players trash path draws the Goatherd
// owner 1 card while a Goatherd is in hand; own trashes do not.
func TestMenagerieGoatherdWatchTrashDraw(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["goatherd"] = 1
	p.Cards["goatherd"] = 1
	p.Deck = []string{"copper", "silver", "gold"}
	o.Hand["copper"] = 1
	o.Cards["copper"] = 1
	o.TrashUpToNCardsInHand(p, k, 1)
	if p.Hand["copper"] != 1 {
		t.Fatalf("expected Goatherd owner to draw 1 on opponent trash, hand=%v", p.Hand)
	}
	if p.Hand["goatherd"] != 1 {
		t.Fatalf("expected Goatherd copy to stay in hand (watcher not consumed), hand=%v", p.Hand)
	}

	// Own trash: no draw.
	p2, o2, k2 := newTestPlayers()
	p2.Hand["goatherd"] = 1
	p2.Cards["goatherd"] = 1
	p2.Hand["copper"] = 1
	p2.Cards["copper"] = 1
	p2.Deck = []string{"silver", "gold", "estate"}
	p2.TrashUpToNCardsInHand(o2, k2, 1)
	if p2.Hand["silver"] != 0 {
		t.Fatalf("expected no draw on own trash, hand=%v", p2.Hand)
	}
}

// Gatekeeper: opponent buys are exiled while Gatekeeper is on the
// owner's DurationMat, unless the gainer already has an Exiled
// copy; DurationEffect pays +$3 and ends the window.
func TestMenagerieGatekeeperWatchGainExiles(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("gatekeeper").PlayAction(p, o, k)
	found := false
	for _, id := range p.DurationMat {
		if id == "gatekeeper" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected gatekeeper on DurationMat after play, mat=%v", p.DurationMat)
	}
	o.Coins = 3
	o.Buys = 1
	o.PurchasePhase(p, k) // buys Silver ($3) — default test priorities
	if menagerieExileCount(o, "silver") != 1 {
		t.Fatalf("expected bought Silver exiled by Gatekeeper, exile=%v discard=%v", o.Exile, o.Discard)
	}
	if countID(o.Discard, "silver") != 0 {
		t.Fatalf("expected no Silver left in discard, discard=%v", o.Discard)
	}
	if o.Cards["silver"] != 1 {
		t.Fatalf("expected Silver still owned (Cards unchanged), cards=%v", o.Cards)
	}
	MustCard("gatekeeper").DurationEffect(p, o, k)
	if p.Coins != 3 {
		t.Fatalf("expected +$3 from Gatekeeper DurationEffect, coins=%d", p.Coins)
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected DurationMat entry consumed, mat=%v", p.DurationMat)
	}

	// Already has an Exiled copy: the gain stays in discard.
	p2, o2, k2 := newTestPlayers()
	MustCard("gatekeeper").PlayAction(p2, o2, k2)
	o2.Exile = []string{"silver"}
	o2.Coins = 3
	o2.Buys = 1
	o2.PurchasePhase(p2, k2)
	if countID(o2.Discard, "silver") != 1 {
		t.Fatalf("expected Silver to stay in discard when already exiled, discard=%v exile=%v", o2.Discard, o2.Exile)
	}
	if menagerieExileCount(o2, "silver") != 1 {
		t.Fatalf("expected only the pre-existing Silver in Exile, exile=%v", o2.Exile)
	}
}

// Mastermind SetAside remodel: PlayAction stores the last in-play
// Action as a SetAside ID token and puts Mastermind on DurationMat
// (no immediate replay); DurationEffect plays the stored Action
// twice at next-turn start, consuming both tokens.
func TestMenagerieMastermindSetAsideReplay(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"village"}
	p.Cards["village"] = 1
	p.Deck = []string{"copper", "silver", "gold", "estate"}
	MustCard("mastermind").PlayAction(p, o, k)
	if len(p.SetAside) != 1 || p.SetAside[0] != "village" {
		t.Fatalf("expected village token on SetAside, setAside=%v", p.SetAside)
	}
	found := false
	for _, id := range p.DurationMat {
		if id == "mastermind" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected mastermind on DurationMat, mat=%v", p.DurationMat)
	}
	if p.Actions != 0 {
		t.Fatalf("expected no immediate replay from Mastermind PlayAction, actions=%d", p.Actions)
	}
	MustCard("mastermind").DurationEffect(p, o, k)
	if p.Actions != 4 {
		t.Fatalf("expected Village played twice (+2 Actions each), actions=%d", p.Actions)
	}
	if p.Hand["copper"] != 1 || p.Hand["silver"] != 1 {
		t.Fatalf("expected 2 draws from the two Village replays, hand=%v", p.Hand)
	}
	if len(p.SetAside) != 0 || len(p.DurationMat) != 0 {
		t.Fatalf("expected SetAside token and DurationMat entry consumed, setAside=%v mat=%v", p.SetAside, p.DurationMat)
	}
	if countInPlay(p, "village") != 3 {
		t.Fatalf("expected village appended twice more to play (1 original + 2 replays), inPlay=%v", p.CardsInPlay)
	}
}

// Delay: EventEffect sets an Action aside and queues "delay" on
// DurationMat; DurationEffect plays the set-aside Action.
func TestMenagerieDelaySetsAsideAndPlaysNextTurn(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["village"] = 1
	p.Cards["village"] = 1
	p.Deck = []string{"copper", "silver", "gold"}
	MustCard("delay").EventEffect(p, o, k)
	if p.Hand["village"] != 0 || len(p.SetAside) != 1 || p.SetAside[0] != "village" {
		t.Fatalf("expected village set aside, hand=%v setAside=%v", p.Hand, p.SetAside)
	}
	found := false
	for _, id := range p.DurationMat {
		if id == "delay" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected delay on DurationMat, mat=%v", p.DurationMat)
	}
	if MustCard("delay").DurationEffect == nil {
		t.Fatal("expected Delay DurationEffect to be set")
	}
	MustCard("delay").DurationEffect(p, o, k)
	if p.Actions != 2 || p.Hand["copper"] != 1 {
		t.Fatalf("expected Village played (+1 Card/+2 Actions), actions=%d hand=%v", p.Actions, p.Hand)
	}
	if len(p.SetAside) != 0 || len(p.DurationMat) != 0 {
		t.Fatalf("expected SetAside token and DurationMat entry consumed, setAside=%v mat=%v", p.SetAside, p.DurationMat)
	}
}

// Reap: EventEffect gains a Gold into SetAside and queues "reap" on
// DurationMat; DurationEffect plays the Gold as a Treasure (+$3).
func TestMenagerieReapSetsAsideGoldNextTurn(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("reap").EventEffect(p, o, k)
	if p.Cards["gold"] != 1 {
		t.Fatalf("expected to own the gained Gold, cards=%v", p.Cards)
	}
	if len(p.SetAside) != 1 || p.SetAside[0] != "gold" {
		t.Fatalf("expected gold token on SetAside, setAside=%v", p.SetAside)
	}
	if countID(p.Discard, "gold") != 0 {
		t.Fatalf("expected Gold not left in discard, discard=%v", p.Discard)
	}
	found := false
	for _, id := range p.DurationMat {
		if id == "reap" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected reap on DurationMat, mat=%v", p.DurationMat)
	}
	MustCard("reap").DurationEffect(p, o, k)
	if p.Coins != 3 {
		t.Fatalf("expected +$3 from playing the set-aside Gold, coins=%d", p.Coins)
	}
	if countInPlay(p, "gold") != 1 {
		t.Fatalf("expected Gold in play after DurationEffect, inPlay=%v", p.CardsInPlay)
	}
	if len(p.SetAside) != 0 || len(p.DurationMat) != 0 {
		t.Fatalf("expected tokens consumed, setAside=%v mat=%v", p.SetAside, p.DurationMat)
	}
}

// Seize the Day: a plain extra turn (ExtraTurns++), with no
// PendingNoBuy restriction (unlike Mission).
func TestMenagerieSeizeTheDayExtraTurn(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("seize_the_day").EventEffect(p, o, k)
	if p.ExtraTurns != 1 {
		t.Fatalf("expected 1 extra turn queued, got %d", p.ExtraTurns)
	}
	if p.PendingNoBuy {
		t.Fatal("expected no PendingNoBuy for Seize the Day (plain extra turn)")
	}
}

// Camel Train: exiles a non-Victory card from the Supply (Silver heuristic).
func TestMenagerieCamelTrainExilesFromSupply(t *testing.T) {
	p, o, k := newTestPlayers()
	before := k.Supply["silver"].Count
	MustCard("camel_train").PlayAction(p, o, k)
	if menagerieExileCount(p, "silver") != 1 {
		t.Fatalf("expected a silver exiled from supply, exile=%v", p.Exile)
	}
	if k.Supply["silver"].Count != before-1 {
		t.Fatalf("expected silver pile to lose one, before=%d after=%d", before, k.Supply["silver"].Count)
	}
	_ = o
}

// Wave-5 Black Cat deny: with a MayPriority deny on the DEFENDER,
// Cardinal's reaction scan does not play Black Cat from hand, so the
// attacker gains no Curse and the Black Cat stays in hand. (Control:
// TestMenagerieBlackCatReactionInsideCardinal.)
func TestMenagerieBlackCatReactionDeniedByMayPriority(t *testing.T) {
	p, o, k := newTestPlayers()
	o.Priorities.MayPriority = []CardCondition{{CardID: "black_cat", Condition: neverCond()}}
	o.Hand["black_cat"] = 1
	o.Cards["black_cat"] = 1
	o.Deck = []string{"copper", "silver", "gold", "estate"}
	before := p.Cards["curse"]
	MustCard("cardinal").PlayAction(p, o, k)
	if p.Cards["curse"] != before {
		t.Fatalf("expected attacker to gain no curse when Black Cat reaction denied, got %d curses", p.Cards["curse"]-before)
	}
	if o.Hand["black_cat"] != 1 {
		t.Fatalf("expected denied Black Cat to stay in hand, hand=%v", o.Hand)
	}
	if countInPlay(o, "black_cat") != 0 {
		t.Fatalf("expected no Black Cat in play after deny, inPlay=%v", o.CardsInPlay)
	}
}

// Wave-5 Falconer deny: with a MayPriority deny on the watcher, a
// multi-type gain does not play Falconer from hand (it stays), and
// no card is gained to hand by the reaction.
func TestMenagerieFalconerWatchGainDeniedByMayPriority(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Priorities.MayPriority = []CardCondition{{CardID: "falconer", Condition: neverCond()}}
	p.Hand["falconer"] = 1
	p.Cards["falconer"] = 1
	if !p.Gain(k, "falconer", 1) {
		t.Fatal("gain falconer (Action-Reaction, 2 types) should succeed")
	}
	if p.Hand["falconer"] != 1 {
		t.Fatalf("expected denied Falconer to stay in hand, hand=%v", p.Hand)
	}
	if len(p.CardsInPlay) != 0 {
		t.Fatalf("expected no Falconer in play after deny, inPlay=%v", p.CardsInPlay)
	}
	if p.Hand["silver"] != 0 {
		t.Fatalf("expected no reaction gain to hand after deny, hand=%v", p.Hand)
	}
}

// Wave-5 Sanctuary deny: MayPriority deny skips the exile branch
// entirely (no card exiled, curse stays in hand) while the
// +1 Card/+1 Action/+1 Buy still happen.
func TestMenagerieSanctuaryMayDenyPreventsExile(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities.MayPriority = []CardCondition{{CardID: "sanctuary", Condition: neverCond()}}
	p.Hand["curse"] = 1
	p.Cards["curse"] = 1
	p.Deck = []string{"copper", "silver", "gold"}
	MustCard("sanctuary").PlayAction(p, o, k)
	if p.Actions != 1 || p.Buys != 1 {
		t.Fatalf("expected +1 Action/+1 Buy despite deny, got actions=%d buys=%d", p.Actions, p.Buys)
	}
	if menagerieExileCount(p, "curse") != 0 || len(p.Exile) != 0 {
		t.Fatalf("expected no exile after Sanctuary deny, exile=%v", p.Exile)
	}
	if p.Hand["curse"] != 1 {
		t.Fatalf("expected curse to stay in hand after deny, hand=%v", p.Hand)
	}
	if p.Hand["copper"] < 1 {
		t.Fatalf("expected the +1 Card draw despite deny, hand=%v", p.Hand)
	}
}

// Wave-5 Hostelry amount: AmountPriority overrides the heuristic
// Copper+Silver count (clamped to Treasures in hand); with no entry
// the default discards all Coppers+Silvers (keeping Golds).
func TestMenagerieHostelryAmountOverride(t *testing.T) {
	setup := func(amount *int) (*Player, *Player, *Kingdom) {
		p, o, k := newTestPlayers()
		if amount != nil {
			p.Priorities.AmountPriority = []AmountChoice{
				{CardCondition: CardCondition{CardID: "hostelry", Condition: always()}, Amount: *amount},
			}
		}
		p.Hand["copper"] = 2
		p.Cards["copper"] = 2
		p.Hand["silver"] = 1
		p.Cards["silver"] = 1
		p.Hand["gold"] = 1
		p.Cards["gold"] = 1
		return p, o, k
	}

	// Override amount=1: discard one Copper (heuristic order), gain
	// one Horse; Silver and Gold stay.
	one := 1
	p, _, k := setup(&one)
	if !p.Gain(k, "hostelry", 1) {
		t.Fatal("gain hostelry should succeed")
	}
	if p.Hand["copper"] != 1 || p.Hand["silver"] != 1 || p.Hand["gold"] != 1 {
		t.Fatalf("amount=1 override must discard exactly one Copper, hand=%v", p.Hand)
	}
	if p.Cards["horse"] != 1 {
		t.Fatalf("expected 1 Horse for 1 discarded Treasure, cards=%v", p.Cards)
	}

	// Default (no entry): discard 2 Coppers + 1 Silver, keep Gold.
	p2, _, k2 := setup(nil)
	if !p2.Gain(k2, "hostelry", 1) {
		t.Fatal("gain hostelry should succeed")
	}
	if p2.Hand["copper"] != 0 || p2.Hand["silver"] != 0 || p2.Hand["gold"] != 1 {
		t.Fatalf("default must discard Coppers+Silvers and keep Gold, hand=%v", p2.Hand)
	}
	if p2.Cards["horse"] != 3 {
		t.Fatalf("expected 3 Horses by default, cards=%v", p2.Cards)
	}

	// Override amount above the default (all 4 Treasures incl. Gold):
	// the remaining Treasure is discarded too, 4 Horses gained.
	four := 4
	p3, _, k3 := setup(&four)
	if !p3.Gain(k3, "hostelry", 1) {
		t.Fatal("gain hostelry should succeed")
	}
	if p3.Hand["copper"] != 0 || p3.Hand["silver"] != 0 || p3.Hand["gold"] != 0 {
		t.Fatalf("amount=4 override must discard Gold too, hand=%v", p3.Hand)
	}
	if p3.Cards["horse"] != 4 {
		t.Fatalf("expected 4 Horses for amount=4, cards=%v", p3.Cards)
	}
}

// Wave-5 Barge mode: ChooseMode "defer" on a small hand (default
// "now") queues the DurationMat half instead of drawing now, and
// "now" on a big hand (default "defer") draws immediately.
func TestMenagerieBargeModeOverride(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "barge", Condition: always()}, Mode: "defer"},
	}
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1
	p.Deck = []string{"silver", "gold", "estate"}
	MustCard("barge").PlayAction(p, o, k)
	if p.Buys != 0 || totalInHand(p) != 1 {
		t.Fatalf("defer override must not draw/buy now, buys=%d hand=%v", p.Buys, p.Hand)
	}
	if countID(p.DurationMat, "barge") != 1 {
		t.Fatalf("defer override must queue barge on DurationMat, mat=%v", p.DurationMat)
	}

	p2, o2, k2 := newTestPlayers()
	p2.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "barge", Condition: always()}, Mode: "now"},
	}
	p2.Hand["copper"] = 6
	p2.Cards["copper"] = 6
	p2.Deck = []string{"silver", "gold", "estate", "duchy"}
	MustCard("barge").PlayAction(p2, o2, k2)
	if p2.Buys != 1 || p2.Hand["silver"] != 1 || p2.Hand["gold"] != 1 || p2.Hand["estate"] != 1 {
		t.Fatalf("now override must draw 3 and +1 Buy now, buys=%d hand=%v", p2.Buys, p2.Hand)
	}
	if len(p2.DurationMat) != 0 {
		t.Fatalf("now override must not queue DurationMat, mat=%v", p2.DurationMat)
	}
}

// Wave-5 Village Green mode: ChooseMode "defer" on a larger hand
// (default "now") queues the DurationMat half instead of taking
// +1 Card/+2 Actions now.
func TestMenagerieVillageGreenModeOverride(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "village_green", Condition: always()}, Mode: "defer"},
	}
	p.Hand["copper"] = 3
	p.Cards["copper"] = 3
	p.Deck = []string{"silver", "gold"}
	MustCard("village_green").PlayAction(p, o, k)
	if p.Actions != 0 || totalInHand(p) != 3 {
		t.Fatalf("defer override must not draw/give Actions now, actions=%d hand=%v", p.Actions, p.Hand)
	}
	if countID(p.DurationMat, "village_green") != 1 {
		t.Fatalf("defer override must queue village_green on DurationMat, mat=%v", p.DurationMat)
	}
	MustCard("village_green").DurationEffect(p, o, k)
	if p.Actions != 2 || p.Hand["silver"] != 1 {
		t.Fatalf("DurationEffect must pay the deferred +1 Card/+2 Actions, actions=%d hand=%v", p.Actions, p.Hand)
	}
}

// Common-sweep lanes. Displace now gains via common.go's GainUpToCost
// with ExcludeID (formerly a prefixed helper). BuyPriority still wins
// first and the exiled name is excluded in both phases; per
// docs/common-mechanics.md §3 the fallback deviation is approved —
// highest-cost eligible card instead of Silver-only, and Potion/Debt
// cards are now skipped.
func TestMenagerieDisplaceGainUpToDifferentViaCommon(t *testing.T) {
	setSupply := func(k *Kingdom, piles map[string]int) {
		k.Supply = map[string]*SupplyPile{}
		for id, n := range piles {
			k.Supply[id] = &SupplyPile{CardID: id, Count: n}
		}
	}

	// Exiled Copper ($0): limit $2. Copper is excluded and Silver ($3)
	// is over the limit, so the canonical fallback gains Estate ($2).
	// The old Silver-only fallback would have gained nothing.
	p, o, k := newTestPlayers()
	setSupply(k, map[string]int{"copper": 10, "silver": 10, "estate": 10, "village": 10})
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1
	p.Priorities.BuyPriority = []CardCondition{
		{CardID: "copper", Condition: always()},
		{CardID: "silver", Condition: always()},
	}
	MustCard("displace").PlayAction(p, o, k)
	if menagerieExileCount(p, "copper") != 1 {
		t.Fatalf("expected exiled Copper, exile=%v", p.Exile)
	}
	if p.Cards["estate"] != 1 || countID(p.Discard, "estate") != 1 {
		t.Fatalf("expected fallback Estate gained to discard, cards=%v discard=%v", p.Cards, p.Discard)
	}
	if p.Cards["copper"] != 1 || p.Cards["silver"] != 0 {
		t.Fatalf("excluded Copper must not be re-gained and Silver is over the limit, cards=%v", p.Cards)
	}

	// Priority-first is preserved: Village ($3) is picked over the
	// alphabetical fallback winner Silver (also $3) at limit $4.
	p2, o2, k2 := newTestPlayers()
	setSupply(k2, map[string]int{"estate": 10, "silver": 10, "village": 10, "gold": 10})
	p2.Hand["estate"] = 1
	p2.Cards["estate"] = 1
	p2.Priorities.BuyPriority = []CardCondition{{CardID: "village", Condition: always()}}
	MustCard("displace").PlayAction(p2, o2, k2)
	if menagerieExileCount(p2, "estate") != 1 {
		t.Fatalf("expected exiled Estate, exile=%v", p2.Exile)
	}
	if p2.Cards["village"] != 1 || p2.Cards["silver"] != 0 {
		t.Fatalf("expected priority Village gained, cards=%v", p2.Cards)
	}

	// Potion deviation: University ($2 + Potion) is skipped in the
	// priority phase (gaining is not buying), so the fallback Estate
	// is gained instead. The old helper would have gained University.
	p3, o3, k3 := newTestPlayers()
	setSupply(k3, map[string]int{"copper": 10, "university": 10, "estate": 10})
	p3.Hand["copper"] = 1
	p3.Cards["copper"] = 1
	p3.Priorities.BuyPriority = []CardCondition{{CardID: "university", Condition: always()}}
	MustCard("displace").PlayAction(p3, o3, k3)
	if p3.Cards["estate"] != 1 || p3.Cards["university"] != 0 {
		t.Fatalf("expected Potion card skipped and Estate gained, cards=%v", p3.Cards)
	}
}

// Common-sweep lanes. Bargain now gains via common.go's GainUpToCost
// with a not-Victory Accept (formerly a prefixed helper). Priority
// still wins first; per docs/common-mechanics.md §3 the fallback
// deviation is approved — highest-cost eligible non-Victory instead
// of Silver-only. The opponent-Horse half is unchanged.
func TestMenagerieBargainGainNonVictoryViaCommon(t *testing.T) {
	setSupply := func(k *Kingdom, piles map[string]int) {
		k.Supply = map[string]*SupplyPile{}
		for id, n := range piles {
			k.Supply[id] = &SupplyPile{CardID: id, Count: n}
		}
	}
	piles := map[string]int{"market": 10, "duke": 10, "silver": 10, "province": 10, "horse": 30}

	// No priorities: fallback is the highest-cost non-Victory <=$5
	// (Market $5; Duke $5 Victory is rejected by Accept, Province $8
	// is over the limit). The old Silver-only fallback would have
	// gained Silver.
	p, o, k := newTestPlayers()
	setSupply(k, piles)
	p.Priorities.BuyPriority = nil
	MustCard("bargain").EventEffect(p, o, k)
	if p.Cards["market"] != 1 || countID(p.Discard, "market") != 1 {
		t.Fatalf("expected Market gained to discard, cards=%v discard=%v", p.Cards, p.Discard)
	}
	if p.Cards["silver"] != 0 || p.Cards["duke"] != 0 {
		t.Fatalf("Victory Accept / fallback deviation violated, cards=%v", p.Cards)
	}
	if o.Cards["horse"] != 1 {
		t.Fatalf("expected opponent to gain a Horse, cards=%v", o.Cards)
	}

	// Priority-first is preserved: Silver beats the $5 fallback.
	p2, o2, k2 := newTestPlayers()
	setSupply(k2, piles)
	p2.Priorities.BuyPriority = []CardCondition{{CardID: "silver", Condition: always()}}
	MustCard("bargain").EventEffect(p2, o2, k2)
	if p2.Cards["silver"] != 1 || p2.Cards["market"] != 0 {
		t.Fatalf("expected priority Silver gained, cards=%v", p2.Cards)
	}
	if o2.Cards["horse"] != 1 {
		t.Fatalf("expected opponent to gain a Horse, cards=%v", o2.Cards)
	}
}

// Common-sweep lanes. Defender reactions now play via common.go's
// PlayCardFromHandFree (black_cat lane is pinned by
// TestMenagerieBlackCatReactionInsideCardinal above). Sheepdog and
// Village Green are Actions, so the canonical Action requirement
// holds; the MayDo default (allow) is unchanged.
func TestMenagerieSheepdogAndVillageGreenReactionsInsideCardinal(t *testing.T) {
	// Sheepdog: defender plays it from hand (+2 Cards), no Curse gain.
	p, o, k := newTestPlayers()
	o.Hand["sheepdog"] = 1
	o.Cards["sheepdog"] = 1
	o.Deck = []string{"copper", "silver", "gold", "estate"}
	before := p.Cards["curse"]
	MustCard("cardinal").PlayAction(p, o, k)
	if o.Hand["sheepdog"] != 0 || countInPlay(o, "sheepdog") != 1 {
		t.Fatalf("expected Sheepdog played from hand, hand=%v inPlay=%v", o.Hand, o.CardsInPlay)
	}
	if o.Hand["copper"] < 1 || o.Hand["silver"] < 1 {
		t.Fatalf("expected defender to draw 2 from Sheepdog, hand=%v", o.Hand)
	}
	if p.Cards["curse"] != before {
		t.Fatalf("expected no Curse from Sheepdog reaction, got %d curses", p.Cards["curse"]-before)
	}

	// Village Green: defender plays it from hand; with a small hand
	// the default mode defers (+1 Card/+2 Actions next turn), so it
	// lands on DurationMat instead of drawing now.
	p2, o2, k2 := newTestPlayers()
	o2.Hand["village_green"] = 1
	o2.Cards["village_green"] = 1
	o2.Deck = []string{"copper", "silver", "gold", "estate"}
	MustCard("cardinal").PlayAction(p2, o2, k2)
	if o2.Hand["village_green"] != 0 || countInPlay(o2, "village_green") != 1 {
		t.Fatalf("expected Village Green played from hand, hand=%v inPlay=%v", o2.Hand, o2.CardsInPlay)
	}
	if countID(o2.DurationMat, "village_green") != 1 {
		t.Fatalf("expected deferred Village Green on DurationMat, mat=%v", o2.DurationMat)
	}
}
