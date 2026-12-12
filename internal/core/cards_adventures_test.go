package core

import "testing"

func ensureAdventuresPile(k *Kingdom, cardID string, count int) {
	if k.Supply[cardID] == nil {
		k.Supply[cardID] = &SupplyPile{CardID: cardID, Count: count}
	}
}

// Ranger: +1 Buy, flip the Journey token; +5 Cards iff it lands face up
// (every other play). Giant: flip; +$1 face down, +$5 face up plus trash
// a revealed $3-$6 card or make the opponent discard it and gain a Curse.
func TestJourneyTokenFlipRangerGiant(t *testing.T) {
	p, o, k := newTestPlayers()

	// Ranger, token starts face up -> flips down, no cards drawn.
	p.JourneyFaceUp = true
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	MustCard("ranger").PlayAction(p, o, k)
	if p.JourneyFaceUp {
		t.Fatal("expected Journey token face down after first Ranger")
	}
	if p.Buys != 1 {
		t.Fatalf("expected Ranger to give +1 Buy, got buys=%d", p.Buys)
	}
	if totalInHand(p) != 0 {
		t.Fatalf("expected no cards drawn when Ranger flips token face down, hand=%v", p.Hand)
	}
	// Ranger again: flips up -> draw 5.
	MustCard("ranger").PlayAction(p, o, k)
	if !p.JourneyFaceUp {
		t.Fatal("expected Journey token face up after second Ranger")
	}
	if p.Buys != 2 {
		t.Fatalf("expected Ranger to give another +1 Buy, got buys=%d", p.Buys)
	}
	if totalInHand(p) != 5 {
		t.Fatalf("expected Ranger to draw 5 when token lands face up, hand=%v", p.Hand)
	}

	// Giant, token starts face up -> flips down, only +$1, no attack.
	p.JourneyFaceUp = true
	p.Coins = 0
	o.Deck = []string{"silver"}
	o.Cards["silver"] = 1
	MustCard("giant").PlayAction(p, o, k)
	if p.JourneyFaceUp {
		t.Fatal("expected Journey token face down after first Giant")
	}
	if p.Coins != 1 {
		t.Fatalf("expected Giant face-down to give +$1, got coins=%d", p.Coins)
	}
	if o.Cards["silver"] != 1 {
		t.Fatal("expected no Giant attack when token lands face down")
	}
	// Giant again: flips up -> +$5 and attack trashes the revealed Silver ($3).
	MustCard("giant").PlayAction(p, o, k)
	if !p.JourneyFaceUp {
		t.Fatal("expected Journey token face up after second Giant")
	}
	if p.Coins != 6 {
		t.Fatalf("expected Giant face-up to add +$5 (total 6), got coins=%d", p.Coins)
	}
	if k.Trash["silver"] != 1 || o.Cards["silver"] != 0 {
		t.Fatalf("expected Giant attack to trash revealed silver, trash=%v oppCards=%v", k.Trash, o.Cards)
	}
}

// Page plays as +1 Card/+1 Action Traveller; the page -> treasure_hunter
// exchange happens in the coordinator's Cleanup for Travellers in play.
func TestPageExchangeSimulatedCleanup(t *testing.T) {
	p, _, k := newTestPlayers()

	if !MustCard("page").HasType(CardTypeTraveller) {
		t.Fatal("expected Page to be a Traveller")
	}
	p.Deck = []string{"copper"}
	MustCard("page").PlayAction(p, nil, k)
	if p.Hand["copper"] != 1 || p.Actions != 1 {
		t.Fatalf("expected Page +1 Card/+1 Action, hand=%v actions=%d", p.Hand, p.Actions)
	}

	// Put the played Page in play as the engine would, then let Cleanup
	// exchange it for a Treasure Hunter (page -> treasure_hunter).
	p.Cards["page"] = 1
	p.CardsInPlay = []string{"page"}
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper"}
	p.Cleanup()
	if p.Cards["page"] != 0 || p.Cards["treasure_hunter"] != 1 {
		t.Fatalf("expected owned page exchanged for treasure_hunter, cards=%v", p.Cards)
	}
	found := false
	for _, id := range p.Discard {
		if id == "treasure_hunter" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected exchanged treasure_hunter in discard after Cleanup, discard=%v", p.Discard)
	}
}

// Magpie: +1 Card/+1 Action; reveal the new top card -- Action/Victory
// gains a Magpie (card stays on top), Treasure goes into the hand.
func TestMagpieGainsMagpie(t *testing.T) {
	p, o, k := newTestPlayers()
	ensureAdventuresPile(k, "magpie", 10)

	// +1 Card draws the Copper; revealed Estate (Victory) -> gain a Magpie.
	p.Deck = []string{"copper", "estate"}
	MustCard("magpie").PlayAction(p, o, k)
	if p.Hand["copper"] != 1 {
		t.Fatalf("expected Magpie to draw the copper, hand=%v", p.Hand)
	}
	if p.Actions != 1 {
		t.Fatalf("expected Magpie +1 Action, got %d", p.Actions)
	}
	if p.Cards["magpie"] != 1 {
		t.Fatalf("expected Magpie to gain a Magpie on revealing a Victory card, cards=%v", p.Cards)
	}
	if len(p.Deck) != 1 || p.Deck[0] != "estate" {
		t.Fatalf("expected revealed Estate left on top of deck, deck=%v", p.Deck)
	}

	// +1 Card draws the Estate; revealed Silver (Treasure) -> into hand.
	p.Deck = []string{"estate", "silver"}
	MustCard("magpie").PlayAction(p, o, k)
	if p.Hand["silver"] != 1 {
		t.Fatalf("expected revealed Treasure to go into hand, hand=%v", p.Hand)
	}
	if p.Cards["magpie"] != 1 {
		t.Fatalf("expected no extra Magpie gained on a Treasure reveal, cards=%v", p.Cards)
	}
}

// Distant Lands: 0 VP until played onto the Tavern mat, then 4.
func TestDistantLandsScoring(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Cards["distant_lands"] = 1

	if vp := MustCard("distant_lands").Points(p); vp != 0 {
		t.Fatalf("expected Distant Lands worth 0 before being played to the Tavern mat, got %d", vp)
	}
	MustCard("distant_lands").PlayAction(p, o, k)
	if !adventuresOnTavernMat(p, "distant_lands") {
		t.Fatal("expected Distant Lands PlayAction to append itself to TavernMat")
	}
	if vp := MustCard("distant_lands").Points(p); vp != 4 {
		t.Fatalf("expected Distant Lands worth 4 on the Tavern mat, got %d", vp)
	}
	if vp := p.VP(); vp != 4 {
		t.Fatalf("expected player VP 4 from one matted Distant Lands, got %d", vp)
	}
}

