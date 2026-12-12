package core

import (
	"math/rand"
	"testing"
)

func testPriorities() *PlayerPriorities {
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	return &PlayerPriorities{
		Name:                 "test",
		BuyPriority:          []CardCondition{{CardID: "province", Condition: always}, {CardID: "gold", Condition: always}, {CardID: "silver", Condition: always}},
		ActionPlayPriority:   []CardCondition{{CardID: "merchant", Condition: always}, {CardID: "chapel", Condition: always}},
		TreasurePlayPriority: []CardCondition{{CardID: "gold", Condition: always}, {CardID: "silver", Condition: always}, {CardID: "copper", Condition: always}},
		TrashPriority:        []CardCondition{{CardID: "curse", Condition: always}, {CardID: "estate", Condition: always}, {CardID: "copper", Condition: always}},
	}
}

func newTestPlayers() (*Player, *Player, *Kingdom) {
	k := NewKingdom(2)
	p := NewPlayer("p1", testPriorities(), rand.New(rand.NewSource(1)))
	o := NewPlayer("p2", testPriorities(), rand.New(rand.NewSource(2)))
	return p, o, k
}

func TestMoneylenderTrashesCopper(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1
	MustCard("moneylender").PlayAction(p, o, k)
	if p.Coins != 3 {
		t.Fatalf("expected +3 coins, got %d", p.Coins)
	}
	if p.Hand["copper"] != 0 || p.Cards["copper"] != 0 {
		t.Fatal("expected copper to be trashed")
	}
}

func TestWitchGivesCurse(t *testing.T) {
	p, o, k := newTestPlayers()
	before := o.Cards["curse"]
	MustCard("witch").PlayAction(p, o, k)
	if o.Cards["curse"] != before+1 {
		t.Fatalf("expected opponent to gain curse, got %d", o.Cards["curse"]-before)
	}
}

func TestGardensScoring(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Cards["gardens"] = 1
	p.Cards["copper"] = 23
	if vp := MustCard("gardens").Points(p); vp != 2 {
		t.Fatalf("expected gardens to be worth 2 VP, got %d", vp)
	}
}

func TestMilitiaBlockedByMoatInHand(t *testing.T) {
	p, o, k := newTestPlayers()
	o.Hand["moat"] = 1
	o.Hand["copper"] = 4
	MustCard("militia").PlayAction(p, o, k)
	if p.Coins != 2 {
		t.Fatalf("owner +2 coins unaffected by block, got %d", p.Coins)
	}
	if totalInHand(o) != 5 {
		t.Fatalf("moat in hand should block militia discard, opponent hand=%d", totalInHand(o))
	}
	// Control: without a Moat the opponent discards down to 3.
	p2, o2, k2 := newTestPlayers()
	o2.Hand["copper"] = 5
	MustCard("militia").PlayAction(p2, o2, k2)
	if totalInHand(o2) != 3 {
		t.Fatalf("unblocked militia should discard opponent to 3, got %d", totalInHand(o2))
	}
}

func TestThroneRoomSkipsItselfWithTwoCopiesInHand(t *testing.T) {
	// Self-target guard: with Throne Room first in ActionPlayPriority
	// and two copies in hand, Throne Room must target the Smithy (and
	// play it twice), never recursively target another Throne Room.
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{
		Name:               "p",
		ActionPlayPriority: []CardCondition{{CardID: "throne_room", Condition: always()}, {CardID: "smithy", Condition: always()}},
	}
	p.Hand["throne_room"] = 2
	p.Hand["smithy"] = 1
	p.Cards["throne_room"] = 2
	p.Cards["smithy"] = 1
	p.Deck = obsDeckOf("copper", 10)
	p.Actions = 1
	if !p.PlayActionFromHand("throne_room", o, k) {
		t.Fatal("expected throne room to play")
	}
	// Smithy played twice (draws 6), targeted copy in play exactly
	// once, and the spare Throne Room remains untouched in hand.
	if p.Hand["smithy"] != 0 || countID(p.CardsInPlay, "smithy") != 1 {
		t.Fatalf("smithy should be in play exactly once, hand=%v inPlay=%v", p.Hand, p.CardsInPlay)
	}
	if p.Hand["copper"] != 6 {
		t.Fatalf("smithy twice should draw 6 coppers, hand=%v", p.Hand)
	}
	if p.Hand["throne_room"] != 1 || countID(p.CardsInPlay, "throne_room") != 1 {
		t.Fatalf("spare throne room must stay in hand: hand=%v inPlay=%v", p.Hand, p.CardsInPlay)
	}
}

