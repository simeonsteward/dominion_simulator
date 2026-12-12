package core

import (
	"slices"
	"testing"
)

func TestRisingsunPropheciesEventsAndOmenTypes(t *testing.T) {
	// All 15 Prophecies: Prophecy type, SunCost 5 (wiki 2-player setup
	// count), and a registered ProphecyEffect.
	prophecies := []string{
		"approaching_army", "biding_time", "bureaucracy", "divine_wind",
		"enlightenment", "flourishing_trade", "good_harvest", "great_leader",
		"growth", "harsh_winter", "kind_emperor", "panic", "progress",
		"rapid_expansion", "sickness",
	}
	for _, id := range prophecies {
		if !IsCard(id) {
			t.Fatalf("prophecy %s not registered", id)
		}
		card := MustCard(id)
		if !card.HasType(CardTypeProphecy) {
			t.Fatalf("%s missing Prophecy type, types=%v", id, card.Types)
		}
		if card.SunCost != 5 {
			t.Fatalf("%s SunCost=%d, want 5", id, card.SunCost)
		}
		if card.ProphecyEffect == nil {
			t.Fatalf("%s ProphecyEffect is nil", id)
		}
	}
	// All 10 Events: Event type, wiki costs, registered EventEffect.
	events := map[string]int{
		"amass": 2, "asceticism": 2, "continue": 0, "credit": 2,
		"foresight": 2, "gather": 7, "kintsugi": 3, "practice": 3,
		"receive_tribute": 5, "sea_trade": 4,
	}
	for id, cost := range events {
		if !IsCard(id) {
			t.Fatalf("event %s not registered", id)
		}
		card := MustCard(id)
		if !card.HasType(CardTypeEvent) {
			t.Fatalf("%s missing Event type, types=%v", id, card.Types)
		}
		if card.Cost != cost {
			t.Fatalf("%s Cost=%d, want %d", id, card.Cost, cost)
		}
		if card.EventEffect == nil {
			t.Fatalf("%s EventEffect is nil", id)
		}
	}
	if got := MustCard("continue").DebtCost; got != 8 {
		t.Fatalf("continue DebtCost=%d, want 8 (wiki $8 Debt)", got)
	}
	// Omen type on the six wiki Omen cards; Command on Daimyo.
	for _, id := range []string{"kitsune", "mountain_shrine", "poet", "river_shrine", "rustic_village", "tea_house"} {
		if !MustCard(id).HasType(CardTypeOmen) {
			t.Fatalf("%s missing Omen type", id)
		}
	}
	if !MustCard("daimyo").HasType(CardTypeCommand) {
		t.Fatal("daimyo missing Command type")
	}
}

func TestRisingsunSunGrantActivatesKindEmperorOnce(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("kind_emperor") // SunCost 5
	p.SunTokens = 3
	p.Deck = []string{"copper", "copper", "copper", "copper"}

	// Below threshold: 3 + 1 = 4 < 5, no activation, no gain.
	MustCard("tea_house").PlayAction(p, o, k)
	if p.SunTokens != 4 {
		t.Fatalf("SunTokens=%d, want 4", p.SunTokens)
	}
	if len(k.ActivatedProphecies) != 0 {
		t.Fatalf("ActivatedProphecies=%v, want empty below threshold", k.ActivatedProphecies)
	}
	if p.Hand["merchant"] != 0 {
		t.Fatalf("kind emperor fired below threshold, hand=%v", p.Hand)
	}

	// Reaching the threshold: fires once, gain an Action to hand
	// (test ActionPlayPriority starts with merchant).
	MustCard("tea_house").PlayAction(p, o, k)
	if p.SunTokens != 5 {
		t.Fatalf("SunTokens=%d, want 5", p.SunTokens)
	}
	if !slices.Equal(k.ActivatedProphecies, []string{"kind_emperor"}) {
		t.Fatalf("ActivatedProphecies=%v, want [kind_emperor]", k.ActivatedProphecies)
	}
	if p.Hand["merchant"] != 1 || p.Cards["merchant"] != 1 {
		t.Fatalf("expected kind emperor to gain a merchant to hand, hand=%v cards=%v", p.Hand, p.Cards)
	}

	// Further Sun does not refire it.
	MustCard("tea_house").PlayAction(p, o, k)
	if p.SunTokens != 6 || len(k.ActivatedProphecies) != 1 || p.Hand["merchant"] != 1 {
		t.Fatalf("prophecy refired: tokens=%d activated=%v hand=%v", p.SunTokens, k.ActivatedProphecies, p.Hand)
	}

	// Poet also grants Sun (first, as printed on Omens).
	p2, o2, k2 := newTestPlayers()
	p2.Deck = []string{"copper", "copper"}
	MustCard("poet").PlayAction(p2, o2, k2)
	if p2.SunTokens != 1 {
		t.Fatalf("poet SunTokens=%d, want 1", p2.SunTokens)
	}
}

