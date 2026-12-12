package core

import (
	"math/rand"
	"testing"
)

func TestGuildsCandlestickMakerCoffers(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("candlestick_maker").PlayAction(p, o, k)
	if p.Actions != 1 || p.Buys != 1 || p.Coffers != 1 {
		t.Fatalf("expected +1 Action +1 Buy +1 Coffers, got actions=%d buys=%d coffers=%d", p.Actions, p.Buys, p.Coffers)
	}
}

func TestGuildsMasterpieceOverpayGainsSilvers(t *testing.T) {
	p, o, k := newTestPlayers()
	card := MustCard("masterpiece")
	if card.OverpayEffect == nil {
		t.Fatal("expected masterpiece to have an OverpayEffect")
	}
	card.OverpayEffect(p, o, k, 3)
	if p.Cards["silver"] != 3 {
		t.Fatalf("expected 3 silvers from overpaying $3, got %d", p.Cards["silver"])
	}
	card.PlayTreasure(p, 1)
	if p.Coins != 1 {
		t.Fatalf("expected masterpiece to be worth $1, got %d coins", p.Coins)
	}
}

func TestGuildsButcherSpendsCoffers(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Coffers = 3
	p.Hand["estate"] = 1
	p.Cards["estate"] = 1
	MustCard("butcher").PlayAction(p, o, k)
	// +2 Coffers (5 total), all spent; trashed Estate ($2) + 5 spent = cap $7 -> Gold ($6).
	if p.Coffers != 0 {
		t.Fatalf("expected all coffers spent, got %d", p.Coffers)
	}
	if p.Cards["estate"] != 0 {
		t.Fatalf("expected estate trashed, got %d", p.Cards["estate"])
	}
	if p.Cards["gold"] != 1 {
		t.Fatalf("expected gold gained with cap $7, got %d", p.Cards["gold"])
	}
}

func TestGuildsPlazaDiscardTreasureCoffers(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"estate"}
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1
	MustCard("plaza").PlayAction(p, o, k)
	if p.Coffers != 1 {
		t.Fatalf("expected +1 Coffers from discarding copper, got %d", p.Coffers)
	}
	if p.Hand["copper"] != 0 {
		t.Fatalf("expected copper discarded, hand=%v", p.Hand)
	}
	if p.Actions != 2 {
		t.Fatalf("expected +2 Actions, got %d", p.Actions)
	}
}

func TestGuildsStonemasonTrashGainsTwoCheaper(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["gold"] = 1
	p.Cards["gold"] = 1
	MustCard("stonemason").PlayAction(p, o, k)
	if p.Cards["gold"] != 0 {
		t.Fatalf("expected gold trashed, got %d", p.Cards["gold"])
	}
	// Two cards each costing less than Gold ($6); test priorities pick Silver ($3).
	if p.Cards["silver"] != 2 {
		t.Fatalf("expected 2 silvers gained, got %d (cards=%v)", p.Cards["silver"], p.Cards)
	}
}

func TestGuildsStonemasonOverpayExactCostActions(t *testing.T) {
	p, o, k := newTestPlayers()
	card := MustCard("stonemason")
	if card.OverpayEffect == nil {
		t.Fatal("expected stonemason to have an OverpayEffect")
	}
	// $0 overpaid (buying at exact cost) is not overpaying: gain nothing.
	card.OverpayEffect(p, o, k, 0)
	if len(p.Cards) != 0 {
		t.Fatalf("expected no gains at $0 overpaid, got %v", p.Cards)
	}
	// $2 overpaid: gain exactly 2 Action cards costing exactly $2 each.
	card.OverpayEffect(p, o, k, 2)
	total := 0
	for id, n := range p.Cards {
		total += n
		gained := MustCard(id)
		if !gained.HasType(CardTypeAction) || gained.Cost != 2 {
			t.Fatalf("expected $2 Actions from overpaying $2, gained %s (cost %d)", id, gained.Cost)
		}
	}
	if total != 2 {
		t.Fatalf("expected 2 cards gained from overpaying $2, got %d (%v)", total, p.Cards)
	}
}