func TestChapelTrashesOnlyJunk(t *testing.T) {
	// Junk-guard (kept as-is): trashes curse/estate/copper, then stops
	// even though chooseTrashFromHand's fallback now returns the
	// weakest remaining card (Silver) — Chapel itself refuses it.
	p, o, k := newTestPlayers()
	for _, id := range []string{"curse", "estate", "copper", "silver", "gold"} {
		p.Hand[id] = 1
		p.Cards[id] = 1
	}
	MustCard("chapel").PlayAction(p, o, k)
	for _, id := range []string{"curse", "estate", "copper"} {
		if k.Trash[id] != 1 || p.Hand[id] != 0 || p.Cards[id] != 0 {
			t.Fatalf("%s should be trashed: trash=%d hand=%v cards=%v", id, k.Trash[id], p.Hand, p.Cards)
		}
	}
	if p.Hand["silver"] != 1 || p.Hand["gold"] != 1 || k.Trash["silver"] != 0 || k.Trash["gold"] != 0 {
		t.Fatalf("silver/gold must survive chapel, hand=%v trash=%v", p.Hand, k.Trash)
	}
}

func TestChapelTrashesNothingWithoutJunk(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["silver"] = 1
	p.Hand["gold"] = 1
	p.Cards["silver"] = 1
	p.Cards["gold"] = 1
	MustCard("chapel").PlayAction(p, o, k)
	if p.Hand["silver"] != 1 || p.Hand["gold"] != 1 || len(k.Trash) != 0 {
		t.Fatalf("chapel must trash nothing here, hand=%v trash=%v", p.Hand, k.Trash)
	}
}

func TestChapelJunkDefaultExcludesExpensiveVictoryAndCheapActions(t *testing.T) {
	// Pins the Victory<=$2-scoped Chapel junk predicate: Duchy/Province
	// (Victory over $2) and Pawn ($2 Action) are junk under the common
	// IsJunkTrash union but must NOT count toward Chapel's default
	// amount, so a hand with only those (+Silver) trashes nothing.
	p, o, k := newTestPlayers()
	for _, id := range []string{"duchy", "province", "pawn", "silver"} {
		p.Hand[id] = 1
		p.Cards[id] = 1
	}
	MustCard("chapel").PlayAction(p, o, k)
	for _, id := range []string{"duchy", "province", "pawn", "silver"} {
		if p.Hand[id] != 1 || k.Trash[id] != 0 {
			t.Fatalf("%s must survive chapel default: hand=%v trash=%v", id, p.Hand, k.Trash)
		}
	}
	if len(k.Trash) != 0 {
		t.Fatalf("chapel must trash nothing here, trash=%v", k.Trash)
	}
}

func TestWorkshopPriorityOnlyNoFallbackGain(t *testing.T) {
	// Pins the preserved chooseBuyUpToCost semantics (priority-only):
	// with BuyPriority containing only Province ($8 > Workshop's $4
	// limit) Workshop gains nothing, even though Silver ($3) is in
	// supply. The canonical ChooseGainUpToCost fallback would gain
	// Silver here; that deviation is not approved for this sweep.
	p, o, k := newTestPlayers()
	if k.Supply["silver"] == nil || k.Supply["silver"].Count <= 0 {
		t.Fatal("test setup: silver pile must be non-empty")
	}
	p.Priorities.BuyPriority = []CardCondition{{CardID: "province", Condition: always()}}
	MustCard("workshop").PlayAction(p, o, k)
	if p.Cards["silver"] != 0 || countID(p.Discard, "silver") != 0 || len(k.Trash) != 0 {
		t.Fatalf("workshop must not fall back to silver: cards=%v discard=%v trash=%v", p.Cards, p.Discard, k.Trash)
	}
	if len(p.Discard) != 0 {
		t.Fatalf("workshop must gain nothing here, discard=%v", p.Discard)
	}
}

func TestLegacyHasCoinInTextFlags(t *testing.T) {
	// Phase 6B: HasCoinInText is set from the module en text
	// (+[N] coin pattern; treasures skipped). Pin a sample across
	// the legacy expansions, in both directions.
	truthy := []string{
		"chancellor", "merchant", "vassal", "militia", "moneylender", "market", "festival",
		"pawn", "steward", "bridge", "minion", "lighthouse", "salvager", "bazaar",
		"trade_route", "bishop", "monument", "city", "vault", "goons", "peddler",
		"fortune_teller", "horse_traders", "harvest", "jester",
		"duchess", "oasis", "nomad_camp", "mandarin", "haggler",
	}
	for _, id := range truthy {
		if !MustCard(id).HasCoinInText {
			t.Fatalf("%s must have HasCoinInText (module text has a +coin amount)", id)
		}
	}
	falsy := []string{
		"cellar", "smithy", "village", "workshop", "chapel", "witch", "laboratory",
		"courtyard", "masquerade", "diplomat", "torturer", "nobles",
		"pearl_diver", "warehouse", "caravan", "haven", "ghost_ship",
		"watchtower", "counting_house", "mint", "rabble", "expand", "forge", "kings_court",
		"hamlet", "menagerie", "remake", "hunting_party",
		"develop", "oracle", "scheme", "trader", "embassy", "highway", "margrave", "stables", "border_village",
		// Treasures are skipped even though their text has coin amounts.
		"copper", "silver", "gold", "loan", "quarry", "fools_gold", "cache", "horn_of_plenty",
	}
	for _, id := range falsy {
		if MustCard(id).HasCoinInText {
			t.Fatalf("%s must not have HasCoinInText (no +coin amount in module text, or a Treasure)", id)
		}
	}
}

