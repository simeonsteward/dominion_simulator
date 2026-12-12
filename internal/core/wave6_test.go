package core

import (
	"reflect"
	"testing"
)

// Tests for the Wave-6 mechanics (see docs/mechanics-hooks.md "Wave 6"):
// Plunder Traits (cost modifier, gain/buy firing, seeded assignment),
// WatchDiscard / WatchPlay observer hooks + FirstActionPlayedID,
// Capitalism (HasCoinInText actions as Treasures), the Fleet extra
// round helper, Nocturne states (Deluded/Envious/Miserable/GainState),
// and per-player landmark tokens. Trait fixtures are registered
// temporarily and removed via t.Cleanup; other card fields are swapped
// and restored, mirroring hooks_test.go / observers_test.go.

// wave6Trait registers a temporary Trait card (removed at cleanup) so
// selectTraitsForGame / EffectiveCost can resolve it by ID.
func wave6Trait(t *testing.T, id string, costMod int, gainFn func(owner, opponent *Player, kingdom *Kingdom, gainedID string), buyFn func(owner, opponent *Player, kingdom *Kingdom, boughtID string)) *Card {
	t.Helper()
	c := &Card{
		ID:              id,
		Name:            id,
		Types:           cardTypes(CardTypeTrait),
		TraitCostMod:    costMod,
		TraitGainEffect: gainFn,
		TraitBuyEffect:  buyFn,
	}
	RegisterCard(c)
	t.Cleanup(func() { delete(cardRegistry, id) })
	return c
}

func wave6SwapWatchDiscard(t *testing.T, cardID string, fn func(owner, other *Player, kingdom *Kingdom, discardedID string)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.WatchDiscardEffect
	c.WatchDiscardEffect = fn
	t.Cleanup(func() { c.WatchDiscardEffect = orig })
}

func wave6SwapWatchPlay(t *testing.T, cardID string, fn func(owner, actor, opponent *Player, kingdom *Kingdom, playedID string)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.WatchPlayEffect
	c.WatchPlayEffect = fn
	t.Cleanup(func() { c.WatchPlayEffect = orig })
}

func wave6SwapHasCoinInText(t *testing.T, cardID string, v bool) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.HasCoinInText
	c.HasCoinInText = v
	t.Cleanup(func() { c.HasCoinInText = orig })
}

// EffectiveCost: printed cost + trait mod (coin only), clamped >= 0;
// PurchasePhase charges max(0, EffectiveCost - CostReduction).
func TestWave6TraitEffectiveCostAndPurchase(t *testing.T) {
	wave6Trait(t, "zz_wave6_trait_cheap", -1, nil, nil)
	wave6Trait(t, "zz_wave6_trait_pricey", 1, nil, nil)
	wave6Trait(t, "zz_wave6_trait_whopper", -99, nil, nil)

	_, o, k := newTestPlayers()
	if got := k.EffectiveCost("silver"); got != 3 {
		t.Fatalf("untraited EffectiveCost(silver)=%d, want 3", got)
	}
	k.Traits["silver"] = "zz_wave6_trait_cheap"
	if got := k.EffectiveCost("silver"); got != 2 {
		t.Fatalf("Cheap EffectiveCost(silver)=%d, want 2", got)
	}
	k.Traits["smithy"] = "zz_wave6_trait_whopper"
	if got := k.EffectiveCost("smithy"); got != 0 {
		t.Fatalf("clamped EffectiveCost(smithy)=%d, want 0", got)
	}
	if got := k.EffectiveCost("zz_no_such_card"); got != 0 {
		t.Fatalf("EffectiveCost(unknown)=%d, want 0", got)
	}
	if traitID, ok := k.TraitOf("Silver"); !ok || traitID != "zz_wave6_trait_cheap" {
		t.Fatalf("TraitOf(Silver)=%q,%v, want cheap/true (normalized)", traitID, ok)
	}
	if _, ok := k.TraitOf("village"); ok {
		t.Fatal("TraitOf(village) should be absent")
	}

	// Purchase with the Cheap trait on Silver ($3 -> $2).
	prio := &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}
	buyer := hookPlayer("buyer", prio)
	buyer.Coins = 1
	buyer.Buys = 1
	buyer.PurchasePhase(o, k)
	if buyer.Cards["silver"] != 0 {
		t.Fatal("1 coin must not buy a $2-effective Silver")
	}
	buyer.Coins = 2
	buyer.PurchasePhase(o, k)
	if buyer.Cards["silver"] != 1 || buyer.Coins != 0 {
		t.Fatalf("buy at effective $2 failed: Cards=%d Coins=%d", buyer.Cards["silver"], buyer.Coins)
	}

	// Trait mod applies BEFORE CostReduction: Pricey Silver is $4,
	// CostReduction 1 makes it $3.
	k.Traits["silver"] = "zz_wave6_trait_pricey"
	reduced := hookPlayer("reduced", prio)
	reduced.Coins = 2
	reduced.Buys = 1
	reduced.CostReduction = 1
	reduced.PurchasePhase(o, k)
	if reduced.Cards["silver"] != 0 {
		t.Fatal("2 coins must not buy Pricey+reduced $3 Silver")
	}
	reduced.Coins = 3
	reduced.PurchasePhase(o, k)
	if reduced.Cards["silver"] != 1 || reduced.Coins != 0 {
		t.Fatalf("buy at pricey-reduced $3 failed: Cards=%d Coins=%d", reduced.Cards["silver"], reduced.Coins)
	}
}