func TestRisingsunSamuraiStaysOnDurationMat(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"samurai"}
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper"}
	o.Hand = map[string]int{"copper": 3, "silver": 1, "gold": 1}

	MustCard("samurai").PlayAction(p, o, k)
	if totalInHand(o) != 3 {
		t.Fatalf("expected opponent discarded down to 3, hand=%v", o.Hand)
	}
	if !slices.Equal(p.DurationMat, []string{"samurai"}) {
		t.Fatalf("DurationMat=%v, want [samurai]", p.DurationMat)
	}
	if p.NextTurnCoins != 0 {
		t.Fatalf("NextTurnCoins=%d, want 0 (permanent duration, not next-turn only)", p.NextTurnCoins)
	}

	// Cleanup retains the samurai in play because of the mat entry.
	p.Cleanup()
	if !slices.Contains(p.CardsInPlay, "samurai") {
		t.Fatalf("samurai should stay in play after Cleanup, in play=%v", p.CardsInPlay)
	}

	// DurationEffect gives +1 Coin each turn and never consumes the mat.
	MustCard("samurai").DurationEffect(p, o, k)
	MustCard("samurai").DurationEffect(p, o, k)
	if p.Coins != 2 {
		t.Fatalf("Coins=%d, want 2 (two DurationEffect firings)", p.Coins)
	}
	if !slices.Equal(p.DurationMat, []string{"samurai"}) {
		t.Fatalf("DurationMat=%v, want still [samurai] (permanent)", p.DurationMat)
	}

	// Blocked attack: opponent with a Moat keeps their hand, but the
	// Samurai still goes to (and stays on) the Duration mat.
	p2, o2, k2 := newTestPlayers()
	o2.Hand = map[string]int{"moat": 1, "copper": 4}
	MustCard("samurai").PlayAction(p2, o2, k2)
	if totalInHand(o2) != 5 {
		t.Fatalf("blocked samurai should not discard, hand=%v", o2.Hand)
	}
	if !slices.Equal(p2.DurationMat, []string{"samurai"}) {
		t.Fatalf("DurationMat=%v, want [samurai] even when blocked", p2.DurationMat)
	}
}

func TestRisingsunSeaTradeEventBuy(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("sea_trade")
	p.Priorities.BuyPriority = nil
	p.Priorities.EventBuyPriority = []CardCondition{
		{CardID: "sea_trade", Condition: zzLandscapeAlways()},
	}
	p.CardsInPlay = []string{"village", "smithy"} // 2 Action cards in play
	p.Hand = map[string]int{"copper": 1, "estate": 1}
	p.Cards = map[string]int{"copper": 3, "estate": 1, "silver": 1, "gold": 1}
	p.Deck = []string{"silver", "gold", "copper", "copper", "copper"}
	p.Coins = 6
	p.Buys = 1

	p.PurchasePhase(o, k)

	if p.Coins != 2 {
		t.Fatalf("Coins=%d, want 2 (6 - sea trade cost 4)", p.Coins)
	}
	if p.Buys != 0 {
		t.Fatalf("Buys=%d, want 0 (event buy spends a buy)", p.Buys)
	}
	// +1 Card per Action in play (drew 2), then trash up to 2: net hand stays 2.
	if totalInHand(p) != 2 {
		t.Fatalf("hand total=%d, want 2 (2 + 2 drawn - 2 trashed), hand=%v", totalInHand(p), p.Hand)
	}
	if p.Cards["sea_trade"] != 0 {
		t.Fatal("event must not be gained into Cards")
	}
}

func TestRisingsunNinjaShadowAttack(t *testing.T) {
	// Shadow registration sanity (wiki-verified costs/types).
	for _, want := range []struct {
		id       string
		cost     int
		debtCost int
		shadow   bool
	}{
		{"alley", 4, 0, true},
		{"fishmonger", 2, 0, true},
		{"ninja", 4, 0, true},
		{"ronin", 5, 0, true},
		{"tanuki", 5, 0, true},
		{"artist", 0, 8, false},
		{"daimyo", 0, 6, false},
		{"mountain_shrine", 0, 5, false},
		{"rice", 7, 0, false},
	} {
		card := MustCard(want.id)
		if card.Cost != want.cost || card.DebtCost != want.debtCost {
			t.Fatalf("%s cost=%d debt=%d, want cost=%d debt=%d", want.id, card.Cost, card.DebtCost, want.cost, want.debtCost)
		}
		if card.HasType(CardTypeShadow) != want.shadow {
			t.Fatalf("%s shadow=%v, want %v", want.id, card.HasType(CardTypeShadow), want.shadow)
		}
	}

	p, o, k := newTestPlayers()
	p.Deck = []string{"copper"}
	o.Hand = map[string]int{"copper": 3, "silver": 1, "gold": 1}
	MustCard("ninja").PlayAction(p, o, k)
	if p.Hand["copper"] != 1 {
		t.Fatalf("expected ninja to draw 1 copper, hand=%v", p.Hand)
	}
	if totalInHand(o) != 3 {
		t.Fatalf("expected opponent discarded down to 3, hand=%v", o.Hand)
	}
}