// Common sweep (docs/common-mechanics.md §3): Stonemason's overpay pick
// now goes through ChooseGainExactCost instead of the deleted
// guildsExactCostAction. Approved deviations pinned here: (1) potion-cost
// cards are skipped in both phases (University, $2+Potion, is no longer
// gainable via a $2 overpay), and (2) BuyPriority Conditions are honoured
// (a never-condition priority no longer wins). The alphabetical fallback
// shape is unchanged.
func TestGuildsStonemasonOverpayExactCostApprovedDeviations(t *testing.T) {
	kingdomWith := func(piles map[string]int) *Kingdom {
		k := &Kingdom{
			Supply:       map[string]*SupplyPile{},
			Trash:        map[string]int{},
			EmptyPilesTo: 3,
		}
		for id, n := range piles {
			k.Supply[id] = &SupplyPile{CardID: id, Count: n}
		}
		return k
	}
	mkOwner := func(name string, buyPriority []CardCondition) *Player {
		return NewPlayer(name, &PlayerPriorities{BuyPriority: buyPriority}, rand.New(rand.NewSource(1)))
	}
	opp := mkOwner("opp", nil)
	card := MustCard("stonemason")

	// Potion skip: University is the always-priority $2 Action, but its
	// PotionCost makes it ineligible canonically, so the alphabetical
	// $2-Action fallback (Chapel) is gained twice instead.
	k := kingdomWith(map[string]int{"university": 10, "chapel": 10, "feast": 10, "smithy": 10})
	p := mkOwner("p", []CardCondition{{CardID: "university", Condition: always()}})
	card.OverpayEffect(p, opp, k, 2)
	if p.Cards["university"] != 0 {
		t.Fatalf("expected potion-cost university to be skipped on $2 overpay, cards=%v", p.Cards)
	}
	if p.Cards["chapel"] != 2 {
		t.Fatalf("expected 2 chapels from alphabetical fallback on $2 overpay, cards=%v", p.Cards)
	}

	// Condition honoured: a never-condition Smithy priority used to win
	// (Conditions were ignored); canonically it falls through to the
	// alphabetical $4-Action fallback (Feast, before Smithy).
	k2 := kingdomWith(map[string]int{"smithy": 10, "feast": 10})
	p2 := mkOwner("p2", []CardCondition{{CardID: "smithy", Condition: neverCond()}})
	card.OverpayEffect(p2, opp, k2, 4)
	if p2.Cards["smithy"] != 0 {
		t.Fatalf("expected never-condition smithy to be skipped on $4 overpay, cards=%v", p2.Cards)
	}
	if p2.Cards["feast"] != 2 {
		t.Fatalf("expected 2 feasts from alphabetical fallback on $4 overpay, cards=%v", p2.Cards)
	}
}

func TestGuildsTaxmanMoatBlocksOpponentDiscard(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1
	o.Hand["moat"] = 1
	o.Hand["copper"] = 5
	o.Cards["copper"] = 5
	MustCard("taxman").PlayAction(p, o, k)
	// Moat in hand blocks the attack part: no discard.
	if o.Hand["copper"] != 5 {
		t.Fatalf("expected moat to block taxman discard, opponent hand=%v", o.Hand)
	}
	if len(o.Discard) != 0 {
		t.Fatalf("expected no discard when blocked, got %v", o.Discard)
	}
	// Owner's part is unaffected: Copper trashed, Silver (trashed $0 + $3
	// cap, per test buy priorities) gained onto the top of the deck.
	if p.Hand["copper"] != 0 || p.Cards["copper"] != 0 {
		t.Fatalf("expected owner's copper trashed despite block, hand=%v cards=%v", p.Hand, p.Cards)
	}
	if len(p.Deck) == 0 || p.Deck[0] != "silver" {
		t.Fatalf("expected silver on top of owner's deck, got %v", p.Deck)
	}

	// Unblocked counterpart: same setup without the Moat discards a copy.
	p2, o2, k2 := newTestPlayers()
	p2.Hand["copper"] = 1
	p2.Cards["copper"] = 1
	o2.Hand["copper"] = 5
	o2.Cards["copper"] = 5
	MustCard("taxman").PlayAction(p2, o2, k2)
	if o2.Hand["copper"] != 4 {
		t.Fatalf("expected unblocked taxman to make opponent discard a copper, hand=%v", o2.Hand)
	}
}