// chooseBuyUpToCost, ChooseGainUpToCost and gainByExactCost all compare
// against EffectiveCost (Wave 6 wiring).
func TestWave6TraitCostPickers(t *testing.T) {
	wave6Trait(t, "zz_wave6_trait_pricey", 1, nil, nil)
	wave6Trait(t, "zz_wave6_trait_cheap", -1, nil, nil)

	// chooseBuyUpToCost: Silver traited +1 is $4, so "up to $3" skips it.
	p, o, k := newTestPlayers()
	k.Traits["silver"] = "zz_wave6_trait_pricey"
	p.Priorities = &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}
	if got := p.chooseBuyUpToCost(o, k, 3, false); got != "" {
		t.Fatalf("chooseBuyUpToCost(up to 3)=%q, want \"\" (effective $4)", got)
	}
	if got := p.chooseBuyUpToCost(o, k, 4, false); got != "silver" {
		t.Fatalf("chooseBuyUpToCost(up to 4)=%q, want silver", got)
	}

	// Manual kingdom: Smithy ($4) Cheaped to $3, Gold $6.
	mk := &Kingdom{
		Supply: map[string]*SupplyPile{
			"smithy": {CardID: "smithy", Count: 10},
			"gold":   {CardID: "gold", Count: 10},
		},
		Traits: map[string]string{"smithy": "zz_wave6_trait_cheap"},
	}
	if got := gainByExactCost(mk, 3); got != "smithy" {
		t.Fatalf("gainByExactCost(3)=%q, want smithy (effective $3)", got)
	}
	if got := gainByExactCost(mk, 4); got != "" {
		t.Fatalf("gainByExactCost(4)=%q, want \"\" (Smithy is effectively $3)", got)
	}
	if got := gainByExactCost(mk, 6); got != "gold" {
		t.Fatalf("gainByExactCost(6)=%q, want gold", got)
	}
	if got := ChooseGainUpToCost(nil, nil, mk, 3, GainOptions{}); got != "smithy" {
		t.Fatalf("ChooseGainUpToCost(nil owner, up to 3)=%q, want smithy", got)
	}
	if got := ChooseGainExactCost(nil, nil, mk, 3, false); got != "smithy" {
		t.Fatalf("ChooseGainExactCost(3)=%q, want smithy", got)
	}
}