func TestRisingsunArtistDebtAndSingletons(t *testing.T) {
	p, o, k := newTestPlayers()
	// Village x1 and Artist itself (being played) are singletons;
	// Smithy x2 is not. Artist should draw 2.
	p.CardsInPlay = []string{"village", "smithy", "smithy"}
	p.Deck = []string{"copper", "silver", "gold"}
	MustCard("artist").PlayAction(p, o, k)
	if totalInHand(p) != 2 {
		t.Fatalf("expected artist to draw 2 (village + itself), hand=%v", p.Hand)
	}
	if p.Actions != 1 {
		t.Fatalf("expected +1 Action from artist, got %d", p.Actions)
	}
}

func TestRisingsunCraftsmanAndGoldMineDebt(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("craftsman").PlayAction(p, o, k)
	if p.Debt != 2 {
		t.Fatalf("expected craftsman +2 Debt, got %d", p.Debt)
	}
	// Test buy priorities are province/gold/silver; up to $5 gains Silver.
	if p.Cards["silver"] != 1 {
		t.Fatalf("expected craftsman to gain a silver, cards=%v", p.Cards)
	}

	p2, o2, k2 := newTestPlayers()
	p2.Deck = []string{"copper"}
	MustCard("gold_mine").PlayAction(p2, o2, k2)
	if p2.Hand["copper"] != 1 || p2.Actions != 1 || p2.Buys != 1 {
		t.Fatalf("unexpected gold mine draw/actions/buys: hand=%v actions=%d buys=%d", p2.Hand, p2.Actions, p2.Buys)
	}
	if p2.Cards["gold"] != 1 || p2.Debt != 4 {
		t.Fatalf("expected gold gained with +4 Debt, gold=%d debt=%d", p2.Cards["gold"], p2.Debt)
	}
}

// MAJOR-deviation lane (docs/common-mechanics.md §3): the old
// risingsunGainUpTo was priority-only — with no BuyPriority hit within
// the cost limit it gained nothing. The common GainUpToCost picker it
// was rewired onto falls back to the highest-cost card up to the limit.
// Craftsman is one of its four former callers (with Tanuki, River
// Shrine and Kintsugi), so pin the new fallback behaviour here: with
// BuyPriority stripped and only Silver/Copper stocked, Craftsman
// (+2 Debt, gain up to $5) must now gain a Silver instead of nothing.
func TestRisingsunCraftsmanGainUpToFallbackDeviation(t *testing.T) {
	p, o, k := newTestPlayers()
	for id, pile := range k.Supply {
		pile.Count = 0
		if id == "silver" || id == "copper" {
			pile.Count = 10
		}
	}
	p.Priorities.BuyPriority = nil
	MustCard("craftsman").PlayAction(p, o, k)
	if p.Debt != 2 || p.Cards["silver"] != 1 {
		t.Fatalf("craftsman fallback: debt=%d cards=%v, want 2 debt and a silver gained via the common-picker fallback", p.Debt, p.Cards)
	}
}

func TestRisingsunChangeDebtGain(t *testing.T) {
	p, o, k := newTestPlayers()
	// Restrict supply so the most expensive coin card above Copper is Province.
	for id, pile := range k.Supply {
		pile.Count = 0
		if id == "province" {
			pile.Count = 8
		}
	}
	p.Hand = map[string]int{"copper": 1}
	p.Cards = map[string]int{"copper": 1}
	MustCard("change").PlayAction(p, o, k)
	if p.Hand["copper"] != 0 || p.Cards["province"] != 1 {
		t.Fatalf("expected copper trashed and province gained, hand=%v cards=%v", p.Hand, p.Cards)
	}
	if p.Debt != 8 {
		t.Fatalf("expected +8 Debt (province $8 - copper $0), got %d", p.Debt)
	}

	// With Debt already owed, Change instead gives +3 Coin and trashes nothing.
	p2, o2, k2 := newTestPlayers()
	p2.Debt = 1
	p2.Hand = map[string]int{"copper": 1}
	p2.Cards = map[string]int{"copper": 1}
	MustCard("change").PlayAction(p2, o2, k2)
	if p2.Coins != 3 || p2.Hand["copper"] != 1 {
		t.Fatalf("expected +3 Coin debt branch, coins=%d hand=%v", p2.Coins, p2.Hand)
	}
}

