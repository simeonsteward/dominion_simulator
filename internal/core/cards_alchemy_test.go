package core

import "testing"

func TestAlchemyPotionTreasureGivesPotions(t *testing.T) {
	p, _, _ := newTestPlayers()
	MustCard("potion").PlayTreasure(p, 2)
	if p.Potions != 2 {
		t.Fatalf("expected 2 potions, got %d", p.Potions)
	}
	if p.Coins != 0 {
		t.Fatalf("expected potion to give no coins, got %d", p.Coins)
	}
}

func TestAlchemyPhilosophersStoneScalesWithDeckAndDiscard(t *testing.T) {
	p, _, _ := newTestPlayers()
	// 10 in deck + 5 in discard = 15 cards -> floor(15/5) = 3 per copy.
	for i := 0; i < 10; i++ {
		p.Deck = append(p.Deck, "copper")
	}
	for i := 0; i < 5; i++ {
		p.Discard = append(p.Discard, "copper")
	}
	card := MustCard("philosophers_stone")
	card.PlayTreasure(p, 1)
	if p.Coins != 3 {
		t.Fatalf("expected 3 coins from one Philosopher's Stone, got %d", p.Coins)
	}
	card.PlayTreasure(p, 2)
	if p.Coins != 9 {
		t.Fatalf("expected 9 coins after two more copies, got %d", p.Coins)
	}
	// Rounding down: 9 cards total between deck and discard -> 1 coin.
	p.Deck = p.Deck[:9]
	p.Discard = nil
	p.Coins = 0
	card.PlayTreasure(p, 1)
	if p.Coins != 1 {
		t.Fatalf("expected 1 coin with 9 cards in deck+discard, got %d", p.Coins)
	}
}

func TestAlchemyVineyardScoresPerThreeActions(t *testing.T) {
	p, _, _ := newTestPlayers()
	// 9 pure Actions + Island (Action-Victory counts) = 10 Actions -> 3 VP.
	p.Cards = map[string]int{
		"vineyard": 1,
		"smithy":   5,
		"village":  4,
		"island":   1,
		"copper":   10,
		"estate":   1,
	}
	if vp := MustCard("vineyard").Points(p); vp != 3 {
		t.Fatalf("expected vineyard VP 3 for 10 actions, got %d", vp)
	}
	// 11 Actions -> still 3 VP (rounded down), per wiki FAQ example.
	p.Cards["village"] = 5
	if vp := MustCard("vineyard").Points(p); vp != 3 {
		t.Fatalf("expected vineyard VP 3 for 11 actions, got %d", vp)
	}
}

func TestAlchemyApprenticeTrashesAndDraws(t *testing.T) {
	p, o, k := newTestPlayers()
	// Only a Silver in hand, so Apprentice must trash it and draw 3.
	p.Hand = map[string]int{"silver": 1}
	p.Cards = map[string]int{"silver": 1}
	p.Deck = []string{"copper", "gold", "estate", "duchy", "province"}
	MustCard("apprentice").PlayAction(p, o, k)
	if p.Hand["silver"] != 0 || p.Cards["silver"] != 0 {
		t.Fatalf("expected silver to be trashed, hand=%v cards=%v", p.Hand, p.Cards)
	}
	if p.Hand["copper"] != 1 || p.Hand["gold"] != 1 || p.Hand["estate"] != 1 {
		t.Fatalf("expected to draw copper, gold, estate, hand=%v", p.Hand)
	}
	if p.Actions != 1 {
		t.Fatalf("expected +1 action from Apprentice, got %d", p.Actions)
	}
}

func TestAlchemyApprenticeDrawsBonusForPotionCost(t *testing.T) {
	p, o, k := newTestPlayers()
	// Trashing a Golem ($4+Potion) draws 4 + 2 = 6 cards (wiki FAQ example).
	p.Hand = map[string]int{"golem": 1}
	p.Cards = map[string]int{"golem": 1}
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	MustCard("apprentice").PlayAction(p, o, k)
	if totalInHand(p) != 6 {
		t.Fatalf("expected to draw 6 after trashing Golem, hand=%v", p.Hand)
	}
}

func TestAlchemyTransmuteVictoryGainsGold(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"estate": 1}
	p.Cards = map[string]int{"estate": 1}
	MustCard("transmute").PlayAction(p, o, k)
	if p.Hand["estate"] != 0 || p.Cards["estate"] != 0 {
		t.Fatalf("expected estate to be trashed, hand=%v cards=%v", p.Hand, p.Cards)
	}
	if p.Cards["gold"] != 1 {
		t.Fatalf("expected to gain a gold for trashing a Victory card, cards=%v", p.Cards)
	}
}