// TraitGainEffect fires per gained copy after OnGain/WatchGain;
// TraitBuyEffect fires on a PurchasePhase buy alongside OnBuy.
func TestWave6TraitGainAndBuyFiring(t *testing.T) {
	gainCalls := 0
	var gainIDs []string
	var gainOwner, gainOpp *Player
	buyCalls := 0
	var buyID string
	wave6Trait(t, "zz_wave6_trait_richish", 0,
		func(owner, opponent *Player, _ *Kingdom, gainedID string) {
			gainCalls++
			gainIDs = append(gainIDs, gainedID)
			gainOwner, gainOpp = owner, opponent
		},
		func(owner, opponent *Player, _ *Kingdom, boughtID string) {
			buyCalls++
			buyID = boughtID
			if owner != gainOwner {
				// owner recorded by buy, checked below via closure vars reset
			}
		})

	p, o, k := newTestPlayers()
	k.Traits["smithy"] = "zz_wave6_trait_richish"
	var order []string
	withOnGainHook(t, "smithy", func(_ *Player, _ *Player, _ *Kingdom) { order = append(order, "ongain") })
	if !p.Gain(k, "smithy", 2) {
		t.Fatal("gain failed")
	}
	if gainCalls != 2 || len(gainIDs) != 2 || gainIDs[0] != "smithy" || gainIDs[1] != "smithy" {
		t.Fatalf("TraitGain calls=%d ids=%v, want 2x smithy (per copy)", gainCalls, gainIDs)
	}
	if gainOwner != p || gainOpp != nil {
		t.Fatalf("standalone Gain trait ownerIsP=%v oppNil=%v, want true/true", gainOwner == p, gainOpp == nil)
	}
	// OnGain (per copy) runs before the trait hook (per copy).
	if len(order) != 2 {
		t.Fatalf("OnGain order=%v, want 2 entries before trait hook", order)
	}

	p.Priorities = &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "smithy", Condition: always()}}}
	p.Coins = 10
	p.Buys = 1
	gainCalls, buyCalls = 0, 0
	p.PurchasePhase(o, k)
	if buyCalls != 1 || buyID != "smithy" {
		t.Fatalf("TraitBuy calls=%d id=%q, want 1/smithy", buyCalls, buyID)
	}
	// The buy's gain also fires TraitGain once (distinct events).
	if gainCalls != 1 || gainOwner != p || gainOpp != o {
		t.Fatalf("buy-path TraitGain calls=%d ownerIsP=%v oppIsO=%v, want 1/true/true",
			gainCalls, gainOwner == p, gainOpp == o)
	}
	if k.hookDepth != 0 {
		t.Fatalf("hookDepth=%d after trait hooks, want 0", k.hookDepth)
	}
}