// Flourishing Trade: TurnStartEffect reapplies CostReduction each
// turn (Cleanup resets it), ProphecyEffect grants the activator the
// reduction for the rest of the activation turn, and the reduction
// lowers Coin cost only (Daimyo's $0 Coin + 6 Debt is unchanged).
func TestRisingsunFlourishingTradeCostReduction(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("flourishing_trade")
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper"}

	// Activation turn: the activator gets the reduction immediately.
	p.SunTokens = 5
	p.AdvanceSun(o, k, 0)
	if !slices.Equal(k.ActivatedProphecies, []string{"flourishing_trade"}) {
		t.Fatalf("ActivatedProphecies=%v, want [flourishing_trade]", k.ActivatedProphecies)
	}
	if p.CostReduction != 1 {
		t.Fatalf("CostReduction=%d after activation, want 1", p.CostReduction)
	}
	if o.CostReduction != 0 {
		t.Fatalf("opponent CostReduction=%d before their turn, want 0", o.CostReduction)
	}

	// Cleanup resets it; the next TurnStartEffect reapplies it.
	p.Cleanup()
	if p.CostReduction != 0 {
		t.Fatalf("CostReduction=%d after Cleanup, want 0 (reset)", p.CostReduction)
	}
	MustCard("flourishing_trade").TurnStartEffect(p, o, k)
	if p.CostReduction != 1 {
		t.Fatalf("CostReduction=%d after TurnStartEffect, want 1", p.CostReduction)
	}
	// The opponent gets their own reduction at their turn start.
	MustCard("flourishing_trade").TurnStartEffect(o, p, k)
	if o.CostReduction != 1 {
		t.Fatalf("opponent CostReduction=%d after their TurnStartEffect, want 1", o.CostReduction)
	}

	// Daimyo exception: with CostReduction 1 and no Coin, Daimyo
	// ($0 Coin + 6 Debt) is still buyable for 0 Coin and the full
	// 6 Debt — the reduction never touches Debt cost.
	p.Priorities = &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "daimyo", Condition: always()}}}
	p.Coins = 0
	p.Buys = 1
	p.PurchasePhase(o, k)
	if p.Cards["daimyo"] != 1 || p.Debt != 6 || p.Coins != 0 {
		t.Fatalf("daimyo buy: cards=%d debt=%d coins=%d, want 1/6/0", p.Cards["daimyo"], p.Debt, p.Coins)
	}
}

// WatchGain prophecies: Bureaucracy (non-$0 printed cost -> Copper),
// Growth (Treasure -> cheaper card, chained), Progress (gained card
// onto the deck). Shared-landscape WatchGain must not fire before
// activation.
func TestRisingsunWatchGainProphecies(t *testing.T) {
	// Bureaucracy.
	p, o, k := newTestPlayers()
	k.AddLandscape("bureaucracy")
	if !p.Gain(k, "silver", 1) {
		t.Fatal("gain silver failed")
	}
	if p.Cards["copper"] != 0 {
		t.Fatalf("bureaucracy fired before activation, cards=%v", p.Cards)
	}
	p.SunTokens = 5
	p.AdvanceSun(o, k, 0)
	if !p.Gain(k, "silver", 1) {
		t.Fatal("gain silver failed")
	}
	// Silver costs $3 (not $0): +1 Copper. Copper itself costs $0.
	if p.Cards["silver"] != 2 || p.Cards["copper"] != 1 {
		t.Fatalf("bureaucracy silver/copper=%d/%d, want 2/1", p.Cards["silver"], p.Cards["copper"])
	}
	if !p.Gain(k, "copper", 1) {
		t.Fatal("gain copper failed")
	}
	if p.Cards["copper"] != 2 {
		t.Fatalf("copper=%d after gaining a copper, want 2 ($0 card pays no Copper)", p.Cards["copper"])
	}

	// Growth, with only Gold/Silver/Copper piles stocked: gaining a
	// Gold ($6) chains Gold -> Silver ($3) -> Copper ($0).
	p2, o2, k2 := newTestPlayers()
	for id, pile := range k2.Supply {
		pile.Count = 0
		switch id {
		case "gold", "silver", "copper", "curse":
			pile.Count = 10
		}
	}
	k2.AddLandscape("growth")
	p2.SunTokens = 5
	p2.AdvanceSun(o2, k2, 0)
	if !p2.Gain(k2, "gold", 1) {
		t.Fatal("gain gold failed")
	}
	if p2.Cards["gold"] != 1 || p2.Cards["silver"] != 1 || p2.Cards["copper"] != 1 {
		t.Fatalf("growth chain gold/silver/copper=%d/%d/%d, want 1/1/1, cards=%v",
			p2.Cards["gold"], p2.Cards["silver"], p2.Cards["copper"], p2.Cards)
	}
	// Gaining a Copper ($0) cannot chain to anything cheaper.
	if !p2.Gain(k2, "copper", 1) {
		t.Fatal("gain copper failed")
	}
	if p2.Cards["copper"] != 2 || p2.Cards["silver"] != 1 {
		t.Fatalf("after copper gain copper/silver=%d/%d, want 2/1", p2.Cards["copper"], p2.Cards["silver"])
	}

	// Progress: normal gains land on top of the deck, and so do
	// GainToHand gains.
	p3, o3, k3 := newTestPlayers()
	k3.AddLandscape("progress")
	p3.SunTokens = 5
	p3.AdvanceSun(o3, k3, 0)
	p3.Deck = []string{"estate", "estate"}
	if !p3.Gain(k3, "silver", 1) {
		t.Fatal("gain silver failed")
	}
	if len(p3.Deck) == 0 || p3.Deck[0] != "silver" || countID(p3.Discard, "silver") != 0 || p3.Cards["silver"] != 1 {
		t.Fatalf("progress normal gain: deck=%v discard=%v cards=%v, want silver on top, none in discard",
			p3.Deck, p3.Discard, p3.Cards)
	}
	if !p3.GainToHand(k3, "gold", 1) {
		t.Fatal("gain gold to hand failed")
	}
	if len(p3.Deck) == 0 || p3.Deck[0] != "gold" || p3.Hand["gold"] != 0 || p3.Cards["gold"] != 1 {
		t.Fatalf("progress to-hand gain: deck=%v hand=%v cards=%v, want gold on top, none in hand",
			p3.Deck, p3.Hand, p3.Cards)
	}
}