func TestAlchemyApothecaryTakesCoppersAndPotions(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{}
	// +1 Card draws the copper; then the top 4 are revealed: estate goes
	// back, potion goes to hand, silver and gold go back on top.
	p.Deck = []string{"copper", "estate", "potion", "silver", "gold"}
	MustCard("apothecary").PlayAction(p, o, k)
	if p.Hand["copper"] != 1 || p.Hand["potion"] != 1 {
		t.Fatalf("expected copper and potion in hand, hand=%v", p.Hand)
	}
	if p.Actions != 1 {
		t.Fatalf("expected +1 action from Apothecary, got %d", p.Actions)
	}
	if len(p.Deck) != 3 || p.Deck[0] != "estate" || p.Deck[1] != "silver" || p.Deck[2] != "gold" {
		t.Fatalf("expected estate, silver, gold put back on top in order, deck=%v", p.Deck)
	}
}

func TestAlchemyScryingPoolDrawsUntilNonAction(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{}
	p.Deck = []string{"village", "smithy", "copper", "gold"}
	// Opponent's top card is a Victory card, so the heuristic discards it.
	o.Deck = []string{"estate", "silver"}
	MustCard("scrying_pool").PlayAction(p, o, k)
	if p.Hand["village"] != 1 || p.Hand["smithy"] != 1 || p.Hand["copper"] != 1 {
		t.Fatalf("expected village, smithy, copper in hand, hand=%v", p.Hand)
	}
	if p.Actions != 1 {
		t.Fatalf("expected +1 action from Scrying Pool, got %d", p.Actions)
	}
	if len(o.Deck) != 1 || o.Deck[0] != "silver" || len(o.Discard) != 1 || o.Discard[0] != "estate" {
		t.Fatalf("expected opponent estate discarded, deck=%v discard=%v", o.Deck, o.Discard)
	}
}

func TestAlchemyUniversityGainsActionUpTo5(t *testing.T) {
	p, o, k := newTestPlayers()
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p.Priorities.BuyPriority = []CardCondition{{CardID: "smithy", Condition: always}}
	MustCard("university").PlayAction(p, o, k)
	if p.Actions != 2 {
		t.Fatalf("expected +2 actions from University, got %d", p.Actions)
	}
	if p.Cards["smithy"] != 1 {
		t.Fatalf("expected to gain a smithy, cards=%v", p.Cards)
	}
}

// Documented deviation (docs/common-mechanics.md §3/§5): the canonical
// ChooseGainUpToCost/GainUpToCost picker skips Debt-cost cards, whereas
// the deleted alchemyGainActionUpTo only excluded Potion-cost cards —
// Overlord ($0+Debt8, Action) was previously gainable by University via
// BuyPriority. Now the priority pick is skipped and the fallback gains
// the most expensive qualifying Action (Smithy here).
func TestAlchemyUniversitySkipsDebtAction(t *testing.T) {
	p, o, k := newTestPlayers()
	for _, pile := range k.Supply {
		pile.Count = 0
	}
	k.Supply["overlord"].Count = 10
	k.Supply["smithy"].Count = 10
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p.Priorities.BuyPriority = []CardCondition{{CardID: "overlord", Condition: always}}
	MustCard("university").PlayAction(p, o, k)
	if p.Actions != 2 {
		t.Fatalf("expected +2 actions from University, got %d", p.Actions)
	}
	if p.Cards["overlord"] != 0 {
		t.Fatalf("expected Debt-cost overlord to be skipped, cards=%v", p.Cards)
	}
	if p.Cards["smithy"] != 1 {
		t.Fatalf("expected fallback gain of a smithy, cards=%v", p.Cards)
	}
}

func TestAlchemyFamiliarGivesCurse(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{}
	p.Deck = []string{"copper", "silver"}
	before := o.Cards["curse"]
	MustCard("familiar").PlayAction(p, o, k)
	if p.Hand["copper"] != 1 {
		t.Fatalf("expected +1 card from Familiar, hand=%v", p.Hand)
	}
	if p.Actions != 1 {
		t.Fatalf("expected +1 action from Familiar, got %d", p.Actions)
	}
	if o.Cards["curse"] != before+1 {
		t.Fatalf("expected opponent to gain a curse, got %d curses", o.Cards["curse"])
	}
}