// Trait assignment: seeded/deterministic, at most 2 traits on distinct
// eligible Action/Treasure Kingdom piles, basics never traited, trait
// cards get no supply pile, re-assignment is a no-op.
func TestWave6TraitAssignment(t *testing.T) {
	wave6Trait(t, "zz_wave6_assign_a", 0, nil, nil)
	wave6Trait(t, "zz_wave6_assign_b", 0, nil, nil)
	wave6Trait(t, "zz_wave6_assign_c", 0, nil, nil)

	k1 := NewKingdom(2)
	if _, present := k1.Supply["zz_wave6_assign_a"]; present {
		t.Fatal("trait cards must not get supply piles")
	}
	k1.InitOrderedPiles(nil)
	selectTraitsForGame(k1, 42)

	k2 := NewKingdom(2)
	k2.InitOrderedPiles(nil)
	selectTraitsForGame(k2, 42)
	if !reflect.DeepEqual(k1.Traits, k2.Traits) {
		t.Fatalf("seeded assignment not deterministic: %v vs %v", k1.Traits, k2.Traits)
	}

	distinctTraits := map[string]bool{}
	for pileID, traitID := range k1.Traits {
		distinctTraits[traitID] = true
		if IsBasicSupplyCard(pileID) {
			t.Fatalf("basic pile %q must never be traited", pileID)
		}
		if !IsCard(pileID) {
			t.Fatalf("traited pile %q is not a registered card", pileID)
		}
		card := MustCard(pileID)
		if !card.HasType(CardTypeAction) && !card.HasType(CardTypeTreasure) {
			t.Fatalf("traited pile %q is neither Action nor Treasure", pileID)
		}
		if card.HasType(CardTypeRuins) || card.HasType(CardTypeLoot) || card.HasType(CardTypeShelter) {
			t.Fatalf("traited pile %q is Ruins/Loot/Shelter", pileID)
		}
	}
	if len(distinctTraits) != 2 {
		t.Fatalf("distinct traits assigned=%d (%v), want exactly 2 (wiki max)", len(distinctTraits), distinctTraits)
	}
	// Many eligible piles stay untraited.
	untraited := 0
	for _, id := range k1.candidateSupplyIDs() {
		if _, ok := k1.Traits[id]; !ok && !IsBasicSupplyCard(id) {
			untraited++
		}
	}
	if untraited == 0 {
		t.Fatal("expected untraited eligible piles to remain")
	}
	if _, ok := k1.Traits["copper"]; ok {
		t.Fatal("copper (basic) must not be traited")
	}
	// Already-assigned kingdom: a second call (any seed) is a no-op.
	before := map[string]string{}
	for id, traitID := range k1.Traits {
		before[id] = traitID
	}
	selectTraitsForGame(k1, 999)
	if !reflect.DeepEqual(k1.Traits, before) {
		t.Fatalf("re-assignment changed traits: %v vs %v", k1.Traits, before)
	}
	// No registered traits -> no-op (covered by other tests' kingdoms:
	// traits map stays empty rather than nil).
	k3 := NewKingdom(2)
	if k3.Traits == nil {
		t.Fatal("NewKingdom must init Traits to an empty map")
	}
}

// WatchDiscard fires for a hand watcher on the opponent's discard
// (deduped per watcher), and once per distinct ID from DiscardHand.
func TestWave6WatchDiscard(t *testing.T) {
	type observation struct {
		owner, other *Player
		id           string
	}
	var seen []observation
	wave6SwapWatchDiscard(t, "smithy", func(owner, other *Player, _ *Kingdom, discardedID string) {
		seen = append(seen, observation{owner, other, discardedID})
	})

	p, o, k := newTestPlayers()
	// Opponent watches from hand AND DurationMat: dedup -> one firing.
	o.Hand["smithy"] = 1
	o.Cards["smithy"] = 1
	o.DurationMat = []string{"smithy"}
	p.Hand["copper"] = 2
	p.Cards["copper"] = 2
	if !p.discardCardFromHand("copper", 1, o, k) {
		t.Fatal("discard failed")
	}
	if len(seen) != 1 || seen[0].owner != o || seen[0].other != p || seen[0].id != "copper" {
		t.Fatalf("seen=%v owners mismatch, want one (o,p,copper)", seen)
	}

	// DiscardHand: actor-side in-play watcher, one firing per distinct ID.
	seen = nil
	actor, _, k2 := newTestPlayers()
	actor.CardsInPlay = []string{"smithy"}
	actor.lastKingdom = k2
	actor.Hand["copper"] = 2
	actor.Hand["silver"] = 1
	actor.DiscardHand()
	if len(seen) != 2 {
		t.Fatalf("DiscardHand watch firings=%d, want 2 (copper+silver)", len(seen))
	}
	ids := map[string]bool{}
	for _, ob := range seen {
		ids[ob.id] = true
		if ob.owner != actor || ob.other != actor {
			t.Fatal("DiscardHand watcher should be self (owner==other==actor)")
		}
	}
	if !ids["copper"] || !ids["silver"] {
		t.Fatalf("DiscardHand watched ids=%v, want copper+silver", ids)
	}
}