// Divine Wind: activation removes the Kingdom piles and deals 10 new
// seeded piles (deterministic for identical pre-activation states),
// Basics and players' owned cards are untouched, and deleted empty
// Kingdom slots stop counting toward EmptyPilesTo.
func TestRisingsunDivineWindSwapsKingdom(t *testing.T) {
	kingdomSlots := func(k *Kingdom) []string {
		out := []string{}
		knightsCounted := false
		for id, pile := range k.Supply {
			if pile == nil || IsBasicSupplyCard(id) || NonSupplyPileIDs[id] || id == "potion" {
				continue
			}
			if IsKnightCard(id) {
				if knightsCounted {
					continue
				}
				knightsCounted = true
				out = append(out, KnightsPileRepresentativeID)
				continue
			}
			out = append(out, id)
		}
		slices.Sort(out)
		return out
	}
	setup := func() (*Player, *Player, *Kingdom) {
		p, o, k := newTestPlayers()
		k.RestrictToKingdom([]string{"witch", "smithy", "village", "moat", "chapel", "workshop", "bazaar", "laboratory", "festival", "market"}, nil)
		// One Kingdom pile already empty (its slot already spent from
		// EmptyPilesTo, as RemoveFromSupply would have done).
		k.Supply["witch"].Count = 0
		k.EmptyPilesTo = 2
		k.AddLandscape("divine_wind")
		p.Cards["witch"] = 2 // owned cards must survive the swap
		p.Deck = []string{"witch", "copper"}
		return p, o, k
	}

	p, o, k := setup()
	basics := map[string]int{}
	for _, id := range []string{"copper", "silver", "gold", "platinum", "estate", "duchy", "province", "colony", "curse"} {
		basics[id] = k.PileCount(id)
	}
	p.SunTokens = 5
	p.AdvanceSun(o, k, 0)
	if !slices.Contains(k.ActivatedProphecies, "divine_wind") {
		t.Fatalf("ActivatedProphecies=%v, want divine_wind", k.ActivatedProphecies)
	}
	slots := kingdomSlots(k)
	if len(slots) != 10 {
		t.Fatalf("kingdom slots=%v (%d), want 10 new piles", slots, len(slots))
	}
	for _, id := range slots {
		if k.PileCount(id) <= 0 && !IsKnightCard(id) {
			t.Fatalf("new pile %s is empty", id)
		}
	}
	for id, want := range basics {
		if got := k.PileCount(id); got != want {
			t.Fatalf("basic pile %s count=%d, want unchanged %d", id, got, want)
		}
	}
	if k.EmptyPilesTo != 3 {
		t.Fatalf("EmptyPilesTo=%d, want 3 (deleted empty witch slot restored)", k.EmptyPilesTo)
	}
	if p.Cards["witch"] != 2 || !slices.Equal(p.Deck, []string{"witch", "copper"}) {
		t.Fatalf("owned cards changed: cards=%v deck=%v", p.Cards, p.Deck)
	}

	// Identical pre-activation state deals the identical new kingdom.
	p2, o2, k2 := setup()
	p2.SunTokens = 5
	p2.AdvanceSun(o2, k2, 0)
	if slots2 := kingdomSlots(k2); !slices.Equal(slots, slots2) {
		t.Fatalf("divine wind not deterministic: %v vs %v", slots, slots2)
	}
}