// Baker Setup is WIRED in RunGame (game.go): when the seeded kingdom
// contains a "baker" pile (PileCount("baker") > 0 after
// RestrictToKingdom), each player starts with Coffers == 1. The
// players are RunGame locals, so starting Coffers cannot be asserted
// from outside after the game; this test documents the contract by
// (a) finding a seed whose SelectKingdomForSeed selection includes
// baker and checking the exact PileCount condition RunGame uses, and
// (b) smoke-running RunGame to completion on that seed.
func TestGuildsBakerSetupSelectionAndRunGameSmoke(t *testing.T) {
	var seed int64 = -1
	var selected []string
	for s := int64(0); s <= 2000 && seed < 0; s++ {
		sel := SelectKingdomForSeed(s, nil, 10)
		for _, id := range sel {
			if id == "baker" {
				seed = s
				selected = sel
				break
			}
		}
	}
	if seed < 0 {
		t.Fatal("expected a seed in [0,2000] whose kingdom selection includes baker")
	}

	// The exact condition RunGame checks before the first turn.
	kingdom := NewKingdom(2)
	kingdom.RestrictToKingdom(selected, nil)
	if kingdom.PileCount("baker") <= 0 {
		t.Fatalf("expected baker pile present for seed %d selection %v, PileCount=%d", seed, selected, kingdom.PileCount("baker"))
	}

	// Baker's printed on-play effect is separate from Setup and exact.
	p, o, k := newTestPlayers()
	p.Deck = []string{"estate"}
	MustCard("baker").PlayAction(p, o, k)
	if p.Actions != 1 || p.Coffers != 1 || p.Hand["estate"] != 1 {
		t.Fatalf("expected baker on-play +1 Action/+1 Coffers/draw, got actions=%d coffers=%d hand=%v", p.Actions, p.Coffers, p.Hand)
	}

	// Smoke: a full game on a baker-containing seed completes.
	mkPriorities := func(name string) *PlayerPriorities {
		return &PlayerPriorities{
			Name:                 name,
			BuyPriority:          []CardCondition{{CardID: "gold", Condition: always()}, {CardID: "province", Condition: always()}},
			ActionPlayPriority:   []CardCondition{{CardID: "baker", Condition: always()}},
			TreasurePlayPriority: []CardCondition{{CardID: "copper", Condition: always()}, {CardID: "silver", Condition: always()}, {CardID: "gold", Condition: always()}},
		}
	}
	if _, err := RunGame(seed, true, mkPriorities("p1"), mkPriorities("p2")); err != nil {
		t.Fatalf("expected RunGame(seed=%d with baker) to complete, got error: %v", seed, err)
	}
}

func TestGuildsSoothsayerMoatBlocksOpponent(t *testing.T) {
	p, o, k := newTestPlayers()
	o.Hand["moat"] = 1
	o.Deck = []string{"estate"}
	MustCard("soothsayer").PlayAction(p, o, k)
	// Owner's part is unaffected: Gold gained.
	if p.Cards["gold"] != 1 {
		t.Fatalf("expected owner to gain gold, got %d", p.Cards["gold"])
	}
	// Blocked attack part: no Curse gained, so no draw either.
	if o.Cards["curse"] != 0 {
		t.Fatalf("expected moat to block curse gain, got %d", o.Cards["curse"])
	}
	if len(o.Deck) != 1 || o.Hand["estate"] != 0 {
		t.Fatalf("expected blocked opponent to not draw, deck=%v hand=%v", o.Deck, o.Hand)
	}
}

// Wave-5: Plaza's MayDo toggle denies the Treasure discard. The draw
// and +2 Actions still happen; no Treasure leaves hand and no Coffers
// are gained. (The default, no-entry path discarding a <=$1 Treasure
// is covered by TestGuildsPlazaDiscardTreasureCoffers.)
func TestGuildsPlazaChoicePolicyDeny(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities.MayPriority = []CardCondition{
		{CardID: "plaza", Condition: neverCond()},
	}
	p.Deck = []string{"estate"}
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1
	MustCard("plaza").PlayAction(p, o, k)
	if p.Coffers != 0 {
		t.Fatalf("expected no Coffers when plaza discard denied, got %d", p.Coffers)
	}
	if p.Hand["copper"] != 1 {
		t.Fatalf("expected copper kept when plaza discard denied, hand=%v", p.Hand)
	}
	if p.Actions != 2 {
		t.Fatalf("expected +2 Actions regardless of deny, got %d", p.Actions)
	}
	if p.Hand["estate"] != 1 {
		t.Fatalf("expected plaza draw regardless of deny, hand=%v", p.Hand)
	}
}

// Wave-5: Butcher's spend is a ChooseAmount capped at the Coffers
// held after the +2. Amount=1 over a starting 3 Coffers spends 1 of
// 5, leaving 4; trashed Estate ($2) + 1 spent = cap $3, so Silver
// (per test BuyPriority) is gained instead of the default Gold.
func TestGuildsButcherChoicePolicyAmountOverride(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities.AmountPriority = []AmountChoice{
		{CardCondition: CardCondition{CardID: "butcher", Condition: always()}, Amount: 1},
	}
	p.Coffers = 3
	p.Hand["estate"] = 1
	p.Cards["estate"] = 1
	MustCard("butcher").PlayAction(p, o, k)
	if p.Coffers != 4 {
		t.Fatalf("expected 4 Coffers left after spending 1 of 5, got %d", p.Coffers)
	}
	if p.Cards["estate"] != 0 {
		t.Fatalf("expected estate trashed, got %d", p.Cards["estate"])
	}
	if p.Cards["silver"] != 1 {
		t.Fatalf("expected silver gained with cap $3 (estate $2 + 1 spent), cards=%v", p.Cards)
	}
	if p.Cards["gold"] != 0 {
		t.Fatalf("expected no gold with cap $3, cards=%v", p.Cards)
	}
}