// WatchPlay fires after action plays with FirstActionPlayedID already
// set; a Citadel-style watcher replays only the first action.
func TestWave6WatchPlayAndFirstAction(t *testing.T) {
	if !IsCard("zz_test_project") {
		t.Skip("zz_test_project fixture unavailable")
	}
	var playedSeen []string
	var firstAtFire []string
	replays := 0
	replayed := false
	wave6SwapWatchPlay(t, "zz_test_project", func(owner, _, _ *Player, _ *Kingdom, playedID string) {
		playedSeen = append(playedSeen, playedID)
		firstAtFire = append(firstAtFire, owner.FirstActionPlayedID)
		// Citadel-style: replay iff this play is the recorded first
		// action and we have not replayed yet this turn.
		if playedID == owner.FirstActionPlayedID && !replayed {
			replayed = true
			replays++
		}
	})

	_, o, k := newTestPlayers()
	p := hookPlayer("p", &PlayerPriorities{Name: "p"})
	p.Projects = []string{"zz_test_project"}
	p.Hand["smithy"] = 1
	p.Hand["village"] = 1
	p.Actions = 2
	p.Deck = obsDeckOf("copper", 10)
	if !p.PlayActionFromHand("smithy", o, k) {
		t.Fatal("smithy play failed")
	}
	if p.FirstActionPlayedID != "smithy" {
		t.Fatalf("FirstActionPlayedID=%q, want smithy", p.FirstActionPlayedID)
	}
	if !p.PlayActionFromHand("village", o, k) {
		t.Fatal("village play failed")
	}
	if p.FirstActionPlayedID != "smithy" {
		t.Fatalf("FirstActionPlayedID=%q after 2nd play, want smithy (set once)", p.FirstActionPlayedID)
	}
	if len(playedSeen) != 2 || playedSeen[0] != "smithy" || playedSeen[1] != "village" {
		t.Fatalf("watch played=%v, want [smithy village]", playedSeen)
	}
	if len(firstAtFire) != 2 || firstAtFire[0] != "smithy" || firstAtFire[1] != "smithy" {
		t.Fatalf("FirstActionPlayedID at fire time=%v, want [smithy smithy]", firstAtFire)
	}
	if replays != 1 {
		t.Fatalf("Citadel-style replays=%d, want 1 (first action only)", replays)
	}
	// Cleanup resets the tracking.
	p.Cleanup()
	if p.FirstActionPlayedID != "" {
		t.Fatalf("FirstActionPlayedID=%q after Cleanup, want \"\"", p.FirstActionPlayedID)
	}
}

// Shadow-from-deck plays also record/fire WatchPlay.
func TestWave6WatchPlayShadow(t *testing.T) {
	if !IsCard("zz_test_project") || !IsCard("alley") ||
		!MustCard("alley").HasType(CardTypeShadow) || !MustCard("alley").HasType(CardTypeAction) {
		t.Skip("shadow/project fixtures unavailable")
	}
	var playedSeen []string
	wave6SwapWatchPlay(t, "zz_test_project", func(_, _, _ *Player, _ *Kingdom, playedID string) {
		playedSeen = append(playedSeen, playedID)
	})
	_, o, k := newTestPlayers()
	p := hookPlayer("p", &PlayerPriorities{
		Name:               "p",
		ActionPlayPriority: []CardCondition{{CardID: "alley", Condition: always()}},
	})
	p.Projects = []string{"zz_test_project"}
	p.Actions = 1
	p.Deck = []string{"alley", "copper", "copper"}
	p.ActionPhase(o, k)
	if len(playedSeen) != 1 || playedSeen[0] != "alley" {
		t.Fatalf("shadow watch played=%v, want [alley]", playedSeen)
	}
	if p.FirstActionPlayedID != "alley" {
		t.Fatalf("FirstActionPlayedID=%q, want alley", p.FirstActionPlayedID)
	}
}