// TurnStart prophecies beyond Flourishing Trade: Kind Emperor's
// start-of-turn gain, Rapid Expansion's set-aside-and-play, and
// Sickness's choose-one.
func TestRisingsunTurnStartProphecies(t *testing.T) {
	// Kind Emperor: activation gain plus every later turn start.
	p, o, k := newTestPlayers()
	k.AddLandscape("kind_emperor")
	p.SunTokens = 5
	p.AdvanceSun(o, k, 0)
	if p.Hand["merchant"] != 1 {
		t.Fatalf("kind emperor activation gain missing, hand=%v", p.Hand)
	}
	p.Hand["merchant"] = 0
	MustCard("kind_emperor").TurnStartEffect(p, o, k)
	if p.Hand["merchant"] != 1 || p.Cards["merchant"] != 2 {
		t.Fatalf("kind emperor turn-start gain missing, hand=%v cards=%v", p.Hand, p.Cards)
	}

	// Rapid Expansion: a gained Action is set aside (not discarded),
	// then played for free at the next turn start (Village: its
	// +2 Actions land without consuming the turn's Action play); a
	// gained Treasure is set aside and played for its Coin.
	p2, o2, k2 := newTestPlayers()
	k2.AddLandscape("rapid_expansion")
	p2.SunTokens = 5
	p2.AdvanceSun(o2, k2, 0)
	p2.Deck = []string{"copper"}
	p2.Actions = 1
	if !p2.Gain(k2, "village", 1) {
		t.Fatal("gain village failed")
	}
	if p2.Cards["village"] != 1 || countID(p2.Discard, "village") != 0 || !slices.Equal(p2.SetAside, []string{"village"}) {
		t.Fatalf("rapid expansion set-aside failed: cards=%v discard=%v setAside=%v",
			p2.Cards, p2.Discard, p2.SetAside)
	}
	MustCard("rapid_expansion").TurnStartEffect(p2, o2, k2)
	if len(p2.SetAside) != 0 || !slices.Contains(p2.CardsInPlay, "village") || p2.Actions != 3 {
		t.Fatalf("rapid expansion village play: setAside=%v inPlay=%v actions=%d, want played free (+2 Actions on 1)",
			p2.SetAside, p2.CardsInPlay, p2.Actions)
	}
	p2.Coins = 0
	p2.CardsInPlay = nil
	if !p2.Gain(k2, "silver", 1) {
		t.Fatal("gain silver failed")
	}
	if !slices.Equal(p2.SetAside, []string{"silver"}) {
		t.Fatalf("rapid expansion silver set-aside=%v, want [silver]", p2.SetAside)
	}
	MustCard("rapid_expansion").TurnStartEffect(p2, o2, k2)
	if p2.Coins != 2 || !slices.Contains(p2.CardsInPlay, "silver") || len(p2.SetAside) != 0 {
		t.Fatalf("rapid expansion silver play: coins=%d inPlay=%v setAside=%v, want +2 Coin and played",
			p2.Coins, p2.CardsInPlay, p2.SetAside)
	}

	// Sickness: with a normal 5-card hand, gain a Curse onto the deck;
	// with a larger hand, discard 3 instead.
	p3, o3, k3 := newTestPlayers()
	k3.AddLandscape("sickness")
	p3.SunTokens = 5
	p3.AdvanceSun(o3, k3, 0)
	p3.Hand = map[string]int{"copper": 5}
	p3.Deck = []string{"estate"}
	MustCard("sickness").TurnStartEffect(p3, o3, k3)
	if len(p3.Deck) == 0 || p3.Deck[0] != "curse" || p3.Cards["curse"] != 1 || totalInHand(p3) != 5 {
		t.Fatalf("sickness curse option: deck=%v cards=%v hand=%d, want curse on top, hand 5",
			p3.Deck, p3.Cards, totalInHand(p3))
	}
	p3.Hand = map[string]int{"copper": 7}
	MustCard("sickness").TurnStartEffect(p3, o3, k3)
	if totalInHand(p3) != 4 {
		t.Fatalf("sickness discard option: hand=%d, want 4 (7 - 3 discarded)", totalInHand(p3))
	}
}

func TestRisingsunSnakeWitchReturnsAndCurses(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"snake_witch": 1, "estate": 1}
	p.Cards = map[string]int{"snake_witch": 1, "estate": 1}
	p.Deck = []string{"copper"} // drawn card leaves hand with no duplicates
	coinsBefore := p.Coins
	actionsBefore := p.Actions
	supplyBefore := k.Supply["snake_witch"].Count
	MustCard("snake_witch").PlayAction(p, o, k)
	if p.Cards["snake_witch"] != 0 || k.Supply["snake_witch"].Count != supplyBefore+1 {
		t.Fatalf("expected snake witch returned to pile, cards=%d supply=%d (before %d)", p.Cards["snake_witch"], k.Supply["snake_witch"].Count, supplyBefore)
	}
	if o.Cards["curse"] != 1 {
		t.Fatalf("expected opponent to gain a curse, cards=%v", o.Cards)
	}
	if p.Actions != actionsBefore+1 || p.Coins != coinsBefore || p.Hand["copper"] != 1 {
		t.Fatalf("unexpected snake witch draw/action state: actions=%d coins=%d hand=%v", p.Actions, p.Coins, p.Hand)
	}
}