func TestPoacherDiscardsPerEmptyPile(t *testing.T) {
	// emptyPileCount rewire pin: exactly the silver and gold piles are
	// empty, so Poacher discards 2 cards (after drawing 1 Copper).
	p, o, k := newTestPlayers()
	k.Supply["silver"].Count = 0
	k.Supply["gold"].Count = 0
	p.Hand["copper"] = 3
	p.Cards["copper"] = 3
	p.Deck = []string{"copper"}
	MustCard("poacher").PlayAction(p, o, k)
	if p.Coins != 1 || p.Actions != 1 {
		t.Fatalf("poacher bonuses wrong: coins=%d actions=%d", p.Coins, p.Actions)
	}
	if totalInHand(p) != 2 || countID(p.Discard, "copper") != 2 {
		t.Fatalf("poacher must discard exactly 2 (empty piles): hand=%v discard=%v", p.Hand, p.Discard)
	}
}

func TestAdventurerFindsTwoTreasures(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"estate", "copper", "chapel", "silver"}
	p.Hand = map[string]int{}
	MustCard("adventurer").PlayAction(p, o, k)
	if p.Hand["copper"] != 1 || p.Hand["silver"] != 1 {
		t.Fatalf("expected adventurer to find copper+silver, got hand=%v", p.Hand)
	}
}

func TestCellarChoicePolicyDefaultDiscardsVictoryOnly(t *testing.T) {
	// Default (no AmountPriority): discards exactly the Victory cards
	// in hand (the old junk-only count) and draws that many.
	p, o, k := newTestPlayers()
	p.Hand["cellar"] = 1
	p.Hand["estate"] = 1
	p.Hand["duchy"] = 1
	p.Hand["copper"] = 2
	p.Hand["silver"] = 1
	p.Hand["gold"] = 1
	p.Cards["cellar"], p.Cards["estate"], p.Cards["duchy"] = 1, 1, 1
	p.Cards["copper"], p.Cards["silver"], p.Cards["gold"] = 2, 1, 1
	p.Deck = []string{"copper", "copper", "copper"}
	MustCard("cellar").PlayAction(p, o, k)
	if p.Actions != 1 {
		t.Fatalf("cellar: expected +1 Action, got %d", p.Actions)
	}
	if p.Hand["estate"] != 0 || p.Hand["duchy"] != 0 {
		t.Fatalf("default cellar must discard both Victory cards, hand=%v", p.Hand)
	}
	if countID(p.Discard, "estate") != 1 || countID(p.Discard, "duchy") != 1 || len(p.Discard) != 2 {
		t.Fatalf("default cellar must discard exactly estate+duchy, discard=%v", p.Discard)
	}
	// 2 kept Coppers + 2 drawn Coppers; Silver/Gold/Cellar untouched.
	if p.Hand["copper"] != 4 || p.Hand["silver"] != 1 || p.Hand["gold"] != 1 || p.Hand["cellar"] != 1 {
		t.Fatalf("default cellar must keep non-Victory cards and draw 2, hand=%v", p.Hand)
	}
}

func TestCellarChoicePolicyAmountOverrideDiscardsValuable(t *testing.T) {
	// Override: AmountPriority amount=1 with Gold ranked first in
	// BeneficialDiscardPriority discards the Gold even though it is
	// not junk, and keeps the Estate the default would have discarded.
	p, o, k := newTestPlayers()
	p.Priorities.BeneficialDiscardPriority = []CardCondition{{CardID: "gold", Condition: always()}}
	p.Priorities.AmountPriority = []AmountChoice{
		{CardCondition: CardCondition{CardID: "cellar", Condition: always()}, Amount: 1},
	}
	p.Hand["cellar"] = 1
	p.Hand["gold"] = 1
	p.Hand["estate"] = 1
	p.Hand["copper"] = 1
	p.Cards["cellar"], p.Cards["gold"], p.Cards["estate"], p.Cards["copper"] = 1, 1, 1, 1
	p.Deck = []string{"copper", "copper"}
	MustCard("cellar").PlayAction(p, o, k)
	if p.Hand["gold"] != 0 || countID(p.Discard, "gold") != 1 || len(p.Discard) != 1 {
		t.Fatalf("cellar override must discard exactly the gold, hand=%v discard=%v", p.Hand, p.Discard)
	}
	if p.Hand["estate"] != 1 {
		t.Fatalf("cellar override must keep the estate, hand=%v", p.Hand)
	}
	if p.Hand["copper"] != 2 {
		t.Fatalf("cellar override must draw 1 for the 1 discard, hand=%v", p.Hand)
	}
}