// Coin of the Realm: $2 Treasure-Reserve worth $1 when played.
func TestCoinOfTheRealmTreasure(t *testing.T) {
	p, _, _ := newTestPlayers()
	card := MustCard("coin_of_the_realm")
	if card.Cost != 2 || !card.HasType(CardTypeTreasure) || !card.HasType(CardTypeReserve) {
		t.Fatalf("expected $2 Treasure-Reserve Coin of the Realm, got cost=%d types=%v", card.Cost, card.Types)
	}
	p.Hand["coin_of_the_realm"] = 1
	p.Cards["coin_of_the_realm"] = 1
	if !p.PlayTreasureFromHand("coin_of_the_realm", 1) {
		t.Fatal("expected Coin of the Realm to be playable as a Treasure")
	}
	if p.Coins != 1 {
		t.Fatalf("expected Coin of the Realm to be worth $1, got coins=%d", p.Coins)
	}
	if !adventuresOnTavernMat(p, "coin_of_the_realm") {
		t.Fatal("expected Coin of the Realm to record itself on the TavernMat")
	}
}

// Hireling is persistent: PlayAction only puts it on DurationMat, and
// DurationEffect draws 1 every turn without ever removing the entry.
func TestHirelingDurationEveryTurn(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "copper", "copper", "copper"}

	MustCard("hireling").PlayAction(p, o, k)
	if countID(p.DurationMat, "hireling") != 1 {
		t.Fatalf("expected Hireling on DurationMat after play, mat=%v", p.DurationMat)
	}
	if p.NextTurnCards != 0 {
		t.Fatalf("expected no NextTurnCards from Hireling, got %d", p.NextTurnCards)
	}

	dur := MustCard("hireling").DurationEffect
	if dur == nil {
		t.Fatal("expected Hireling DurationEffect to be set")
	}
	dur(p, o, k)
	if p.Hand["copper"] != 1 {
		t.Fatalf("expected Hireling turn 1 to draw 1, hand=%v", p.Hand)
	}
	dur(p, o, k)
	if p.Hand["copper"] != 2 {
		t.Fatalf("expected Hireling turn 2 to draw another 1, hand=%v", p.Hand)
	}
	if countID(p.DurationMat, "hireling") != 1 {
		t.Fatalf("expected Hireling to stay on DurationMat forever, mat=%v", p.DurationMat)
	}
}

// Amulet/Dungeon now-parts run on play and their next-turn parts run via
// DurationEffect from DurationMat (removing one copy), with no NextTurn*
// fields involved.
func TestAmuletDungeonViaDurationMat(t *testing.T) {
	p, o, k := newTestPlayers()

	// Amulet with an empty hand: choice heuristic takes +$1 both times.
	MustCard("amulet").PlayAction(p, o, k)
	if p.Coins != 1 {
		t.Fatalf("expected Amulet now-part +$1, coins=%d", p.Coins)
	}
	if countID(p.DurationMat, "amulet") != 1 || p.NextTurnCoins != 0 {
		t.Fatalf("expected Amulet on DurationMat and no NextTurnCoins, mat=%v nextCoins=%d", p.DurationMat, p.NextTurnCoins)
	}
	MustCard("amulet").DurationEffect(p, o, k)
	if p.Coins != 2 {
		t.Fatalf("expected Amulet next-turn +$1 via DurationEffect, coins=%d", p.Coins)
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected Amulet removed from DurationMat after DurationEffect, mat=%v", p.DurationMat)
	}

	// Dungeon: +1 Action, draw 2 discard 2 now and next turn.
	p.Deck = []string{"copper", "copper", "copper", "copper"}
	MustCard("dungeon").PlayAction(p, o, k)
	if p.Actions != 1 {
		t.Fatalf("expected Dungeon +1 Action, actions=%d", p.Actions)
	}
	if countID(p.DurationMat, "dungeon") != 1 || p.NextTurnCards != 0 {
		t.Fatalf("expected Dungeon on DurationMat and no NextTurnCards, mat=%v nextCards=%d", p.DurationMat, p.NextTurnCards)
	}
	// Reset the hand/deck, then resolve the next-turn part directly.
	p.Hand = map[string]int{"copper": 1}
	p.Cards["copper"] = 3
	p.Deck = []string{"silver", "gold", "estate", "province"}
	before := totalInHand(p)
	MustCard("dungeon").DurationEffect(p, o, k)
	if totalInHand(p) != before {
		t.Fatalf("expected Dungeon duration draw2/discard2 to keep hand size %d, hand=%v", before, p.Hand)
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected Dungeon removed from DurationMat after DurationEffect, mat=%v", p.DurationMat)
	}
}

// Bridge Troll: +1 Buy and -$1 cost now; at the next turn DurationEffect
// re-adds +1 Buy and CostReduction (Cleanup reset it) and removes itself.
func TestBridgeTrollDurationReapplies(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("bridge_troll").PlayAction(p, o, k)
	if p.Buys != 1 || p.CostReduction != 1 || countID(p.DurationMat, "bridge_troll") != 1 {
		t.Fatalf("bridge troll now-part wrong: buys=%d reduction=%d mat=%v", p.Buys, p.CostReduction, p.DurationMat)
	}
	if p.NextTurnBuys != 0 {
		t.Fatalf("expected no NextTurnBuys, got %d", p.NextTurnBuys)
	}
	p.CostReduction = 0 // simulate Cleanup resetting it at turn end
	MustCard("bridge_troll").DurationEffect(p, o, k)
	if p.Buys != 2 || p.CostReduction != 1 {
		t.Fatalf("expected DurationEffect +1 Buy and re-applied CostReduction, buys=%d reduction=%d", p.Buys, p.CostReduction)
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected Bridge Troll removed from DurationMat, mat=%v", p.DurationMat)
	}
}

// Coin of the Realm reserve call: "after_action" gives +2 Actions and
// removes the Coin from the Tavern mat; "turn_start" does nothing.
func TestCoinOfTheRealmReserveAfterAction(t *testing.T) {
	p, o, k := newTestPlayers()
	p.TavernMat = []string{"coin_of_the_realm"}
	p.Actions = 0

	MustCard("coin_of_the_realm").ReserveEffect(p, o, k, "turn_start")
	if p.Actions != 0 || len(p.TavernMat) != 1 {
		t.Fatalf("turn_start must not call Coin of the Realm: actions=%d mat=%v", p.Actions, p.TavernMat)
	}
	MustCard("coin_of_the_realm").ReserveEffect(p, o, k, "after_action")
	if p.Actions != 2 {
		t.Fatalf("expected +2 Actions from Coin reserve call, actions=%d", p.Actions)
	}
	if len(p.TavernMat) != 0 {
		t.Fatalf("expected Coin removed from TavernMat, mat=%v", p.TavernMat)
	}
}

// Ratcatcher reserve call at turn_start trashes a card from hand
// (TrashPriority picks Estate here) and leaves the Tavern mat.
func TestRatcatcherReserveTurnStartTrash(t *testing.T) {
	p, o, k := newTestPlayers()
	p.TavernMat = []string{"ratcatcher"}
	p.Hand = map[string]int{"estate": 1, "copper": 1}
	p.Cards["estate"] = 1
	p.Cards["copper"] = 1

	p.CallReserve("turn_start", o, k)
	if k.Trash["estate"] != 1 || p.Hand["estate"] != 0 || p.Hand["copper"] != 1 {
		t.Fatalf("expected Ratcatcher to trash the Estate, trash=%v hand=%v", k.Trash, p.Hand)
	}
	if len(p.TavernMat) != 0 {
		t.Fatalf("expected Ratcatcher removed from TavernMat, mat=%v", p.TavernMat)
	}
}