// Capitalism: HasCoinInText actions play as Treasures in PlayTreasures
// only with the project; no Action is consumed; nil Priorities safe.
func TestWave6Capitalism(t *testing.T) {
	wave6SwapHasCoinInText(t, "festival", true) // Festival text has "+$2"

	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{
		Name:                 "p",
		TreasurePlayPriority: []CardCondition{{CardID: "copper", Condition: always()}},
	}
	p.Hand["festival"] = 1
	p.Hand["copper"] = 1
	p.PlayTreasures(o, k)
	if p.Hand["festival"] != 1 || p.Coins != 1 {
		t.Fatalf("without Capitalism: festival in hand=%d Coins=%d, want 1/1 (copper only)", p.Hand["festival"], p.Coins)
	}

	p.Projects = []string{"capitalism"}
	p.Hand["festival"] = 1
	p.Hand["copper"] = 1
	p.CardsInPlay = nil
	p.Coins = 0
	p.Actions = 1
	p.PlayTreasures(o, k)
	// Copper $1 + Festival's PlayAction +$2, played as a Treasure.
	if p.Coins != 3 {
		t.Fatalf("Coins=%d, want 3 (copper 1 + festival 2)", p.Coins)
	}
	if p.Hand["festival"] != 0 || countID(p.CardsInPlay, "festival") != 1 {
		t.Fatalf("festival should have moved hand->play: hand=%v inPlay=%v", p.Hand, p.CardsInPlay)
	}
	// No Action consumed: 1 + Festival's own +2 Actions = 3.
	if p.Actions != 3 {
		t.Fatalf("Actions=%d, want 3 (no Action cost for Capitalism play)", p.Actions)
	}

	// playAsTreasure guards: a non-HasCoinInText action is refused.
	p.Hand["smithy"] = 1
	if p.playAsTreasure("smithy", 1, o, k) {
		t.Fatal("playAsTreasure(smithy) must be false (no HasCoinInText)")
	}
	if p.Hand["smithy"] != 1 {
		t.Fatal("refused playAsTreasure must not touch hand")
	}

	// Nil Priorities: Capitalism step must not panic and still plays.
	p2 := hookPlayer("p2", nil)
	p2.Projects = []string{"capitalism"}
	p2.Hand["festival"] = 1
	p2.PlayTreasures(o, k)
	if p2.Coins != 2 || p2.Hand["festival"] != 0 {
		t.Fatalf("nil-priorities Capitalism: Coins=%d hand festival=%d, want 2/0", p2.Coins, p2.Hand["festival"])
	}
}

// fleetExtraTurns order/filtering (RunGame integration is a smoke via
// the existing full-game tests; players there own no Fleet project).
func TestWave6FleetExtraTurns(t *testing.T) {
	mk := func(name string, fleet bool) *Player {
		p := hookPlayer(name, &PlayerPriorities{Name: name})
		if fleet {
			p.Projects = []string{"fleet"}
		}
		return p
	}
	samePlayers := func(got, want []*Player) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}

	p1, p2 := mk("p1", true), mk("p2", true)
	if got := fleetExtraTurns(p1, p2, p1, nil); !samePlayers(got, []*Player{p2, p1}) {
		t.Fatal("both fleet, p1 just moved: want [p2 p1] (next player first)")
	}
	if got := fleetExtraTurns(p1, p2, p2, nil); !samePlayers(got, []*Player{p1, p2}) {
		t.Fatal("both fleet, p2 just moved: want [p1 p2]")
	}
	only1, none := mk("only1", true), mk("none", false)
	if got := fleetExtraTurns(only1, none, only1, nil); !samePlayers(got, []*Player{only1}) {
		t.Fatal("only p1 fleet: want [p1]")
	}
	if got := fleetExtraTurns(none, mk("n2", false), none, nil); len(got) != 0 {
		t.Fatal("no fleet: want empty")
	}
	fleeted := map[*Player]bool{p2: true}
	if got := fleetExtraTurns(p1, p2, p1, fleeted); !samePlayers(got, []*Player{p1}) {
		t.Fatal("p2 already fleeted: want [p1]")
	}
	if got := fleetExtraTurns(nil, p2, p1, nil); got != nil {
		t.Fatal("nil player: want nil")
	}
}