func TestAlchemyHerbalistCleanupTopdecksTreasureInPlay(t *testing.T) {
	p, o, k := newTestPlayers()
	card := MustCard("herbalist")
	if card.CleanupEffect == nil {
		t.Fatal("herbalist must have a CleanupEffect")
	}
	// Treasure played later in the turn (gold) is in play at Clean-up:
	// the most valuable Treasure moves CardsInPlay -> top of deck.
	p.CardsInPlay = []string{"herbalist", "copper", "gold"}
	p.Cards["herbalist"] = 1
	p.Cards["copper"] = 1
	p.Cards["gold"] = 1
	p.Deck = []string{"estate", "silver"}
	card.CleanupEffect(p, o, k)
	if len(p.Deck) != 3 || p.Deck[0] != "gold" {
		t.Fatalf("expected gold on top of deck, deck=%v", p.Deck)
	}
	if len(p.CardsInPlay) != 2 || p.CardsInPlay[0] != "herbalist" || p.CardsInPlay[1] != "copper" {
		t.Fatalf("expected gold removed from play only, inPlay=%v", p.CardsInPlay)
	}
	if p.Cards["gold"] != 1 {
		t.Fatalf("expected Cards[gold] unchanged at 1, got %d", p.Cards["gold"])
	}

	// No Treasure in play: CleanupEffect is a no-op.
	p2, o2, k2 := newTestPlayers()
	p2.CardsInPlay = []string{"herbalist", "smithy"}
	p2.Deck = []string{"estate"}
	card.CleanupEffect(p2, o2, k2)
	if len(p2.CardsInPlay) != 2 || len(p2.Deck) != 1 || p2.Deck[0] != "estate" {
		t.Fatalf("expected no-op without a Treasure in play, inPlay=%v deck=%v", p2.CardsInPlay, p2.Deck)
	}

	// PlayAction itself (+1 Buy, +$1) must not topdeck anything: the old
	// play-time approximation is gone.
	p3, o3, k3 := newTestPlayers()
	p3.CardsInPlay = []string{"copper"}
	p3.Deck = []string{"estate"}
	card.PlayAction(p3, o3, k3)
	if p3.Buys != 1 || p3.Coins != 1 {
		t.Fatalf("expected +1 Buy +$1, buys=%d coins=%d", p3.Buys, p3.Coins)
	}
	if len(p3.CardsInPlay) != 1 || p3.CardsInPlay[0] != "copper" || len(p3.Deck) != 1 || p3.Deck[0] != "estate" {
		t.Fatalf("expected no play-time topdeck, inPlay=%v deck=%v", p3.CardsInPlay, p3.Deck)
	}
}

func TestAlchemyAlchemistCleanupTopdecksOnlyWithPotionInPlay(t *testing.T) {
	card := MustCard("alchemist")
	if card.CleanupEffect == nil {
		t.Fatal("alchemist must have a CleanupEffect")
	}

	// Potion in play: this Alchemist copy moves CardsInPlay -> deck top.
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"alchemist", "potion"}
	p.Cards["alchemist"] = 1
	p.Cards["potion"] = 1
	p.Deck = []string{"copper"}
	card.CleanupEffect(p, o, k)
	if len(p.Deck) != 2 || p.Deck[0] != "alchemist" {
		t.Fatalf("expected alchemist on top of deck, deck=%v", p.Deck)
	}
	if len(p.CardsInPlay) != 1 || p.CardsInPlay[0] != "potion" {
		t.Fatalf("expected only potion left in play, inPlay=%v", p.CardsInPlay)
	}
	if p.Cards["alchemist"] != 1 || p.Cards["potion"] != 1 {
		t.Fatalf("expected Cards unchanged, cards=%v", p.Cards)
	}

	// No Potion in play (a Potion merely in hand does not count): nothing
	// is topdecked, and a following Cleanup discards the Alchemist.
	p2, o2, k2 := newTestPlayers()
	p2.CardsInPlay = []string{"alchemist", "copper"}
	p2.Cards["alchemist"] = 1
	p2.Cards["copper"] = 1
	p2.Cards["potion"] = 1
	p2.Hand["potion"] = 1
	p2.Deck = []string{"copper", "copper", "copper", "copper", "copper"}
	card.CleanupEffect(p2, o2, k2)
	if len(p2.CardsInPlay) != 2 || countID(p2.Deck, "alchemist") != 0 {
		t.Fatalf("expected no topdeck without a Potion in play, inPlay=%v deck=%v", p2.CardsInPlay, p2.Deck)
	}
	p2.Cleanup() // direct Cleanup: nil opponent/kingdom to the hook
	if countID(p2.Discard, "alchemist") != 1 {
		t.Fatalf("expected alchemist discard-bound without Potion in play, discard=%v", p2.Discard)
	}
	if countID(p2.Deck, "alchemist") != 0 || p2.Hand["alchemist"] != 0 {
		t.Fatalf("expected alchemist not in deck/hand, deck=%v hand=%v", p2.Deck, p2.Hand)
	}

	// PlayAction (+2 Cards, +1 Action) must not topdeck a spare copy from
	// hand: the old approximation is gone.
	p3, o3, k3 := newTestPlayers()
	p3.Hand = map[string]int{"alchemist": 2, "potion": 1}
	p3.CardsInPlay = []string{"potion"}
	p3.Deck = []string{"copper", "copper"}
	card.PlayAction(p3, o3, k3)
	if p3.Hand["alchemist"] != 2 || p3.Hand["copper"] != 2 || len(p3.Deck) != 0 || p3.Actions != 1 {
		t.Fatalf("expected plain +2 Cards/+1 Action, hand=%v deck=%v actions=%d", p3.Hand, p3.Deck, p3.Actions)
	}
}