// Guide reserve call at turn_start discards the hand and draws 5.
func TestGuideReserveTurnStart(t *testing.T) {
	p, o, k := newTestPlayers()
	p.TavernMat = []string{"guide"}
	p.Hand = map[string]int{"copper": 1}
	p.Cards["copper"] = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper"}

	p.CallReserve("turn_start", o, k)
	if totalInHand(p) != 5 {
		t.Fatalf("expected Guide to discard and draw 5, hand=%v", p.Hand)
	}
	if len(p.TavernMat) != 0 {
		t.Fatalf("expected Guide removed from TavernMat, mat=%v", p.TavernMat)
	}
}

// Transmogrify reserve call at turn_start trashes a hand card and gains a
// card costing up to $1 more to hand.
func TestTransmogrifyReserveTurnStart(t *testing.T) {
	p, o, k := newTestPlayers()
	ensureAdventuresPile(k, "silver", 10)
	p.TavernMat = []string{"transmogrify"}
	p.Hand = map[string]int{"estate": 1}
	p.Cards["estate"] = 1

	p.CallReserve("turn_start", o, k)
	if k.Trash["estate"] != 1 || p.Hand["estate"] != 0 {
		t.Fatalf("expected Transmogrify to trash the Estate, trash=%v hand=%v", k.Trash, p.Hand)
	}
	if totalInHand(p) != 1 {
		t.Fatalf("expected Transmogrify to gain one card to hand, hand=%v", p.Hand)
	}
	for id := range p.Hand {
		if MustCard(id).Cost > 3 {
			t.Fatalf("expected gained card costing up to $1 more than Estate ($2), got %s", id)
		}
	}
	if len(p.TavernMat) != 0 {
		t.Fatalf("expected Transmogrify removed from TavernMat, mat=%v", p.TavernMat)
	}
}

// Royal Carriage reserve call at after_action replays the most recent
// Action in play (Smithy draws again) and leaves the Tavern mat.
func TestRoyalCarriageReserveReplaysAction(t *testing.T) {
	p, o, k := newTestPlayers()
	p.TavernMat = []string{"royal_carriage"}
	p.CardsInPlay = []string{"smithy"}
	p.Cards["smithy"] = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper"}

	p.CallReserve("after_action", o, k)
	if p.Hand["copper"] != 3 {
		t.Fatalf("expected Royal Carriage to replay Smithy (+3 Cards), hand=%v", p.Hand)
	}
	if len(p.TavernMat) != 0 {
		t.Fatalf("expected Royal Carriage removed from TavernMat, mat=%v", p.TavernMat)
	}
}

// Treasure Trove via PlayTreasureFull: +$2 and gain a Gold and a Copper.
func TestTreasureTroveGainsGoldAndCopper(t *testing.T) {
	p, o, k := newTestPlayers()
	card := MustCard("treasure_trove")
	if card.PlayTreasureFull == nil {
		t.Fatal("expected Treasure Trove to use PlayTreasureFull")
	}
	card.PlayTreasureFull(p, o, k, 1)
	if p.Coins != 2 {
		t.Fatalf("expected Treasure Trove worth $2, coins=%d", p.Coins)
	}
	if p.Cards["gold"] != 1 || p.Cards["copper"] != 1 {
		t.Fatalf("expected Treasure Trove to gain a Gold and a Copper, cards=%v", p.Cards)
	}
}

// Port on-gain: gaining a Port gains another Port (nested on-gain is
// hook-guarded, so exactly one extra copy lands).
func TestPortOnGainGainsPort(t *testing.T) {
	p, _, k := newTestPlayers()
	ensureAdventuresPile(k, "port", 10)
	if !p.Gain(k, "port", 1) {
		t.Fatal("expected Port gain to succeed")
	}
	if p.Cards["port"] != 2 {
		t.Fatalf("expected Port on-gain to gain another Port (2 total), cards=%v", p.Cards)
	}
}

// Champion persists on DurationMat (never removed), so attacks are
// blocked for its owner via AttackBlocked.
func TestChampionPersistenceBlocksAttacks(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("champion").PlayAction(p, o, k)
	if p.Actions != 1 || countID(p.DurationMat, "champion") != 1 {
		t.Fatalf("champion now-part wrong: actions=%d mat=%v", p.Actions, p.DurationMat)
	}
	if !AttackBlocked(p) {
		t.Fatal("expected Champion on DurationMat to block attacks")
	}
	MustCard("champion").DurationEffect(p, o, k)
	if countID(p.DurationMat, "champion") != 1 {
		t.Fatalf("expected Champion to stay on DurationMat after DurationEffect, mat=%v", p.DurationMat)
	}
	_ = o
}

// The 19 Adventures Events are registered as Event cards with wiki costs
// and get no supply piles; spot-check a couple of implementable effects
// (Ball gains, Borrow buys/coins).
func TestAdventuresEventsRegistered(t *testing.T) {
	wantCosts := map[string]int{
		"alms": 0, "ball": 5, "bonfire": 3, "borrow": 0, "expedition": 3,
		"ferry": 3, "inheritance": 7, "lost_arts": 6, "mission": 4,
		"pathfinding": 8, "pilgrimage": 4, "plan": 3, "quest": 0,
		"raid": 5, "save": 1, "scouting_party": 2, "seaway": 5,
		"training": 6, "travelling_fair": 2,
	}
	_, _, k := newTestPlayers()
	for id, cost := range wantCosts {
		if !IsCard(id) {
			t.Fatalf("expected event %q to be registered", id)
		}
		card := MustCard(id)
		if !card.HasType(CardTypeEvent) || card.Cost != cost || card.EventEffect == nil {
			t.Fatalf("event %q wrong: cost=%d types=%v effectNil=%v", id, card.Cost, card.Types, card.EventEffect == nil)
		}
		if k.Supply[id] != nil {
			t.Fatalf("expected no supply pile for event %q", id)
		}
	}

	// Ball: gain 2 cards up to $4 (test priorities pick Silver).
	p, o, k2 := newTestPlayers()
	MustCard("ball").EventEffect(p, o, k2)
	if p.Cards["silver"] != 2 {
		t.Fatalf("expected Ball to gain 2 Silvers via up-to-$4 picks, cards=%v", p.Cards)
	}

	// Borrow: +1 Buy and +$1 (token condition omitted, see card comment).
	p.Buys, p.Coins = 0, 0
	MustCard("borrow").EventEffect(p, o, k2)
	if p.Buys != 1 || p.Coins != 1 {
		t.Fatalf("expected Borrow +1 Buy +$1, buys=%d coins=%d", p.Buys, p.Coins)
	}
}