// Wave-5 deny overrides: a MayPriority entry whose condition is false
// refuses the optional effect, while the card's other effects land.
func TestRisingsunGoldMineMayDeny(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities.MayPriority = []CardCondition{{CardID: "gold_mine", Condition: neverCond()}}
	p.Deck = []string{"copper"}
	goldBefore := k.Supply["gold"].Count
	MustCard("gold_mine").PlayAction(p, o, k)
	if p.Hand["copper"] != 1 || p.Actions != 1 || p.Buys != 1 {
		t.Fatalf("gold mine deny: expected draw/actions/buys still granted, hand=%v actions=%d buys=%d", p.Hand, p.Actions, p.Buys)
	}
	if p.Cards["gold"] != 0 || p.Debt != 0 || k.Supply["gold"].Count != goldBefore {
		t.Fatalf("gold mine deny: expected no gold and no debt, cards=%v debt=%d supply=%d (before %d)", p.Cards, p.Debt, k.Supply["gold"].Count, goldBefore)
	}
}

func TestRisingsunMountainShrineMayDeny(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities.MayPriority = []CardCondition{{CardID: "mountain_shrine", Condition: neverCond()}}
	p.Hand = map[string]int{"copper": 1}
	p.Cards = map[string]int{"copper": 1}
	p.Deck = []string{"silver", "gold", "copper"}
	MustCard("mountain_shrine").PlayAction(p, o, k)
	if p.Coins != 2 {
		t.Fatalf("mountain shrine deny: expected +2 Coin still granted, coins=%d", p.Coins)
	}
	// No trash, and with no Action in the trash no draw either.
	if p.Hand["copper"] != 1 || p.Cards["copper"] != 1 || k.Trash["copper"] != 0 || totalInHand(p) != 1 {
		t.Fatalf("mountain shrine deny: expected copper kept and no draw, hand=%v cards=%v trash=%v", p.Hand, p.Cards, k.Trash)
	}
}

func TestRisingsunRusticVillageMayDeny(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities.MayPriority = []CardCondition{{CardID: "rustic_village", Condition: neverCond()}}
	// 2 Estates are junk, so the default heuristic would discard;
	// the deny entry must refuse it (no discard, no extra draw).
	p.Hand = map[string]int{"estate": 2}
	p.Cards = map[string]int{"estate": 2}
	p.Deck = []string{"copper", "silver", "gold"}
	MustCard("rustic_village").PlayAction(p, o, k)
	if p.Actions != 2 {
		t.Fatalf("rustic village deny: expected +2 Actions still granted, actions=%d", p.Actions)
	}
	if p.Hand["estate"] != 2 || p.Hand["copper"] != 1 || totalInHand(p) != 3 || len(p.Deck) != 2 {
		t.Fatalf("rustic village deny: expected hand estate x2 + drawn copper and no more draws, hand=%v deck=%v", p.Hand, p.Deck)
	}
}

func TestRisingsunSnakeWitchMayDeny(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities.MayPriority = []CardCondition{{CardID: "snake_witch", Condition: neverCond()}}
	p.Hand = map[string]int{"snake_witch": 1, "estate": 1}
	p.Cards = map[string]int{"snake_witch": 1, "estate": 1}
	p.Deck = []string{"copper"}
	actionsBefore := p.Actions
	supplyBefore := k.Supply["snake_witch"].Count
	MustCard("snake_witch").PlayAction(p, o, k)
	if p.Cards["snake_witch"] != 1 || p.Hand["snake_witch"] != 1 || k.Supply["snake_witch"].Count != supplyBefore {
		t.Fatalf("snake witch deny: expected copy kept, cards=%d hand=%v supply=%d (before %d)", p.Cards["snake_witch"], p.Hand, k.Supply["snake_witch"].Count, supplyBefore)
	}
	if o.Cards["curse"] != 0 {
		t.Fatalf("snake witch deny: expected no curse for opponent, cards=%v", o.Cards)
	}
	if p.Actions != actionsBefore+1 || p.Hand["copper"] != 1 {
		t.Fatalf("snake witch deny: expected draw/action still granted, actions=%d hand=%v", p.Actions, p.Hand)
	}
}