// Alchemist through a real Turn: Potion is played, so at Clean-up the
// played Alchemist itself is put on top of the deck exactly once. Wave-3
// cleanup discards the live CardsInPlay remainder after CleanupEffects,
// so the topdecked copy does not also land in discard (the old snapshot
// double-discard bug). Cleanup's subsequent Draw(5) then draws the deck
// top — the Alchemist — into the next hand first; the deck is deep enough
// that no shuffle could have brought a discarded copy into hand instead.
func TestAlchemyAlchemistFullTurnTopdecksWithPotionPlayed(t *testing.T) {
	_, o, k := newTestPlayers()
	p := hookPlayer("p", &PlayerPriorities{
		Name:                 "p",
		ActionPlayPriority:   []CardCondition{{CardID: "alchemist", Condition: always()}},
		TreasurePlayPriority: []CardCondition{{CardID: "potion", Condition: always()}, {CardID: "copper", Condition: always()}},
		// No BuyPriority: PurchasePhase buys nothing.
	})
	p.Hand = map[string]int{"alchemist": 1, "potion": 1}
	p.Cards = map[string]int{"alchemist": 1, "potion": 1, "copper": 2, "estate": 10}
	// Alchemist draws the 2 coppers; the remaining deck is 10 estates.
	p.Deck = []string{"copper", "copper"}
	for i := 0; i < 10; i++ {
		p.Deck = append(p.Deck, "estate")
	}
	p.Actions = 1
	p.Buys = 1
	p.Turn(o, k)
	if p.TurnNumber != 1 {
		t.Fatalf("expected a real Turn to have run, TurnNumber=%d", p.TurnNumber)
	}
	if p.Hand["alchemist"] != 1 {
		t.Fatalf("expected Alchemist topdecked at Clean-up then drawn first (deck top), hand=%v deck=%v discard=%v", p.Hand, p.Deck, p.Discard)
	}
	total := p.Hand["alchemist"] + countID(p.Deck, "alchemist") + countID(p.Discard, "alchemist") + countID(p.CardsInPlay, "alchemist")
	if total != 1 || countID(p.Discard, "alchemist") != 0 {
		t.Fatalf("expected exactly one Alchemist and none discarded, total=%d discard=%v", total, p.Discard)
	}
	if p.Cards["alchemist"] != 1 {
		t.Fatalf("expected Cards[alchemist] unchanged at 1, got %d", p.Cards["alchemist"])
	}
	if countID(p.Discard, "potion") != 1 || countID(p.Discard, "copper") != 2 {
		t.Fatalf("expected played Potion and 2 Coppers discarded once each, discard=%v", p.Discard)
	}
	// Cleanup Draw(5) took the Alchemist plus 4 of the 10 estates.
	if p.Hand["estate"] != 4 || len(p.Deck) != 6 || countID(p.Deck, "estate") != 6 || len(p.CardsInPlay) != 0 {
		t.Fatalf("expected hand estate=4, deck 6 estates, empty play; hand=%v deck=%v inPlay=%v", p.Hand, p.Deck, p.CardsInPlay)
	}
}

// Herbalist through a real Turn: a Treasure played later in the turn
// (Gold) is in play at Clean-up, so the most valuable Treasure is
// topdecked exactly once under Wave-3 live-remainder cleanup.
func TestAlchemyHerbalistFullTurnTopdecksTreasurePlayedLater(t *testing.T) {
	_, o, k := newTestPlayers()
	p := hookPlayer("p", &PlayerPriorities{
		Name:                 "p",
		ActionPlayPriority:   []CardCondition{{CardID: "herbalist", Condition: always()}},
		TreasurePlayPriority: []CardCondition{{CardID: "gold", Condition: always()}, {CardID: "copper", Condition: always()}},
	})
	p.Hand = map[string]int{"herbalist": 1, "gold": 1, "copper": 1}
	p.Cards = map[string]int{"herbalist": 1, "gold": 1, "copper": 1, "estate": 10}
	for i := 0; i < 10; i++ {
		p.Deck = append(p.Deck, "estate")
	}
	p.Actions = 1
	p.Buys = 1
	p.Turn(o, k)
	if p.Hand["gold"] != 1 {
		t.Fatalf("expected Gold topdecked at Clean-up then drawn first (deck top), hand=%v deck=%v discard=%v", p.Hand, p.Deck, p.Discard)
	}
	total := p.Hand["gold"] + countID(p.Deck, "gold") + countID(p.Discard, "gold") + countID(p.CardsInPlay, "gold")
	if total != 1 || countID(p.Discard, "gold") != 0 {
		t.Fatalf("expected exactly one Gold and none discarded, total=%d discard=%v", total, p.Discard)
	}
	if p.Cards["gold"] != 1 {
		t.Fatalf("expected Cards[gold] unchanged at 1, got %d", p.Cards["gold"])
	}
	if countID(p.Discard, "herbalist") != 1 || countID(p.Discard, "copper") != 1 {
		t.Fatalf("expected Herbalist and Copper discarded once each, discard=%v", p.Discard)
	}
	if p.Hand["estate"] != 4 || len(p.Deck) != 6 || countID(p.Deck, "estate") != 6 {
		t.Fatalf("expected hand estate=4 and deck 6 estates, hand=%v deck=%v", p.Hand, p.Deck)
	}
}