// Wine Merchant reserve (wiki-verified): only the "end_of_buy" trigger
// discards it from the Tavern mat, only with >=$2 unspent (the $2 is not
// spent and covers all copies), straight to Discard with Cards unchanged.
func TestWineMerchantEndOfBuyReserve(t *testing.T) {
	p, o, k := newTestPlayers()
	p.TavernMat = []string{"wine_merchant"}
	p.Cards["wine_merchant"] = 1
	p.Coins = 5

	// Wrong triggers do nothing.
	MustCard("wine_merchant").ReserveEffect(p, o, k, "turn_start")
	MustCard("wine_merchant").ReserveEffect(p, o, k, "after_action")
	if len(p.TavernMat) != 1 || len(p.Discard) != 0 {
		t.Fatalf("non-end_of_buy triggers must not discard Wine Merchant: mat=%v discard=%v", p.TavernMat, p.Discard)
	}
	// <$2 unspent: stays on the mat.
	p.Coins = 1
	p.CallReserve("end_of_buy", o, k)
	if len(p.TavernMat) != 1 || len(p.Discard) != 0 {
		t.Fatalf("expected Wine Merchant to stay on mat with $1 unspent: mat=%v discard=%v", p.TavernMat, p.Discard)
	}
	// >=$2 unspent: leaves the mat to Discard, coins unspent, Cards unchanged.
	p.Coins = 2
	p.CallReserve("end_of_buy", o, k)
	if len(p.TavernMat) != 0 || countID(p.Discard, "wine_merchant") != 1 {
		t.Fatalf("expected Wine Merchant discarded from mat at $2 unspent: mat=%v discard=%v", p.TavernMat, p.Discard)
	}
	if p.Coins != 2 || p.Cards["wine_merchant"] != 1 {
		t.Fatalf("expected coins unspent and Cards unchanged, coins=%d cards=%d", p.Coins, p.Cards["wine_merchant"])
	}
	// Multiple copies: $2 total discards all of them.
	p.TavernMat = []string{"wine_merchant", "wine_merchant"}
	p.Cards["wine_merchant"] = 2
	p.Discard = nil
	p.CallReserve("end_of_buy", o, k)
	if len(p.TavernMat) != 0 || countID(p.Discard, "wine_merchant") != 2 {
		t.Fatalf("expected both Wine Merchants discarded with $2 total: mat=%v discard=%v", p.TavernMat, p.Discard)
	}
	// Wave-3 wiring: PurchasePhase end fires CallReserve("end_of_buy")
	// even on the nil-priorities exit path.
	p.TavernMat = []string{"wine_merchant"}
	p.Discard = nil
	p.Priorities = nil
	p.Coins = 3
	p.PurchasePhase(o, k)
	if len(p.TavernMat) != 0 || countID(p.Discard, "wine_merchant") != 1 {
		t.Fatalf("expected PurchasePhase end_of_buy to discard Wine Merchant: mat=%v discard=%v", p.TavernMat, p.Discard)
	}
	// Printed on-play bonus is unaffected (+1 Buy, +$4, onto the mat).
	p.Buys, p.Coins = 0, 0
	p.TavernMat = nil
	MustCard("wine_merchant").PlayAction(p, o, k)
	if p.Buys != 1 || p.Coins != 4 || !adventuresOnTavernMat(p, "wine_merchant") {
		t.Fatalf("expected Wine Merchant +1 Buy/+$4 onto mat, buys=%d coins=%d mat=%v", p.Buys, p.Coins, p.TavernMat)
	}
}

// Duplicate reserve call via WatchGainEffect (wiki-verified consumption:
// Duplicate LEAVES the Tavern mat when called -- "discarded during the
// Clean-up of the turn you call it"). Self-gains of <=$6 (no Potion/Debt)
// gain a copy and consume one mat copy; >$6 gains and opponent gains do
// not call it.
func TestDuplicateWatchGain(t *testing.T) {
	p, o, k := newTestPlayers()
	ensureAdventuresPile(k, "silver", 10)
	p.TavernMat = []string{"duplicate"}
	p.Cards["duplicate"] = 1

	if !p.Gain(k, "silver", 1) {
		t.Fatal("expected Silver gain to succeed")
	}
	if p.Cards["silver"] != 2 {
		t.Fatalf("expected Duplicate to gain a copy of the Silver (2 total), cards=%v", p.Cards)
	}
	if len(p.TavernMat) != 0 {
		t.Fatalf("expected Duplicate consumed from TavernMat on call, mat=%v", p.TavernMat)
	}

	// Province costs $8 > $6: no call, Duplicate stays on the mat.
	p.TavernMat = []string{"duplicate"}
	if !p.Gain(k, "province", 1) {
		t.Fatal("expected Province gain to succeed")
	}
	if p.Cards["province"] != 1 || len(p.TavernMat) != 1 {
		t.Fatalf("expected no Duplicate call on >$6 gain: province=%d mat=%v", p.Cards["province"], p.TavernMat)
	}

	// Opponent buying does not call the owner's Duplicate ("when YOU gain").
	o.Priorities = &PlayerPriorities{Name: "o", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}
	o.Coins = 3
	o.Buys = 1
	o.PurchasePhase(p, k)
	if o.Cards["silver"] != 1 || p.Cards["silver"] != 2 || len(p.TavernMat) != 1 {
		t.Fatalf("expected opponent buy not to call Duplicate: oppSilver=%d silver=%d mat=%v", o.Cards["silver"], p.Cards["silver"], p.TavernMat)
	}
}

// Messenger PlayAction part (+1 Buy, +$2, deck into discard) plus the
// WatchGainEffect in-play-watcher heuristic: with BoughtThisTurn ending
// in the gained card, the owner gains a <=$4 copy (Silver via test
// priorities); with BoughtThisTurn empty it does not fire. The watch
// path has no opponent reference, so the opponent gains nothing here
// (see the OnGain/PurchasePhase test for the opponent copy).
func TestMessengerPlayActionAndWatchGainHeuristic(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper"}
	MustCard("messenger").PlayAction(p, o, k)
	if p.Buys != 1 || p.Coins != 2 || len(p.Deck) != 0 || countID(p.Discard, "copper") != 1 {
		t.Fatalf("expected Messenger +1 Buy/+$2 and deck into discard: buys=%d coins=%d deck=%v discard=%v", p.Buys, p.Coins, p.Deck, p.Discard)
	}

	// Negative: no BoughtThisTurn entry yet -> watcher does not fire.
	p.CardsInPlay = []string{"messenger"}
	if !p.Gain(k, "silver", 1) {
		t.Fatal("expected Silver gain to succeed")
	}
	if p.Cards["silver"] != 1 {
		t.Fatalf("expected no Messenger watch resolution with empty BoughtThisTurn, silver=%d", p.Cards["silver"])
	}

	// Positive: BoughtThisTurn ends with the gained card (prescribed
	// heuristic) -> owner gains a <=$4 copy (Silver), opponent none.
	p.BoughtThisTurn = []string{"silver"}
	if !p.Gain(k, "silver", 1) {
		t.Fatal("expected Silver gain to succeed")
	}
	if p.Cards["silver"] != 3 {
		t.Fatalf("expected Messenger watch to gain a <=$4 copy (3 Silvers total), cards=%v", p.Cards)
	}
	if o.Cards["silver"] != 0 {
		t.Fatalf("expected no opponent copy on the watch path (no opponent reference), oppCards=%v", o.Cards)
	}
}