// Nocturne states: Deluded cleanup draw, Envious treasure discount,
// Miserable/Twice VP, GainState transitions.
func TestWave6States(t *testing.T) {
	// Deluded: cleanup draws 3 instead of 5.
	deluded := hookPlayer("d", testPriorities())
	deluded.Deluded = true
	deluded.Deck = obsDeckOf("copper", 10)
	deluded.Cleanup()
	if got := totalInHand(deluded); got != 3 {
		t.Fatalf("Deluded cleanup hand=%d, want 3", got)
	}
	normal := hookPlayer("n", testPriorities())
	normal.Deck = obsDeckOf("copper", 10)
	normal.Cleanup()
	if got := totalInHand(normal); got != 5 {
		t.Fatalf("normal cleanup hand=%d, want 5", got)
	}

	// Envious: -$1 per Silver/Gold copy played this way.
	_, o, k := newTestPlayers()
	env := hookPlayer("e", testPriorities())
	env.Envious = true
	env.Hand["silver"] = 2
	env.Hand["gold"] = 1
	env.Hand["copper"] = 1
	if !env.playTreasureFromHand("silver", 2, o, k) {
		t.Fatal("silver play failed")
	}
	if env.Coins != 2 {
		t.Fatalf("Envious 2 silvers Coins=%d, want 2 ($4-$2)", env.Coins)
	}
	env.Coins = 0
	if !env.playTreasureFromHand("gold", 1, o, k) {
		t.Fatal("gold play failed")
	}
	if env.Coins != 2 {
		t.Fatalf("Envious gold Coins=%d, want 2 ($3-$1)", env.Coins)
	}
	env.Coins = 0
	if !env.playTreasureFromHand("copper", 1, o, k) {
		t.Fatal("copper play failed")
	}
	if env.Coins != 1 {
		t.Fatalf("Envious copper Coins=%d, want 1 (unaffected)", env.Coins)
	}

	// VP: Miserable -2, TwiceMiserable -4 (superseding).
	vp := hookPlayer("v", testPriorities())
	vp.Cards["estate"] = 1
	if got := vp.VP(); got != 1 {
		t.Fatalf("base VP=%d, want 1", got)
	}
	vp.Miserable = true
	if got := vp.VP(); got != -1 {
		t.Fatalf("Miserable VP=%d, want -1", got)
	}
	vp.TwiceMiserable = true
	if got := vp.VP(); got != -3 {
		t.Fatalf("TwiceMiserable VP=%d, want -3", got)
	}
	vp.Miserable = false
	if got := vp.VP(); got != -3 {
		t.Fatalf("Twice-only VP=%d, want -3", got)
	}

	// GainState transitions.
	g := hookPlayer("g", testPriorities())
	g.GainState("miserable")
	if !g.Miserable || g.TwiceMiserable {
		t.Fatalf("after 1x miserable: M=%v TW=%v, want true/false", g.Miserable, g.TwiceMiserable)
	}
	g.GainState("Miserable")
	if !g.Miserable || !g.TwiceMiserable {
		t.Fatalf("after 2x miserable: M=%v TW=%v, want true/true", g.Miserable, g.TwiceMiserable)
	}
	g.GainState("deluded")
	g.GainState("envious")
	g.GainState("lost_in_the_woods")
	g.GainState("bogus_state")
	if !g.Deluded || !g.Envious || !g.LostInTheWoods || !g.Miserable {
		t.Fatalf("independent states not all set: %+v", g)
	}
	g2 := hookPlayer("g2", testPriorities())
	g2.GainState("twice_miserable")
	if !g2.Miserable || !g2.TwiceMiserable {
		t.Fatalf("twice_miserable direct: M=%v TW=%v, want true/true", g2.Miserable, g2.TwiceMiserable)
	}
	var nilPlayer *Player
	nilPlayer.GainState("deluded") // must not panic
}