// Alchemist through a real Turn with NO Potion in play (the Potion stays
// in hand, which does not count): nothing is topdecked and the played
// Alchemist is discarded exactly once.
func TestAlchemyAlchemistFullTurnNoPotionInPlayDiscardsOnce(t *testing.T) {
	_, o, k := newTestPlayers()
	p := hookPlayer("p", &PlayerPriorities{
		Name:                 "p",
		ActionPlayPriority:   []CardCondition{{CardID: "alchemist", Condition: always()}},
		TreasurePlayPriority: []CardCondition{{CardID: "copper", Condition: always()}},
	})
	p.Hand = map[string]int{"alchemist": 1, "potion": 1}
	p.Cards = map[string]int{"alchemist": 1, "potion": 1, "copper": 2, "estate": 10}
	p.Deck = []string{"copper", "copper"}
	for i := 0; i < 10; i++ {
		p.Deck = append(p.Deck, "estate")
	}
	p.Actions = 1
	p.Buys = 1
	p.Turn(o, k)
	if p.Hand["alchemist"] != 0 || countID(p.Deck, "alchemist") != 0 {
		t.Fatalf("expected no topdeck without a Potion in play, hand=%v deck=%v", p.Hand, p.Deck)
	}
	if countID(p.Discard, "alchemist") != 1 {
		t.Fatalf("expected Alchemist discarded exactly once, discard=%v", p.Discard)
	}
	if p.Cards["alchemist"] != 1 {
		t.Fatalf("expected Cards[alchemist] unchanged at 1, got %d", p.Cards["alchemist"])
	}
	if countID(p.Discard, "potion") != 1 || countID(p.Discard, "copper") != 2 {
		t.Fatalf("expected unplayed Potion discarded from hand and 2 Coppers from play, discard=%v", p.Discard)
	}
	if p.Hand["estate"] != 5 || len(p.Deck) != 5 {
		t.Fatalf("expected cleanup Draw(5) of estates, hand=%v deck=%v", p.Hand, p.Deck)
	}
}

// Possession stand-in (documented deviation; see the card comment): the
// opponent redraws a fresh hand, the owner banks next-turn resources, and
// no ownership, supply, or ExtraTurns state is faked.
func TestAlchemyPossessionStandInDoesNotFakeOwnership(t *testing.T) {
	p, o, k := newTestPlayers()
	o.Hand = map[string]int{"copper": 2, "estate": 1}
	o.Cards = map[string]int{"copper": 2, "estate": 11}
	for i := 0; i < 10; i++ {
		o.Deck = append(o.Deck, "estate")
	}
	p.Cards["possession"] = 1
	pileBefore := k.Supply["possession"].Count
	MustCard("possession").PlayAction(p, o, k)
	if totalInHand(o) != 5 || o.Hand["estate"] != 5 {
		t.Fatalf("expected opponent to redraw a fresh hand of 5 estates, hand=%v", o.Hand)
	}
	if countID(o.Discard, "copper") != 2 || countID(o.Discard, "estate") != 1 {
		t.Fatalf("expected opponent's old hand in discard, discard=%v", o.Discard)
	}
	if p.NextTurnCards != 5 || p.NextTurnActions != 1 || p.NextTurnBuys != 1 {
		t.Fatalf("expected owner to bank +5 Cards/+1 Action/+1 Buy next turn, got %d/%d/%d", p.NextTurnCards, p.NextTurnActions, p.NextTurnBuys)
	}
	if p.Cards["possession"] != 1 || o.Cards["copper"] != 2 || o.Cards["estate"] != 11 {
		t.Fatalf("expected Cards (ownership) unchanged, p=%v o=%v", p.Cards, o.Cards)
	}
	if k.Supply["possession"].Count != pileBefore {
		t.Fatalf("expected supply unchanged, pile=%d before=%d", k.Supply["possession"].Count, pileBefore)
	}
	if o.ExtraTurns != 0 || o.PendingNoBuy {
		t.Fatalf("expected ExtraTurns deliberately not set (mis-sequenced by RunGame), got ExtraTurns=%d PendingNoBuy=%v", o.ExtraTurns, o.PendingNoBuy)
	}

	// Nil opponent (direct call outside a Turn): no panic, owner banking
	// still applies, opponent part skipped.
	p2, _, _ := newTestPlayers()
	MustCard("possession").PlayAction(p2, nil, k)
	if p2.NextTurnCards != 5 || p2.NextTurnActions != 1 || p2.NextTurnBuys != 1 {
		t.Fatalf("expected nil-opponent call to bank next-turn resources, got %d/%d/%d", p2.NextTurnCards, p2.NextTurnActions, p2.NextTurnBuys)
	}
}