// Messenger OnGain path (wiki-faithful trigger: gaining a Messenger as
// the first buy): PurchasePhase buying a Messenger first resolves a
// <=$4 gain for the buyer and a copy for the opponent. The buy
// priorities pick Messenger itself (cost $4, first priority), and
// hookDepth suppresses any recursion from those gains.
func TestMessengerOnGainFirstBuyPurchasePhase(t *testing.T) {
	p, o, k := newTestPlayers()
	ensureAdventuresPile(k, "messenger", 10)
	p.Priorities = &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{
		{CardID: "messenger", Condition: always()},
		{CardID: "silver", Condition: always()},
	}}
	p.Coins = 4
	p.Buys = 1
	p.PurchasePhase(o, k)
	if p.Cards["messenger"] != 2 {
		t.Fatalf("expected bought Messenger plus resolved <=$4 Messenger copy (2), cards=%v", p.Cards)
	}
	if o.Cards["messenger"] != 1 {
		t.Fatalf("expected opponent to gain a copy of the resolved card, oppCards=%v", o.Cards)
	}
	if len(p.BoughtThisTurn) != 1 || p.BoughtThisTurn[0] != "messenger" {
		t.Fatalf("expected exactly the Messenger buy recorded, bought=%v", p.BoughtThisTurn)
	}
}

// Gear via the real SetAside zone: PlayAction draws 2 and sets aside 2
// hand cards (discard-choice heuristic: Estate, then Copper here);
// DurationEffect returns exactly those cards (no draw stand-in) and
// removes the DurationMat entry.
func TestGearSetAsideRoundtrip(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"copper": 2, "estate": 1}
	p.Cards["copper"] = 2
	p.Cards["estate"] = 1
	p.Cards["gear"] = 1
	p.Deck = []string{"silver", "gold", "copper", "copper"}

	MustCard("gear").PlayAction(p, o, k)
	if len(p.Deck) != 2 {
		t.Fatalf("expected Gear to draw 2, deck=%v", p.Deck)
	}
	if len(p.SetAside) != 2 || countID(p.SetAside, "estate") != 1 || countID(p.SetAside, "copper") != 1 {
		t.Fatalf("expected Estate and Copper set aside, setAside=%v hand=%v", p.SetAside, p.Hand)
	}
	if totalInHand(p) != 3 || p.Hand["estate"] != 0 || p.Hand["copper"] != 1 || p.Hand["silver"] != 1 || p.Hand["gold"] != 1 {
		t.Fatalf("expected hand Copper/Silver/Gold after set-aside, hand=%v", p.Hand)
	}
	if countID(p.DurationMat, "gear") != 1 {
		t.Fatalf("expected Gear on DurationMat, mat=%v", p.DurationMat)
	}

	MustCard("gear").DurationEffect(p, o, k)
	if len(p.SetAside) != 0 {
		t.Fatalf("expected SetAside emptied by DurationEffect, setAside=%v", p.SetAside)
	}
	if p.Hand["estate"] != 1 || p.Hand["copper"] != 2 || totalInHand(p) != 5 {
		t.Fatalf("expected set-aside cards returned to hand, hand=%v", p.Hand)
	}
	if len(p.Deck) != 2 {
		t.Fatalf("expected no stand-in draw in DurationEffect, deck=%v", p.Deck)
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected Gear removed from DurationMat, mat=%v", p.DurationMat)
	}
	if p.Cards["estate"] != 1 || p.Cards["copper"] != 2 {
		t.Fatalf("expected ownership unchanged by set-aside roundtrip, cards=%v", p.Cards)
	}
}

// Swamp Hag via WatchBuyEffect: opponent's DurationMat Swamp Hag makes
// the buyer gain a Curse per buy; AttackBlocked (Moat in hand) prevents it.
func TestSwampHagWatchBuyCurse(t *testing.T) {
	p, o, k := newTestPlayers()
	o.DurationMat = []string{"swamp_hag"}
	o.Cards["swamp_hag"] = 1
	p.Priorities = &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}
	p.Coins = 3
	p.Buys = 1
	p.PurchasePhase(o, k)
	if p.Cards["silver"] != 1 || p.Cards["curse"] != 1 {
		t.Fatalf("expected buyer to gain Silver and Swamp Hag Curse, cards=%v", p.Cards)
	}
	if o.Cards["curse"] != 0 {
		t.Fatalf("expected Swamp Hag owner to gain no Curse, oppCards=%v", o.Cards)
	}

	// Moat in hand blocks the attack part.
	p2, o2, k2 := newTestPlayers()
	o2.DurationMat = []string{"swamp_hag"}
	p2.Hand["moat"] = 1
	p2.Priorities = &PlayerPriorities{Name: "p2", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}
	p2.Coins = 3
	p2.Buys = 1
	p2.PurchasePhase(o2, k2)
	if p2.Cards["silver"] != 1 || p2.Cards["curse"] != 0 {
		t.Fatalf("expected Moat to block Swamp Hag Curse, cards=%v", p2.Cards)
	}
}

// Haunted Woods via WatchBuyEffect: opponent's DurationMat Haunted
// Woods makes the buyer put their whole hand onto their deck
// (map-sorted order on top), clearing the hand.
func TestHauntedWoodsWatchBuyTopdecksHand(t *testing.T) {
	p, o, k := newTestPlayers()
	o.DurationMat = []string{"haunted_woods"}
	o.Cards["haunted_woods"] = 1
	p.Priorities = &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}
	p.Coins = 3
	p.Buys = 1
	p.Hand = map[string]int{"copper": 2, "estate": 1}
	p.Cards["copper"] = 2
	p.Cards["estate"] = 1
	p.Deck = []string{"gold"}
	p.PurchasePhase(o, k)
	if p.Cards["silver"] != 1 {
		t.Fatalf("expected Silver buy to land, cards=%v", p.Cards)
	}
	if totalInHand(p) != 0 {
		t.Fatalf("expected buyer hand put onto deck, hand=%v", p.Hand)
	}
	wantDeck := []string{"copper", "copper", "estate", "gold"}
	if len(p.Deck) != len(wantDeck) {
		t.Fatalf("expected deck %v, got %v", wantDeck, p.Deck)
	}
	for i, id := range wantDeck {
		if p.Deck[i] != id {
			t.Fatalf("expected deck %v, got %v", wantDeck, p.Deck)
		}
	}
	if p.Cards["copper"] != 2 || p.Cards["estate"] != 1 {
		t.Fatalf("expected ownership unchanged by topdecking hand, cards=%v", p.Cards)
	}
}

// Mission EventEffect queues an extra no-buy turn (Wave-3 contract):
// ExtraTurns++ and PendingNoBuy=true ("not a 3rd in a row" guard keeps a
// second queue from stacking); consumeExtraTurn moves the no-buy into
// NoBuyThisTurn, and PurchasePhase then buys nothing.
func TestMissionExtraTurnNoBuy(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("mission").EventEffect(p, o, k)
	if p.ExtraTurns != 1 || !p.PendingNoBuy {
		t.Fatalf("expected Mission to queue extra turn + pending no-buy: extra=%d pending=%v", p.ExtraTurns, p.PendingNoBuy)
	}
	// Second Mission while an extra turn is queued fails (wiki).
	MustCard("mission").EventEffect(p, o, k)
	if p.ExtraTurns != 1 {
		t.Fatalf("expected second Mission in a row to fail, extra=%d", p.ExtraTurns)
	}
	if !consumeExtraTurn(p) {
		t.Fatal("expected consumeExtraTurn to take the queued extra turn")
	}
	if p.ExtraTurns != 0 || !p.NoBuyThisTurn || p.PendingNoBuy {
		t.Fatalf("expected no-buy moved to extra turn: extra=%d nobuy=%v pending=%v", p.ExtraTurns, p.NoBuyThisTurn, p.PendingNoBuy)
	}
	p.Priorities = &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}
	p.Coins = 10
	p.Buys = 1
	p.PurchasePhase(o, k)
	if p.Cards["silver"] != 0 {
		t.Fatalf("expected Mission extra turn (NoBuyThisTurn) to block the buy, cards=%v", p.Cards)
	}
}