// Wave-5: Doctor naming via ModeChoice — Mode string is the card ID
// to name. Setup makes the heuristic name Copper (the only trash
// priority, and the most-owned card), so the default would trash the
// Copper in the top 3. Mode="estate" instead trashes the Estate and
// puts Copper/Silver back on top in reveal order. An unknown mode
// string IsCard-fails and falls back to the heuristic Copper.
func TestGuildsDoctorChoicePolicyNamedOverride(t *testing.T) {
	setup := func(mode string) (*Player, *Player, *Kingdom) {
		p, o, k := newTestPlayers()
		p.Priorities = &PlayerPriorities{
			TrashPriority: []CardCondition{{CardID: "copper", Condition: always()}},
			ModePriority: []ModeChoice{
				{CardCondition: CardCondition{CardID: "doctor", Condition: always()}, Mode: mode},
			},
		}
		p.Cards["copper"] = 3
		p.Cards["estate"] = 1
		p.Cards["silver"] = 1
		p.Deck = []string{"estate", "copper", "silver"}
		return p, o, k
	}

	// Override: name Estate, trash it, keep Copper and Silver on top.
	p, _, k := setup("estate")
	MustCard("doctor").PlayAction(p, nil, k)
	if k.Trash["estate"] != 1 || p.Cards["estate"] != 0 {
		t.Fatalf("expected estate trashed under doctor mode override: trash=%v cards=%v", k.Trash, p.Cards)
	}
	if k.Trash["copper"] != 0 || p.Cards["copper"] != 3 {
		t.Fatalf("expected copper kept under doctor mode override: trash=%v cards=%v", k.Trash, p.Cards)
	}
	if len(p.Deck) != 2 || p.Deck[0] != "copper" || p.Deck[1] != "silver" {
		t.Fatalf("expected kept cards back on top in reveal order [copper silver], got %v", p.Deck)
	}

	// Unknown mode: fall back to heuristic (Copper), trash only it.
	p2, _, k2 := setup("not_a_card")
	MustCard("doctor").PlayAction(p2, nil, k2)
	if k2.Trash["copper"] != 1 || p2.Cards["copper"] != 2 {
		t.Fatalf("expected heuristic copper trashed on unknown doctor mode: trash=%v cards=%v", k2.Trash, p2.Cards)
	}
	if k2.Trash["estate"] != 0 || p2.Cards["estate"] != 1 {
		t.Fatalf("expected estate kept on unknown doctor mode: trash=%v cards=%v", k2.Trash, p2.Cards)
	}
	if len(p2.Deck) != 2 || p2.Deck[0] != "estate" || p2.Deck[1] != "silver" {
		t.Fatalf("expected kept cards back on top in reveal order [estate silver], got %v", p2.Deck)
	}
}

// Wave-5: Journeyman uses the same naming encoding as Doctor. The
// heuristic names Copper (most-owned, 7 copies); Mode="estate"
// instead discards the revealed Estate and draws Copper/Silver/Gold
// (the spec reveals until 3 non-named cards are found).
func TestGuildsJourneymanChoicePolicyNamedOverride(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "journeyman", Condition: always()}, Mode: "estate"},
	}
	p.Cards["copper"] = 7
	p.Cards["estate"] = 1
	p.Cards["silver"] = 1
	p.Cards["gold"] = 1
	p.Deck = []string{"copper", "estate", "silver", "gold"}
	MustCard("journeyman").PlayAction(p, o, k)
	if p.Hand["copper"] != 1 || p.Hand["silver"] != 1 || p.Hand["gold"] != 1 {
		t.Fatalf("expected copper/silver/gold drawn to hand, hand=%v", p.Hand)
	}
	if p.Hand["estate"] != 0 {
		t.Fatalf("expected named estate not in hand, hand=%v", p.Hand)
	}
	found := false
	for _, id := range p.Discard {
		if id == "estate" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected named estate in discard pile, discard=%v", p.Discard)
	}
}