func TestAlchemyFamiliarRespectsAttackBlocked(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{}
	p.Deck = []string{"copper", "silver"}
	o.Hand["moat"] = 1
	o.Cards["moat"] = 1
	beforeCurses := o.Cards["curse"]
	beforePile := k.Supply["curse"].Count
	MustCard("familiar").PlayAction(p, o, k)
	// Owner benefits unchanged.
	if p.Hand["copper"] != 1 {
		t.Fatalf("expected +1 card from Familiar despite block, hand=%v", p.Hand)
	}
	if p.Actions != 1 {
		t.Fatalf("expected +1 action from Familiar despite block, got %d", p.Actions)
	}
	// Blocked opponent gains no Curse.
	if o.Cards["curse"] != beforeCurses || k.Supply["curse"].Count != beforePile {
		t.Fatalf("expected no curse when blocked, curses=%d pile=%d (before %d/%d)",
			o.Cards["curse"], k.Supply["curse"].Count, beforeCurses, beforePile)
	}
}

func TestAlchemyScryingPoolRespectsAttackBlocked(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{}
	p.Deck = []string{"village", "copper", "gold"}
	o.Hand["moat"] = 1
	o.Deck = []string{"estate", "silver"}
	MustCard("scrying_pool").PlayAction(p, o, k)
	// Owner benefits unchanged: own reveal put village back, then the
	// draw-until-non-Action takes village and copper into hand.
	if p.Actions != 1 || p.Hand["village"] != 1 || p.Hand["copper"] != 1 {
		t.Fatalf("expected owner +1 Action and village+copper in hand, actions=%d hand=%v", p.Actions, p.Hand)
	}
	// Blocked opponent's top card is untouched (not discarded/put back).
	if len(o.Deck) != 2 || o.Deck[0] != "estate" || o.Deck[1] != "silver" || len(o.Discard) != 0 {
		t.Fatalf("expected opponent deck untouched when blocked, deck=%v discard=%v", o.Deck, o.Discard)
	}
}

func TestAlchemyCostsAndTypes(t *testing.T) {
	cases := []struct {
		id         string
		cost       int
		potionCost int
		types      []CardType
	}{
		{"potion", 4, 0, []CardType{CardTypeTreasure}},
		{"herbalist", 2, 0, []CardType{CardTypeAction}},
		{"transmute", 0, 1, []CardType{CardTypeAction}},
		{"vineyard", 0, 1, []CardType{CardTypeVictory}},
		{"apothecary", 2, 1, []CardType{CardTypeAction}},
		{"scrying_pool", 2, 1, []CardType{CardTypeAction, CardTypeAttack}},
		{"university", 2, 1, []CardType{CardTypeAction}},
		{"alchemist", 3, 1, []CardType{CardTypeAction}},
		{"familiar", 3, 1, []CardType{CardTypeAction, CardTypeAttack}},
		{"philosophers_stone", 3, 1, []CardType{CardTypeTreasure}},
		{"golem", 4, 1, []CardType{CardTypeAction}},
		{"apprentice", 5, 0, []CardType{CardTypeAction}},
		{"possession", 6, 1, []CardType{CardTypeAction}},
	}
	for _, tc := range cases {
		card := MustCard(tc.id)
		if card.Cost != tc.cost || card.PotionCost != tc.potionCost {
			t.Fatalf("%s: expected cost %d+%dP, got %d+%dP", tc.id, tc.cost, tc.potionCost, card.Cost, card.PotionCost)
		}
		for _, typ := range tc.types {
			if !card.HasType(typ) {
				t.Fatalf("%s: expected type %s", tc.id, typ)
			}
		}
	}
}

// Wave-5 choice-policy tests: with no strategy entries the defaults below
// reproduce the pre-Wave-5 behaviour asserted by the earlier tests in this
// file; each override arm changes exactly one migrated decision point.