// Wave-5 choice policy (Adventures): a MayDo deny on a Reserve call
// means the card is NOT called -- its effect does not run and it stays
// on the Tavern mat for a later call. The default (no MayPriority
// entry) is allow, covered by the pre-existing Reserve tests above.

// Ratcatcher deny: no trash, stays on the mat; a later allow calls it.
func TestRatcatcherReserveDenyLeavesOnMat(t *testing.T) {
	p, o, k := newTestPlayers()
	p.TavernMat = []string{"ratcatcher"}
	p.Hand = map[string]int{"estate": 1, "copper": 1}
	p.Cards["estate"] = 1
	p.Cards["copper"] = 1
	p.Priorities.MayPriority = []CardCondition{{CardID: "ratcatcher", Condition: neverCond()}}

	p.CallReserve("turn_start", o, k)
	if p.Hand["estate"] != 1 || p.Hand["copper"] != 1 || k.Trash["estate"] != 0 {
		t.Fatalf("denied Ratcatcher must trash nothing: hand=%v trash=%v", p.Hand, k.Trash)
	}
	if len(p.TavernMat) != 1 {
		t.Fatalf("denied Ratcatcher must stay on TavernMat, mat=%v", p.TavernMat)
	}

	// Later call allowed: priority-driven trash runs and consumes the copy.
	p.Priorities.MayPriority = []CardCondition{{CardID: "ratcatcher", Condition: always()}}
	p.CallReserve("turn_start", o, k)
	if k.Trash["estate"] != 1 || len(p.TavernMat) != 0 {
		t.Fatalf("allowed Ratcatcher must trash and leave mat: trash=%v mat=%v", k.Trash, p.TavernMat)
	}
}

// Guide deny: hand is not discarded/redrawn, Guide stays on the mat.
func TestGuideReserveDenyLeavesOnMat(t *testing.T) {
	p, o, k := newTestPlayers()
	p.TavernMat = []string{"guide"}
	p.Hand = map[string]int{"copper": 1}
	p.Cards["copper"] = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper"}
	p.Priorities.MayPriority = []CardCondition{{CardID: "guide", Condition: neverCond()}}

	p.CallReserve("turn_start", o, k)
	if totalInHand(p) != 1 || p.Hand["copper"] != 1 || len(p.Deck) != 6 {
		t.Fatalf("denied Guide must not discard/draw: hand=%v deck=%v", p.Hand, p.Deck)
	}
	if len(p.TavernMat) != 1 {
		t.Fatalf("denied Guide must stay on TavernMat, mat=%v", p.TavernMat)
	}
}

// Coin of the Realm deny: no +2 Actions, stays on the mat.
func TestCoinOfTheRealmReserveDenyLeavesOnMat(t *testing.T) {
	p, o, k := newTestPlayers()
	p.TavernMat = []string{"coin_of_the_realm"}
	p.Actions = 0
	p.Priorities.MayPriority = []CardCondition{{CardID: "coin_of_the_realm", Condition: neverCond()}}

	MustCard("coin_of_the_realm").ReserveEffect(p, o, k, "after_action")
	if p.Actions != 0 {
		t.Fatalf("denied Coin of the Realm must grant no Actions, got %d", p.Actions)
	}
	if len(p.TavernMat) != 1 {
		t.Fatalf("denied Coin of the Realm must stay on TavernMat, mat=%v", p.TavernMat)
	}
}

// Transmogrify deny: no trash/gain, stays on the mat.
func TestTransmogrifyReserveDenyLeavesOnMat(t *testing.T) {
	p, o, k := newTestPlayers()
	ensureAdventuresPile(k, "silver", 10)
	p.TavernMat = []string{"transmogrify"}
	p.Hand = map[string]int{"estate": 1}
	p.Cards["estate"] = 1
	p.Priorities.MayPriority = []CardCondition{{CardID: "transmogrify", Condition: neverCond()}}

	p.CallReserve("turn_start", o, k)
	if p.Hand["estate"] != 1 || k.Trash["estate"] != 0 || totalInHand(p) != 1 {
		t.Fatalf("denied Transmogrify must trash/gain nothing: hand=%v trash=%v", p.Hand, k.Trash)
	}
	if len(p.TavernMat) != 1 {
		t.Fatalf("denied Transmogrify must stay on TavernMat, mat=%v", p.TavernMat)
	}
}

// Royal Carriage deny: no replay, stays on the mat.
func TestRoyalCarriageReserveDenyLeavesOnMat(t *testing.T) {
	p, o, k := newTestPlayers()
	p.TavernMat = []string{"royal_carriage"}
	p.CardsInPlay = []string{"smithy"}
	p.Cards["smithy"] = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper"}
	p.Priorities.MayPriority = []CardCondition{{CardID: "royal_carriage", Condition: neverCond()}}

	p.CallReserve("after_action", o, k)
	if totalInHand(p) != 0 {
		t.Fatalf("denied Royal Carriage must not replay Smithy, hand=%v", p.Hand)
	}
	if len(p.TavernMat) != 1 {
		t.Fatalf("denied Royal Carriage must stay on TavernMat, mat=%v", p.TavernMat)
	}
}

// Duplicate deny: no copy gained, stays on the mat for a later gain;
// once allowed, the next gain copies and consumes it.
func TestDuplicateWatchGainDenyLeavesOnMat(t *testing.T) {
	p, _, k := newTestPlayers()
	ensureAdventuresPile(k, "silver", 10)
	p.TavernMat = []string{"duplicate"}
	p.Cards["duplicate"] = 1
	p.Priorities.MayPriority = []CardCondition{{CardID: "duplicate", Condition: neverCond()}}

	if !p.Gain(k, "silver", 1) {
		t.Fatal("expected Silver gain to succeed")
	}
	if p.Cards["silver"] != 1 {
		t.Fatalf("denied Duplicate must gain no copy, silver=%d", p.Cards["silver"])
	}
	if len(p.TavernMat) != 1 {
		t.Fatalf("denied Duplicate must stay on TavernMat, mat=%v", p.TavernMat)
	}

	p.Priorities.MayPriority = []CardCondition{{CardID: "duplicate", Condition: always()}}
	if !p.Gain(k, "silver", 1) {
		t.Fatal("expected second Silver gain to succeed")
	}
	if p.Cards["silver"] != 3 {
		t.Fatalf("allowed Duplicate must gain a copy of the second Silver (3 total), cards=%v", p.Cards)
	}
	if len(p.TavernMat) != 0 {
		t.Fatalf("allowed Duplicate must leave TavernMat, mat=%v", p.TavernMat)
	}
}