// Kitsune Wave-5: one ModePriority entry drives both ChooseMode
// calls, so the forced mode is taken and the duplicate second pick
// falls back to the heuristic second option.
func TestRisingsunKitsuneModeOverride(t *testing.T) {
	// Default (no entry): other Action in hand -> +2 Actions, and
	// Silver available -> gain a Silver (pre-Wave-5 heuristic).
	p, o, k := newTestPlayers()
	p.Hand["village"] = 1
	p.Cards["village"] = 1
	MustCard("kitsune").PlayAction(p, o, k)
	if p.Actions != 2 || p.Coins != 0 || p.Cards["silver"] != 1 || o.Cards["curse"] != 0 {
		t.Fatalf("kitsune default: actions=%d coins=%d cards=%v opp=%v, want 2/0/silver gained/no curse", p.Actions, p.Coins, p.Cards, o.Cards)
	}

	// Forced "coin": both queries return "coin", dedup falls back to
	// the heuristic second pick (Silver).
	p2, o2, k2 := newTestPlayers()
	p2.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "kitsune", Condition: always()}, Mode: "coin"},
	}
	p2.Hand["village"] = 1
	p2.Cards["village"] = 1
	MustCard("kitsune").PlayAction(p2, o2, k2)
	if p2.Coins != 2 || p2.Actions != 0 || p2.Cards["silver"] != 1 || o2.Cards["curse"] != 0 {
		t.Fatalf("kitsune coin override: coins=%d actions=%d cards=%v opp=%v, want 2/0/silver gained/no curse", p2.Coins, p2.Actions, p2.Cards, o2.Cards)
	}

	// Forced "silver": dedup to defaultSecond is still "silver", so
	// it falls back further to defaultFirst ("coin" with no other
	// Action in hand).
	p3, o3, k3 := newTestPlayers()
	p3.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "kitsune", Condition: always()}, Mode: "silver"},
	}
	MustCard("kitsune").PlayAction(p3, o3, k3)
	if p3.Cards["silver"] != 1 || p3.Coins != 2 || p3.Actions != 0 || o3.Cards["curse"] != 0 {
		t.Fatalf("kitsune silver override: cards=%v coins=%d actions=%d opp=%v, want silver gained + coin, no curse", p3.Cards, p3.Coins, p3.Actions, o3.Cards)
	}
}

// Sickness Wave-5: ModePriority "discard"/"curse_topdeck" overrides
// the hand-size default in both directions (the defaults themselves
// are covered by TestRisingsunTurnStartProphecies).
func TestRisingsunSicknessModeOverride(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "sickness", Condition: always()}, Mode: "discard"},
	}
	p.Hand = map[string]int{"copper": 5}
	p.Cards = map[string]int{"copper": 5}
	p.Deck = []string{"estate"}
	MustCard("sickness").TurnStartEffect(p, o, k)
	if totalInHand(p) != 2 || p.Cards["curse"] != 0 {
		t.Fatalf("sickness forced discard on 5-card hand: hand=%d cards=%v, want 2 discarded and no curse", totalInHand(p), p.Cards)
	}

	p2, o2, k2 := newTestPlayers()
	p2.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "sickness", Condition: always()}, Mode: "curse_topdeck"},
	}
	p2.Hand = map[string]int{"copper": 7}
	p2.Cards = map[string]int{"copper": 7}
	p2.Deck = []string{"estate"}
	MustCard("sickness").TurnStartEffect(p2, o2, k2)
	if totalInHand(p2) != 7 || len(p2.Deck) == 0 || p2.Deck[0] != "curse" || p2.Cards["curse"] != 1 {
		t.Fatalf("sickness forced curse_topdeck on 7-card hand: hand=%d deck=%v cards=%v, want curse on top, hand 7", totalInHand(p2), p2.Deck, p2.Cards)
	}
}

// Phase 6B (Capitalism): HasCoinInText iff the printed wiki text has a
// +Coin amount (+[N] / split |+|[N]). Clear positives across files and
// negatives for bare cost [N] and Debt [ND] amounts.
func TestCapitalismHasCoinInTextPhase6B(t *testing.T) {
	wantTrue := []string{
		"herbalist",      // Alchemy: +[1]
		"scavenger",      // Dark Ages: +[2]
		"merchant_guild", // Guilds: +[1]
		"kitsune",        // Rising Sun: |+|[2] option
		"tea_house",      // Rising Sun: |+|[2]
	}
	for _, id := range wantTrue {
		if !MustCard(id).HasCoinInText {
			t.Fatalf("%s HasCoinInText=false, want true", id)
		}
	}
	// Negatives: bare cost reference and Debt-only amount.
	for _, id := range []string{"university", "craftsman"} { // "costing up to [5]"; only +[2D] Debt
		if MustCard(id).HasCoinInText {
			t.Fatalf("%s HasCoinInText=true, want false", id)
		}
	}
}