func TestAlchemyHerbalistCleanupChoicePolicyMayDo(t *testing.T) {
	card := MustCard("herbalist")
	setup := func(p *Player) {
		p.CardsInPlay = []string{"herbalist", "copper", "gold"}
		p.Cards["herbalist"] = 1
		p.Cards["copper"] = 1
		p.Cards["gold"] = 1
		p.Deck = []string{"estate", "silver"}
	}

	// Default (no MayPriority entry): most valuable Treasure topdecked.
	p, o, k := newTestPlayers()
	setup(p)
	card.CleanupEffect(p, o, k)
	if len(p.Deck) != 3 || p.Deck[0] != "gold" {
		t.Fatalf("default herbalist: expected gold on top of deck, deck=%v", p.Deck)
	}

	// MayDo deny: nothing topdecked, play area unchanged.
	p2, o2, k2 := newTestPlayers()
	p2.Priorities = &PlayerPriorities{MayPriority: []CardCondition{{CardID: "herbalist", Condition: neverCond()}}}
	setup(p2)
	card.CleanupEffect(p2, o2, k2)
	if len(p2.Deck) != 2 || p2.Deck[0] != "estate" || p2.Deck[1] != "silver" {
		t.Fatalf("herbalist MayDo deny: expected deck unchanged, deck=%v", p2.Deck)
	}
	if len(p2.CardsInPlay) != 3 || p2.CardsInPlay[2] != "gold" {
		t.Fatalf("herbalist MayDo deny: expected CardsInPlay unchanged, inPlay=%v", p2.CardsInPlay)
	}
}

func TestAlchemyAlchemistCleanupChoicePolicyMayDo(t *testing.T) {
	card := MustCard("alchemist")
	setup := func(p *Player) {
		p.CardsInPlay = []string{"alchemist", "potion"}
		p.Cards["alchemist"] = 1
		p.Cards["potion"] = 1
		p.Deck = []string{"copper"}
	}

	// Default (no MayPriority entry): Alchemist topdecked with Potion in play.
	p, o, k := newTestPlayers()
	setup(p)
	card.CleanupEffect(p, o, k)
	if len(p.Deck) != 2 || p.Deck[0] != "alchemist" {
		t.Fatalf("default alchemist: expected alchemist on top of deck, deck=%v", p.Deck)
	}

	// MayDo deny: nothing topdecked even with a Potion in play.
	p2, o2, k2 := newTestPlayers()
	p2.Priorities = &PlayerPriorities{MayPriority: []CardCondition{{CardID: "alchemist", Condition: neverCond()}}}
	setup(p2)
	card.CleanupEffect(p2, o2, k2)
	if len(p2.Deck) != 1 || p2.Deck[0] != "copper" {
		t.Fatalf("alchemist MayDo deny: expected deck unchanged, deck=%v", p2.Deck)
	}
	if len(p2.CardsInPlay) != 2 || p2.CardsInPlay[0] != "alchemist" {
		t.Fatalf("alchemist MayDo deny: expected CardsInPlay unchanged, inPlay=%v", p2.CardsInPlay)
	}
}

func TestAlchemyUniversityChoicePolicyMayDo(t *testing.T) {
	// Default (no MayPriority entry): gains the BuyPriority Action.
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{
		BuyPriority: []CardCondition{{CardID: "smithy", Condition: always()}},
	}
	MustCard("university").PlayAction(p, o, k)
	if p.Actions != 2 || p.Cards["smithy"] != 1 {
		t.Fatalf("default university: expected +2 Actions and a smithy gain, actions=%d cards=%v", p.Actions, p.Cards)
	}

	// MayDo deny: +2 Actions still apply, but no gain.
	p2, o2, k2 := newTestPlayers()
	p2.Priorities = &PlayerPriorities{
		BuyPriority: []CardCondition{{CardID: "smithy", Condition: always()}},
		MayPriority: []CardCondition{{CardID: "university", Condition: neverCond()}},
	}
	MustCard("university").PlayAction(p2, o2, k2)
	if p2.Actions != 2 {
		t.Fatalf("university MayDo deny: expected +2 Actions, got %d", p2.Actions)
	}
	if p2.Cards["smithy"] != 0 {
		t.Fatalf("university MayDo deny: expected no gain, cards=%v", p2.Cards)
	}
}