// Wine Merchant deny at end_of_buy: not discarded, stays on the mat
// even with >=$2 unspent; once allowed it discards as before.
func TestWineMerchantEndOfBuyDenyLeavesOnMat(t *testing.T) {
	p, o, k := newTestPlayers()
	p.TavernMat = []string{"wine_merchant"}
	p.Cards["wine_merchant"] = 1
	p.Coins = 5
	p.Priorities.MayPriority = []CardCondition{{CardID: "wine_merchant", Condition: neverCond()}}

	p.CallReserve("end_of_buy", o, k)
	if len(p.TavernMat) != 1 || len(p.Discard) != 0 || p.Coins != 5 {
		t.Fatalf("denied Wine Merchant must stay on mat un-discarded: mat=%v discard=%v coins=%d", p.TavernMat, p.Discard, p.Coins)
	}

	p.Priorities.MayPriority = []CardCondition{{CardID: "wine_merchant", Condition: always()}}
	p.CallReserve("end_of_buy", o, k)
	if len(p.TavernMat) != 0 || countID(p.Discard, "wine_merchant") != 1 {
		t.Fatalf("allowed Wine Merchant must discard from mat: mat=%v discard=%v", p.TavernMat, p.Discard)
	}
}

// Amulet mode "silver": gains a Silver instead of the default
// trash/+1, on both the now-branch and the DurationEffect next-turn
// branch (same "amulet" key). Default still trashes a Curse/Estate.
func TestAmuletModeSilverOverride(t *testing.T) {
	p, o, k := newTestPlayers()
	ensureAdventuresPile(k, "silver", 10)
	p.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "amulet", Condition: always()}, Mode: "silver"},
	}
	p.Hand = map[string]int{"estate": 1}
	p.Cards["estate"] = 1

	MustCard("amulet").PlayAction(p, o, k)
	if p.Cards["silver"] != 1 || p.Coins != 0 {
		t.Fatalf("amulet silver mode (now) must gain a Silver and no coins: cards=%v coins=%d", p.Cards, p.Coins)
	}
	if p.Hand["estate"] != 1 || k.Trash["estate"] != 0 {
		t.Fatalf("amulet silver mode must not trash the Estate: hand=%v trash=%v", p.Hand, k.Trash)
	}
	if countID(p.DurationMat, "amulet") != 1 {
		t.Fatalf("expected Amulet on DurationMat after play, mat=%v", p.DurationMat)
	}
	MustCard("amulet").DurationEffect(p, o, k)
	if p.Cards["silver"] != 2 || p.Coins != 0 {
		t.Fatalf("amulet silver mode (next turn) must gain another Silver: cards=%v coins=%d", p.Cards, p.Coins)
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected Amulet removed from DurationMat, mat=%v", p.DurationMat)
	}

	// Default (no ModePriority): Estate pick is trashed, no coins.
	p2, o2, k2 := newTestPlayers()
	p2.Hand = map[string]int{"estate": 1}
	p2.Cards["estate"] = 1
	MustCard("amulet").PlayAction(p2, o2, k2)
	if k2.Trash["estate"] != 1 || p2.Hand["estate"] != 0 || p2.Coins != 0 {
		t.Fatalf("default amulet must trash the Estate: trash=%v hand=%v coins=%d", k2.Trash, p2.Hand, p2.Coins)
	}
}

// Miser modes "mat"/"coins": defaults reproduce the legacy heuristic
// (mat while a Copper is held, else coins per mat Copper); a Mode
// override to "coins" takes the coins despite a Copper in hand.
func TestMiserModeChoicePolicy(t *testing.T) {
	// Default mat branch.
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"copper": 1}
	p.Cards["copper"] = 1
	p.TavernMat = []string{"copper", "copper"}
	MustCard("miser").PlayAction(p, o, k)
	if p.Hand["copper"] != 0 || countID(p.TavernMat, "copper") != 3 || p.Coins != 0 {
		t.Fatalf("default miser must move Copper to mat: hand=%v mat=%v coins=%d", p.Hand, p.TavernMat, p.Coins)
	}

	// Default coins branch (no Copper in hand).
	p2, o2, k2 := newTestPlayers()
	p2.TavernMat = []string{"copper", "copper"}
	MustCard("miser").PlayAction(p2, o2, k2)
	if p2.Coins != 2 || countID(p2.TavernMat, "copper") != 2 {
		t.Fatalf("default miser must pay $1 per mat Copper: coins=%d mat=%v", p2.Coins, p2.TavernMat)
	}

	// Override to coins despite holding a Copper.
	p3, o3, k3 := newTestPlayers()
	p3.Hand = map[string]int{"copper": 1}
	p3.Cards["copper"] = 1
	p3.TavernMat = []string{"copper", "copper"}
	p3.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "miser", Condition: always()}, Mode: "coins"},
	}
	MustCard("miser").PlayAction(p3, o3, k3)
	if p3.Hand["copper"] != 1 || countID(p3.TavernMat, "copper") != 2 || p3.Coins != 2 {
		t.Fatalf("miser coins override must keep Copper and pay per mat Copper: hand=%v mat=%v coins=%d", p3.Hand, p3.TavernMat, p3.Coins)
	}

	// Override to mat with no Copper in hand falls back to coins.
	p4, o4, k4 := newTestPlayers()
	p4.TavernMat = []string{"copper", "copper"}
	p4.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "miser", Condition: always()}, Mode: "mat"},
	}
	MustCard("miser").PlayAction(p4, o4, k4)
	if p4.Coins != 2 || countID(p4.TavernMat, "copper") != 2 {
		t.Fatalf("miser mat override with no Copper must fall back to coins: coins=%d mat=%v", p4.Coins, p4.TavernMat)
	}
}

// Caravan Guard reaction (Wave-6 WatchPlayEffect): when the opponent
// plays an Attack, the watcher holding a Caravan Guard in hand plays
// it free-from-hand (+1 Card/+1 Action now, onto DurationMat), and its
// DurationEffect still pays +$1 at the watcher's next-turn start.
func TestCaravanGuardReactionOnOpponentAttack(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"caravan_guard": 1}
	p.Cards["caravan_guard"] = 1
	p.Deck = []string{"copper", "copper", "copper"}
	p.Actions = 0
	// Swamp Hag is an Action-Attack in this file with no draw/attack
	// side effects on play (it only sets up its DurationMat entry on
	// the actor), so any card the watcher draws is the reaction's.
	o.Hand = map[string]int{"swamp_hag": 1}
	o.Cards["swamp_hag"] = 1
	o.Actions = 1
	o.Deck = []string{"copper", "copper"}

	if !o.PlayActionFromHand("swamp_hag", p, k) {
		t.Fatal("expected opponent Swamp Hag (Attack) play to succeed")
	}
	// Reaction consumed the hand copy into play and ran PlayAction:
	// +1 Card drawn, +1 Action granted (documented off-turn
	// deviation: it persists into the watcher's next turn), and the
	// DurationMat append for the next-turn +$1.
	if p.Hand["caravan_guard"] != 0 || countID(p.CardsInPlay, "caravan_guard") != 1 {
		t.Fatalf("expected Caravan Guard played from hand into play: hand=%v inPlay=%v", p.Hand, p.CardsInPlay)
	}
	if p.Hand["copper"] != 1 || p.Actions != 1 {
		t.Fatalf("expected reaction +1 Card/+1 Action: hand=%v actions=%d", p.Hand, p.Actions)
	}
	if countID(p.DurationMat, "caravan_guard") != 1 {
		t.Fatalf("expected Caravan Guard on DurationMat after reaction, mat=%v", p.DurationMat)
	}

	// Next-turn part still pays: +$1 and the mat entry is removed.
	p.Coins = 0
	MustCard("caravan_guard").DurationEffect(p, o, k)
	if p.Coins != 1 || len(p.DurationMat) != 0 {
		t.Fatalf("expected DurationEffect +$1 and mat entry removed: coins=%d mat=%v", p.Coins, p.DurationMat)
	}
}