// Landmark tokens: lazy init, add/count, floor at 0, nil safety.
func TestWave6LandmarkTokens(t *testing.T) {
	p := hookPlayer("p", testPriorities())
	if got := LandmarkTokenCount(p, "aqueduct"); got != 0 {
		t.Fatalf("initial count=%d, want 0", got)
	}
	AddLandmarkToken(p, "aqueduct", 3)
	if got := LandmarkTokenCount(p, "Aqueduct"); got != 3 {
		t.Fatalf("count after +3=%d, want 3 (normalized)", got)
	}
	AddLandmarkToken(p, "aqueduct", -1)
	if got := LandmarkTokenCount(p, "aqueduct"); got != 2 {
		t.Fatalf("count after -1=%d, want 2", got)
	}
	AddLandmarkToken(p, "aqueduct", -5)
	if got := LandmarkTokenCount(p, "aqueduct"); got != 0 {
		t.Fatalf("count floored=%d, want 0", got)
	}
	AddLandmarkToken(p, "fountain", 1)
	if LandmarkTokenCount(p, "fountain") != 1 || LandmarkTokenCount(p, "aqueduct") != 0 {
		t.Fatal("landmark token counts must be independent per landmark")
	}
	var nilPlayer *Player
	AddLandmarkToken(nilPlayer, "aqueduct", 3) // must not panic
	if got := LandmarkTokenCount(nilPlayer, "aqueduct"); got != 0 {
		t.Fatalf("nil player count=%d, want 0", got)
	}
}

// OverpayCap sentinel (Wave-6B): -1 (the NewPlayer default) means
// unlimited, >=0 caps the overpay with 0 meaning never overpay.
// Exercised end-to-end via PurchasePhase buying Masterpiece (cost $3
// in the registry; its OverpayEffect gains a Silver per $1 overpaid),
// starting each case with $8: leftover after the base cost is $5.
func TestWave6OverpayCapSentinelMasterpiece(t *testing.T) {
	prio := &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "masterpiece", Condition: always()}}}

	buy := func(t *testing.T, capSet bool, cap int) (*Player, *Player) {
		t.Helper()
		_, o, k := newTestPlayers()
		p := hookPlayer("buyer", prio)
		if capSet {
			p.OverpayCap = cap
		}
		p.Coins = 8
		p.Buys = 1
		p.PurchasePhase(o, k)
		return p, o
	}

	// Default: NewPlayer sets OverpayCap=-1 (unlimited) — all $5
	// leftover is overpaid, gaining 5 Silvers and leaving 0 coins.
	_, o, k := newTestPlayers()
	def := hookPlayer("default", prio)
	if def.OverpayCap != -1 {
		t.Fatalf("NewPlayer default OverpayCap=%d, want -1 (unlimited)", def.OverpayCap)
	}
	def.Coins, def.Buys = 8, 1
	def.PurchasePhase(o, k)
	if def.Cards["masterpiece"] != 1 {
		t.Fatalf("default: masterpiece gained=%d, want 1 (cards=%v)", def.Cards["masterpiece"], def.Cards)
	}
	if def.Cards["silver"] != 5 {
		t.Fatalf("default: silvers from overpay=%d, want 5 (all leftover)", def.Cards["silver"])
	}
	if def.Coins != 0 {
		t.Fatalf("default: Coins=%d, want 0", def.Coins)
	}

	// Cap 0: never overpay — Masterpiece is bought, no Silvers are
	// gained, and the $5 leftover coins remain.
	zero, _ := buy(t, true, 0)
	if zero.Cards["masterpiece"] != 1 || zero.Cards["silver"] != 0 {
		t.Fatalf("cap 0: cards=%v, want 1 masterpiece and 0 silvers", zero.Cards)
	}
	if zero.Coins != 5 {
		t.Fatalf("cap 0: Coins=%d, want 5 (8 - 3 cost - 0 overpay)", zero.Coins)
	}

	// Cap 2: overpay exactly 2 — 2 Silvers gained, $3 remain.
	two, _ := buy(t, true, 2)
	if two.Cards["masterpiece"] != 1 || two.Cards["silver"] != 2 {
		t.Fatalf("cap 2: cards=%v, want 1 masterpiece and 2 silvers", two.Cards)
	}
	if two.Coins != 3 {
		t.Fatalf("cap 2: Coins=%d, want 3 (8 - 3 cost - 2 overpay)", two.Coins)
	}
}