func TestAlchemyScryingPoolChoicePolicyModeOverride(t *testing.T) {
	// Default (no ModePriority entry) is covered by
	// TestAlchemyScryingPoolDrawsUntilNonAction: owner village put back,
	// opponent estate (Victory) discarded.

	// Mode "put_back": opponent estate stays on top instead of discarded.
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{ModePriority: []ModeChoice{
		{CardCondition: CardCondition{CardID: "scrying_pool", Condition: always()}, Mode: "put_back"},
	}}
	p.Hand = map[string]int{}
	p.Deck = []string{"village", "smithy", "copper", "gold"}
	o.Deck = []string{"estate", "silver"}
	MustCard("scrying_pool").PlayAction(p, o, k)
	if p.Hand["village"] != 1 || p.Hand["smithy"] != 1 || p.Hand["copper"] != 1 {
		t.Fatalf("scrying_pool put_back: expected village, smithy, copper in hand, hand=%v", p.Hand)
	}
	if len(o.Deck) != 2 || o.Deck[0] != "estate" || o.Deck[1] != "silver" || len(o.Discard) != 0 {
		t.Fatalf("scrying_pool put_back: expected opponent estate put back, deck=%v discard=%v", o.Deck, o.Discard)
	}

	// Mode "discard": owner village is discarded (not put back), so the
	// draw-until-non-Action loop starts at smithy and stops at copper.
	p2, o2, k2 := newTestPlayers()
	p2.Priorities = &PlayerPriorities{ModePriority: []ModeChoice{
		{CardCondition: CardCondition{CardID: "scrying_pool", Condition: always()}, Mode: "discard"},
	}}
	p2.Hand = map[string]int{}
	p2.Deck = []string{"village", "smithy", "copper", "gold"}
	o2.Deck = []string{"estate", "silver"}
	MustCard("scrying_pool").PlayAction(p2, o2, k2)
	if p2.Hand["village"] != 0 || p2.Hand["smithy"] != 1 || p2.Hand["copper"] != 1 || p2.Hand["gold"] != 0 {
		t.Fatalf("scrying_pool discard: expected smithy+copper in hand only, hand=%v", p2.Hand)
	}
	if len(p2.Discard) != 1 || p2.Discard[0] != "village" || len(p2.Deck) != 1 || p2.Deck[0] != "gold" {
		t.Fatalf("scrying_pool discard: expected village discarded and gold left, discard=%v deck=%v", p2.Discard, p2.Deck)
	}
	if len(o2.Deck) != 1 || o2.Deck[0] != "silver" || len(o2.Discard) != 1 || o2.Discard[0] != "estate" {
		t.Fatalf("scrying_pool discard: expected opponent estate discarded, deck=%v discard=%v", o2.Deck, o2.Discard)
	}
}

func TestAlchemyGolemChoicePolicyReverseOrder(t *testing.T) {
	// Deck top two non-Golem Actions are smithy then village.
	setup := func(p *Player) {
		p.Deck = []string{"smithy", "village", "copper", "copper", "copper"}
	}

	// Default (no ModePriority entry): play in revealed order.
	p, o, k := newTestPlayers()
	setup(p)
	MustCard("golem").PlayAction(p, o, k)
	if len(p.CardsInPlay) != 2 || p.CardsInPlay[0] != "smithy" || p.CardsInPlay[1] != "village" {
		t.Fatalf("default golem: expected revealed order smithy,village in play, inPlay=%v", p.CardsInPlay)
	}

	// Mode "reverse": play in the opposite order.
	p2, o2, k2 := newTestPlayers()
	p2.Priorities = &PlayerPriorities{ModePriority: []ModeChoice{
		{CardCondition: CardCondition{CardID: "golem", Condition: always()}, Mode: "reverse"},
	}}
	setup(p2)
	MustCard("golem").PlayAction(p2, o2, k2)
	if len(p2.CardsInPlay) != 2 || p2.CardsInPlay[0] != "village" || p2.CardsInPlay[1] != "smithy" {
		t.Fatalf("golem reverse: expected village,smithy in play, inPlay=%v", p2.CardsInPlay)
	}
}

func TestAlchemyApothecaryChoicePolicyReversePutBack(t *testing.T) {
	// Default (no ModePriority entry) is covered by
	// TestAlchemyApothecaryTakesCoppersAndPotions: put-back cards keep
	// their revealed order (estate, silver, gold).

	// Mode "reverse": put-back cards come back in reverse revealed order.
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{ModePriority: []ModeChoice{
		{CardCondition: CardCondition{CardID: "apothecary", Condition: always()}, Mode: "reverse"},
	}}
	p.Hand = map[string]int{}
	p.Deck = []string{"copper", "estate", "potion", "silver", "gold"}
	MustCard("apothecary").PlayAction(p, o, k)
	if p.Hand["copper"] != 1 || p.Hand["potion"] != 1 {
		t.Fatalf("apothecary reverse: expected copper and potion in hand, hand=%v", p.Hand)
	}
	if len(p.Deck) != 3 || p.Deck[0] != "gold" || p.Deck[1] != "silver" || p.Deck[2] != "estate" {
		t.Fatalf("apothecary reverse: expected gold, silver, estate put back, deck=%v", p.Deck)
	}
}