// No reaction on a non-Attack play: opponent Smithy leaves the
// Caravan Guard in hand untouched.
func TestCaravanGuardNoReactionOnNonAttack(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"caravan_guard": 1}
	p.Cards["caravan_guard"] = 1
	p.Deck = []string{"copper", "copper", "copper"}
	p.Actions = 0
	o.Hand = map[string]int{"smithy": 1}
	o.Cards["smithy"] = 1
	o.Actions = 1
	o.Deck = []string{"copper", "copper", "copper"}

	if !o.PlayActionFromHand("smithy", p, k) {
		t.Fatal("expected opponent Smithy play to succeed")
	}
	if p.Hand["caravan_guard"] != 1 || p.Hand["copper"] != 0 || p.Actions != 0 {
		t.Fatalf("Caravan Guard must not react to non-Attack: hand=%v actions=%d", p.Hand, p.Actions)
	}
	if len(p.DurationMat) != 0 || countID(p.CardsInPlay, "caravan_guard") != 0 {
		t.Fatalf("Caravan Guard must stay out of play/mat: mat=%v inPlay=%v", p.DurationMat, p.CardsInPlay)
	}
}

// No reaction to own plays: the watcher playing an Attack themself
// does not trigger their own Caravan Guard.
func TestCaravanGuardNoReactionOnOwnAttack(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"caravan_guard": 1, "giant": 1}
	p.Cards["caravan_guard"] = 1
	p.Cards["giant"] = 1
	p.Deck = []string{"copper", "copper", "copper"}
	p.Actions = 1
	p.JourneyFaceUp = true // Giant flips face-down: +$1, no draw/attack

	if !p.PlayActionFromHand("giant", o, k) {
		t.Fatal("expected own Giant (Attack) play to succeed")
	}
	// Giant drew nothing and consumed the Action; a reaction would
	// have drawn a Copper and granted +1 Action back.
	if p.Hand["caravan_guard"] != 1 || p.Hand["copper"] != 0 || p.Actions != 0 {
		t.Fatalf("Caravan Guard must not react to own play: hand=%v actions=%d", p.Hand, p.Actions)
	}
	if len(p.DurationMat) != 0 || countID(p.CardsInPlay, "caravan_guard") != 0 {
		t.Fatalf("Caravan Guard must stay out of play/mat: mat=%v inPlay=%v", p.DurationMat, p.CardsInPlay)
	}
}

// MayDo deny: the reaction is not taken and the Caravan Guard stays
// in hand (no draw, no Actions, nothing in play or on the mat).
func TestCaravanGuardReactionMayDoDenyLeavesInHand(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"caravan_guard": 1}
	p.Cards["caravan_guard"] = 1
	p.Deck = []string{"copper", "copper", "copper"}
	p.Actions = 0
	p.Priorities.MayPriority = []CardCondition{{CardID: "caravan_guard", Condition: neverCond()}}
	o.Hand = map[string]int{"swamp_hag": 1}
	o.Cards["swamp_hag"] = 1
	o.Actions = 1
	o.Deck = []string{"copper", "copper"}

	if !o.PlayActionFromHand("swamp_hag", p, k) {
		t.Fatal("expected opponent Swamp Hag (Attack) play to succeed")
	}
	if p.Hand["caravan_guard"] != 1 || p.Hand["copper"] != 0 || p.Actions != 0 {
		t.Fatalf("denied Caravan Guard must stay in hand undrawn: hand=%v actions=%d", p.Hand, p.Actions)
	}
	if len(p.DurationMat) != 0 || countID(p.CardsInPlay, "caravan_guard") != 0 {
		t.Fatalf("denied Caravan Guard must stay out of play/mat: mat=%v inPlay=%v", p.DurationMat, p.CardsInPlay)
	}
}

// HasCoinInText pins the module-verified list (13): the Adventures
// Action cards whose wiki module text.en contains a +$ amount
// (|+[N]| or |+|[N], including "per X" scaling, conditional, choice
// and next-turn Duration amounts — caravan_guard/swamp_hag pay their
// +$ at next-turn start, and teacher's match is the "+$1 token" name
// in its call text). Bare [N] cost references (raze, duplicate,
// storyteller), -[N] amounts (bridge_troll) and every other Action
// card are false; Treasures/Events are not flagged.
func TestAdventuresHasCoinInTextList(t *testing.T) {
	actionIDs := []string{
		"page", "peasant", "ratcatcher", "raze", "amulet",
		"caravan_guard", "dungeon", "gear", "guide", "duplicate",
		"magpie", "messenger", "miser", "port", "ranger",
		"transmogrify", "artificer", "bridge_troll", "distant_lands",
		"giant", "haunted_woods", "lost_city", "royal_carriage",
		"storyteller", "swamp_hag", "wine_merchant", "hireling",
		"treasure_hunter", "warrior", "hero", "champion", "soldier",
		"fugitive", "disciple", "teacher",
	}
	wantTrue := map[string]bool{}
	for _, id := range []string{
		"peasant", "amulet", "caravan_guard", "messenger", "miser",
		"artificer", "giant", "swamp_hag", "wine_merchant",
		"treasure_hunter", "hero", "soldier", "teacher",
	} {
		wantTrue[id] = true
	}
	if len(actionIDs) != 35 {
		t.Fatalf("test fixture: %d action IDs, want 35", len(actionIDs))
	}
	if len(wantTrue) != 13 {
		t.Fatalf("test fixture: wantTrue has %d entries, want 13", len(wantTrue))
	}
	count := 0
	for _, id := range actionIDs {
		got := MustCard(id).HasCoinInText
		if got != wantTrue[id] {
			t.Fatalf("HasCoinInText(%q)=%v, want %v (module text.en coin check)", id, got, wantTrue[id])
		}
		if got {
			count++
		}
	}
	if count != 13 {
		t.Fatalf("HasCoinInText count=%d, want 13", count)
	}
	// Scope is Action cards only: Treasures and Events stay unflagged.
	for _, id := range []string{"coin_of_the_realm", "relic", "treasure_trove", "borrow"} {
		if MustCard(id).HasCoinInText {
			t.Fatalf("HasCoinInText(%q)=true, want false (non-Action scope)", id)
		}
	}
}
