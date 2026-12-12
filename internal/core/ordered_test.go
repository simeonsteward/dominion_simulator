package core

import (
	"math/rand"
	"testing"
)

func orderedManualKingdom(piles map[string]int) *Kingdom {
	k := &Kingdom{
		Supply:        map[string]*SupplyPile{},
		Trash:         map[string]int{},
		EmptyPilesTo:  3,
		GameState:     GameNotOver,
		OrderedQueues: map[string][]string{},
	}
	for id, n := range piles {
		k.Supply[id] = &SupplyPile{CardID: id, Count: n}
	}
	return k
}

func orderedCountIn(queue []string, id string) int {
	n := 0
	for _, qid := range queue {
		if qid == id {
			n++
		}
	}
	return n
}

// Full-supply init: knights/ruins/loot/split queues form with the real
// pile sizes, member piles leave Supply, and only fronts are available.
func TestOrderedPilesInitFromFullSupply(t *testing.T) {
	k := NewKingdom(2)
	k.InitOrderedPiles(rand.New(rand.NewSource(42)))

	// Knights: 10 distinct, 1 copy each.
	knights := k.OrderedQueues["knights"]
	if len(knights) != 10 {
		t.Fatalf("knights queue len = %d, want 10 (%v)", len(knights), knights)
	}
	for _, id := range KnightPileIDs {
		if orderedCountIn(knights, id) != 1 {
			t.Errorf("knights queue should hold exactly 1 copy of %q", id)
		}
		if setupHasPile(k, id) {
			t.Errorf("knight pile %q should have been removed from Supply", id)
		}
	}
	front := knights[0]
	if !k.PileAvailable(front) {
		t.Errorf("front knight %q should be available", front)
	}
	for _, id := range KnightPileIDs {
		if id != front && k.PileAvailable(id) {
			t.Errorf("buried knight %q must not be available while %q is front", id, front)
		}
	}

	// Ruins: 50 cards, 10 copies of each of the 5 types.
	ruins := k.OrderedQueues["ruins"]
	if len(ruins) != 50 {
		t.Fatalf("ruins queue len = %d, want 50", len(ruins))
	}
	for _, id := range RuinsPileIDs {
		if orderedCountIn(ruins, id) != 10 {
			t.Errorf("ruins queue should hold 10 copies of %q", id)
		}
		if setupHasPile(k, id) {
			t.Errorf("ruins pile %q should have been removed from Supply", id)
		}
	}
	if !k.PileAvailable(ruins[0]) {
		t.Errorf("front ruins %q should be available", ruins[0])
	}

	// Loot: 30 cards, 2 copies of each of the 15 Plunder Loot types.
	loot := k.OrderedQueues["loot"]
	if len(loot) != 30 {
		t.Fatalf("loot queue len = %d, want 30", len(loot))
	}
	for _, id := range plunderLootIDs {
		if orderedCountIn(loot, id) != 2 {
			t.Errorf("loot queue should hold 2 copies of %q", id)
		}
		if setupHasPile(k, id) {
			t.Errorf("loot pile %q should have been removed from Supply", id)
		}
	}
	if !k.PileAvailable(loot[0]) {
		t.Errorf("front loot %q should be available", loot[0])
	}

	// Split piles: [top x5, bottom x5] under the top card's group key.
	for _, pair := range splitPilePairs {
		queue := k.OrderedQueues[pair[0]]
		if len(queue) != 10 {
			t.Fatalf("split queue %q len = %d, want 10", pair[0], len(queue))
		}
		for i := 0; i < 5; i++ {
			if queue[i] != pair[0] {
				t.Errorf("split queue %q[%d] = %q, want top %q", pair[0], i, queue[i], pair[0])
			}
			if queue[5+i] != pair[1] {
				t.Errorf("split queue %q[%d] = %q, want bottom %q", pair[0], 5+i, queue[5+i], pair[1])
			}
		}
		if setupHasPile(k, pair[0]) || setupHasPile(k, pair[1]) {
			t.Errorf("split piles %q/%q should have been removed from Supply", pair[0], pair[1])
		}
	}
}

// Without InitOrderedPiles the old per-card behaviour is unchanged
// (every pre-existing caller/test relies on this).
func TestOrderedPilesNoInitUnchanged(t *testing.T) {
	k := NewKingdom(2)
	if len(k.OrderedQueues) != 0 {
		t.Fatalf("fresh kingdom should have no queues, got %v", k.OrderedQueues)
	}
	if !k.PileAvailable("rocks") || !k.PileAvailable("dame_anna") {
		t.Error("without init, individual piles should be available as before")
	}
	if got := k.PileCountFor("dame_anna"); got != 10 {
		t.Errorf("PileCountFor(dame_anna) without init = %d, want Supply count 10", got)
	}
	if !k.RemoveFromSupply("rocks", 1) {
		t.Fatal("RemoveFromSupply(rocks) should succeed without init")
	}
	if got := k.PileCount("rocks"); got != 9 {
		t.Errorf("rocks pile after removal = %d, want 9", got)
	}
}

func TestOrderedSplitPileTopSegmentGating(t *testing.T) {
	k := orderedManualKingdom(map[string]int{"catapult": 10, "rocks": 10})
	k.InitOrderedPiles(nil)

	if !k.PileAvailable("catapult") {
		t.Error("catapult (top) should be available")
	}
	if k.PileAvailable("rocks") {
		t.Error("rocks (bottom) must not be available while catapults remain")
	}
	if got := k.PileCountFor("catapult"); got != 5 {
		t.Errorf("PileCountFor(catapult) = %d, want 5 (real split segment)", got)
	}
	if got := k.PileCountFor("rocks"); got != 5 {
		t.Errorf("PileCountFor(rocks) = %d, want 5 remaining copies", got)
	}

	// Non-front removal fails and mutates nothing; over-running the
	// front segment also fails atomically.
	if k.RemoveFromSupply("rocks", 1) {
		t.Error("removing buried rocks should fail")
	}
	if k.RemoveFromSupply("catapult", 6) {
		t.Error("removing 6 catapults from a 5-run should fail")
	}
	if got := k.PileCountFor("catapult"); got != 5 {
		t.Fatalf("failed removals mutated the queue: catapult count = %d, want 5", got)
	}

	// Multi-copy removal within the front run works.
	if !k.RemoveFromSupply("catapult", 2) {
		t.Fatal("removing 2 front catapults should succeed")
	}
	if got := k.PileCountFor("catapult"); got != 3 {
		t.Fatalf("catapult count after removing 2 = %d, want 3", got)
	}

	// Emptying the top segment is NOT an empty pile.
	for i := 0; i < 3; i++ {
		if !k.RemoveFromSupply("catapult", 1) {
			t.Fatalf("removing catapult %d should succeed", i)
		}
	}
	if k.EmptyPilesTo != 3 || k.GameState != GameNotOver {
		t.Errorf("emptying top segment counted as empty pile: EmptyPilesTo=%d GameState=%v", k.EmptyPilesTo, k.GameState)
	}
	if !k.PileAvailable("rocks") {
		t.Error("rocks should be available once catapults are gone")
	}
	if k.PileAvailable("catapult") {
		t.Error("catapult must be unavailable after its segment emptied")
	}
}

func TestOrderedQueueEmptyCountsOnce(t *testing.T) {
	k := orderedManualKingdom(map[string]int{"catapult": 10, "rocks": 10})
	k.InitOrderedPiles(nil)
	for i := 0; i < 10; i++ {
		id := "catapult"
		if i >= 5 {
			id = "rocks"
		}
		if !k.RemoveFromSupply(id, 1) {
			t.Fatalf("removal %d (%q) should succeed", i, id)
		}
	}
	if k.EmptyPilesTo != 2 {
		t.Fatalf("EmptyPilesTo = %d, want 2 (queue counts as one pile)", k.EmptyPilesTo)
	}
	if k.GameState != GameNotOver {
		t.Errorf("game should not be over after one empty queue, GameState=%v", k.GameState)
	}
	// Further removals fail and do not decrement again (tombstone).
	if len(k.OrderedQueues["catapult"]) != 0 {
		t.Fatalf("emptied queue should be an empty tombstone, got %v", k.OrderedQueues["catapult"])
	}
	if k.RemoveFromSupply("rocks", 1) || k.RemoveFromSupply("catapult", 1) {
		t.Error("removing from an exhausted queue should fail")
	}
	if k.EmptyPilesTo != 2 {
		t.Errorf("EmptyPilesTo decremented twice: %d, want 2", k.EmptyPilesTo)
	}
	if k.PileAvailable("rocks") || k.PileCountFor("rocks") != 0 {
		t.Error("exhausted queue should be unavailable with count 0")
	}
}

func TestOrderedKnightsGainFrontOnly(t *testing.T) {
	// Nil rng: deterministic sorted order, dame_anna first.
	k := orderedManualKingdom(map[string]int{"sir_destry": 10, "dame_anna": 10})
	k.InitOrderedPiles(nil)
	queue := k.OrderedQueues["knights"]
	if len(queue) != 2 || queue[0] != "dame_anna" || queue[1] != "sir_destry" {
		t.Fatalf("nil-rng knights queue = %v, want [dame_anna sir_destry]", queue)
	}
	if k.PileAvailable("sir_destry") {
		t.Fatal("second knight must not be available")
	}
	if got := k.PileCountFor("sir_destry"); got != 1 {
		t.Errorf("PileCountFor(buried sir_destry) = %d, want 1 remaining copy", got)
	}

	p := NewPlayer("p", testPriorities(), rand.New(rand.NewSource(1)))
	if p.Gain(k, "sir_destry", 1) {
		t.Fatal("gaining a buried knight should fail")
	}
	if p.Cards["sir_destry"] != 0 {
		t.Fatal("failed gain must not grant the card")
	}
	if !p.Gain(k, "dame_anna", 1) {
		t.Fatal("gaining the front knight should succeed")
	}
	if p.Cards["dame_anna"] != 1 {
		t.Fatalf("expected 1 dame_anna, got %d", p.Cards["dame_anna"])
	}
	if !k.PileAvailable("sir_destry") {
		t.Error("sir_destry should become available after dame_anna is gained")
	}
	if got := k.PileCountFor("dame_anna"); got != 0 {
		t.Errorf("PileCountFor(dame_anna) after gain = %d, want 0", got)
	}
}

func TestOrderedLootGainViaPlunderGainLoot(t *testing.T) {
	k := NewKingdom(2)
	k.InitOrderedPiles(rand.New(rand.NewSource(7)))
	front := k.OrderedQueues["loot"][0]

	p := NewPlayer("p", testPriorities(), rand.New(rand.NewSource(1)))
	got := plunderGainLoot(p, k, false)
	if got != front {
		t.Fatalf("plunderGainLoot gained %q, want queue front %q", got, front)
	}
	if p.Cards[front] != 1 {
		t.Fatalf("expected 1 %q owned, got %d", front, p.Cards[front])
	}
	if len(k.OrderedQueues["loot"]) != 29 {
		t.Fatalf("loot queue len = %d, want 29 after one gain", len(k.OrderedQueues["loot"]))
	}
	if got := k.PileCountFor(front); got != 1 {
		t.Errorf("remaining copies of %q = %d, want 1", front, got)
	}

	// Drain the queue: exactly 29 more gains, then nothing — and the
	// lazy per-type piles must NOT resurrect.
	gained := 1
	for gained <= 40 {
		if plunderGainLoot(p, k, false) == "" {
			break
		}
		gained++
	}
	if gained != 30 {
		t.Fatalf("gained %d loot cards total, want 30 (2x15)", gained)
	}
	if len(k.OrderedQueues["loot"]) != 0 {
		t.Fatalf("loot queue should be an empty tombstone, got %v", k.OrderedQueues["loot"])
	}
	if k.EmptyPilesTo != 2 {
		t.Errorf("EmptyPilesTo = %d, want 2 (loot queue counts once)", k.EmptyPilesTo)
	}
	for _, id := range plunderLootIDs {
		if setupHasPile(k, id) {
			t.Errorf("loot pile %q must not be resurrected after queue exhaustion", id)
		}
	}
	if got := plunderGainLoot(p, k, false); got != "" {
		t.Errorf("plunderGainLoot after exhaustion = %q, want \"\"", got)
	}
}

func TestOrderedRuinsGainFrontOnly(t *testing.T) {
	k := orderedManualKingdom(map[string]int{
		"abandoned_mine": 10, "ruined_library": 10, "ruined_market": 10,
		"ruined_village": 10, "survivors": 10,
	})
	k.InitOrderedPiles(rand.New(rand.NewSource(3)))
	queue := k.OrderedQueues["ruins"]
	if len(queue) != 50 {
		t.Fatalf("ruins queue len = %d, want 50", len(queue))
	}
	front := queue[0]
	p := NewPlayer("p", testPriorities(), rand.New(rand.NewSource(1)))
	// darkagesGainRuins tries IDs in a fixed rotation; with a queue it
	// must land exactly the front card.
	if n := darkagesGainRuins(p, k, 1); n != 1 {
		t.Fatalf("darkagesGainRuins gained %d, want 1", n)
	}
	if p.Cards[front] != 1 {
		t.Fatalf("expected front ruins %q gained, cards=%v", front, p.Cards)
	}
	if len(k.OrderedQueues["ruins"]) != 49 {
		t.Fatalf("ruins queue len = %d, want 49", len(k.OrderedQueues["ruins"]))
	}
}

// PurchasePhase and the gain pickers see queue fronts, not buried cards.
func TestOrderedPurchaseAndGainPickers(t *testing.T) {
	k := orderedManualKingdom(map[string]int{"catapult": 10, "rocks": 10})
	k.InitOrderedPiles(nil)

	if got := gainByExactCost(k, 3); got != "catapult" {
		t.Errorf("gainByExactCost(3) = %q, want catapult (queue front)", got)
	}
	if got := gainByExactCost(k, 4); got != "" {
		t.Errorf("gainByExactCost(4) = %q, want \"\" (rocks buried)", got)
	}

	owner := NewPlayer("p", &PlayerPriorities{
		Name:        "p",
		BuyPriority: []CardCondition{{CardID: "rocks", Condition: always()}},
	}, rand.New(rand.NewSource(1)))
	// Priority names the buried rocks: no priority hit. Fallback may
	// still pick the front catapult, but never rocks.
	if got := ChooseGainUpToCost(owner, nil, k, 4, GainOptions{}); got == "rocks" {
		t.Error("ChooseGainUpToCost returned buried rocks")
	} else if got != "catapult" {
		t.Errorf("ChooseGainUpToCost fallback = %q, want catapult", got)
	}
	if got := ChooseGainExactCost(owner, nil, k, 4, false); got != "" {
		t.Errorf("ChooseGainExactCost(4) = %q, want \"\" (rocks buried)", got)
	}

	// Buying rocks (bottom) while catapult is front: no buy happens.
	owner.Coins = 10
	owner.Buys = 1
	owner.PurchasePhase(nil, k)
	if owner.Cards["rocks"] != 0 || owner.Coins != 10 {
		t.Fatalf("buried rocks must not be buyable: cards=%d coins=%d", owner.Cards["rocks"], owner.Coins)
	}

	// Drain the top segment: rocks becomes buyable/gainable everywhere.
	for i := 0; i < 5; i++ {
		if !k.RemoveFromSupply("catapult", 1) {
			t.Fatalf("draining catapult %d failed", i)
		}
	}
	if got := gainByExactCost(k, 4); got != "rocks" {
		t.Errorf("gainByExactCost(4) after uncover = %q, want rocks", got)
	}
	if got := ChooseGainUpToCost(owner, nil, k, 4, GainOptions{}); got != "rocks" {
		t.Errorf("ChooseGainUpToCost after uncover = %q, want rocks (priority hit)", got)
	}
	owner.PurchasePhase(nil, k)
	if owner.Cards["rocks"] != 1 || owner.Coins != 6 {
		t.Fatalf("uncovered rocks should be buyable for $4: cards=%d coins=%d", owner.Cards["rocks"], owner.Coins)
	}
	if got := k.PileCountFor("rocks"); got != 4 {
		t.Errorf("PileCountFor(rocks) after buy = %d, want 4", got)
	}
}

// Restrict -> Init integration: member piles kept by Restrict collapse
// into queues; unrelated piles stay normal.
func TestOrderedRestrictThenInit(t *testing.T) {
	k := NewKingdom(2)
	k.RestrictToKingdom([]string{"dame_anna", "marauder", "catapult", "rocks", "witch"}, nil)
	k.InitOrderedPiles(rand.New(rand.NewSource(5)))

	if len(k.OrderedQueues["knights"]) != 10 {
		t.Errorf("knights queue len = %d, want 10", len(k.OrderedQueues["knights"]))
	}
	if len(k.OrderedQueues["ruins"]) != 50 {
		t.Errorf("ruins queue len = %d, want 50 (marauder looter)", len(k.OrderedQueues["ruins"]))
	}
	if len(k.OrderedQueues["catapult"]) != 10 {
		t.Errorf("catapult split queue len = %d, want 10", len(k.OrderedQueues["catapult"]))
	}
	if _, ok := k.OrderedQueues["loot"]; ok {
		t.Error("loot queue should not form: Restrict removed loot piles (not selected/extras)")
	}
	if !setupHasPile(k, "witch") || !k.PileAvailable("witch") {
		t.Error("unrelated witch pile should remain a normal available pile")
	}
	if setupHasPile(k, "spoils") != true {
		t.Error("spoils (looter extra, not queued) should remain in Supply")
	}
}

// A split pile with only one half present stays a normal pile.
func TestOrderedSplitSingleHalfStaysPile(t *testing.T) {
	k := orderedManualKingdom(map[string]int{"catapult": 10})
	k.InitOrderedPiles(nil)
	if _, ok := k.OrderedQueues["catapult"]; ok {
		t.Fatal("single-half split must not form a queue")
	}
	if !setupHasPile(k, "catapult") || !k.PileAvailable("catapult") {
		t.Error("single-half catapult should remain a normal available pile")
	}
	if got := k.PileCountFor("catapult"); got != 10 {
		t.Errorf("PileCountFor = %d, want Supply count 10", got)
	}
}

// Init is idempotent: a second call rebuilds nothing.
func TestOrderedInitIdempotent(t *testing.T) {
	k := NewKingdom(2)
	k.InitOrderedPiles(rand.New(rand.NewSource(11)))
	knightsBefore := append([]string(nil), k.OrderedQueues["knights"]...)
	k.InitOrderedPiles(rand.New(rand.NewSource(99)))
	knightsAfter := k.OrderedQueues["knights"]
	if len(knightsAfter) != len(knightsBefore) {
		t.Fatalf("second Init changed knights queue: %v -> %v", knightsBefore, knightsAfter)
	}
	for i := range knightsBefore {
		if knightsBefore[i] != knightsAfter[i] {
			t.Fatalf("second Init reshuffled knights: %v -> %v", knightsBefore, knightsAfter)
		}
	}
}

func TestOrderedNilKingdomSafety(t *testing.T) {
	var k *Kingdom
	if k.PileAvailable("catapult") {
		t.Error("nil kingdom PileAvailable should be false")
	}
	if got := k.PileCountFor("catapult"); got != 0 {
		t.Errorf("nil kingdom PileCountFor = %d, want 0", got)
	}
	k.InitOrderedPiles(nil) // must not panic

	k2 := NewKingdom(2)
	k2.InitOrderedPiles(nil)
	if k2.PileAvailable("not_a_card_xyz") {
		t.Error("unknown ID must not be available")
	}
	if got := k2.PileCountFor("not_a_card_xyz"); got != 0 {
		t.Errorf("unknown ID PileCountFor = %d, want 0", got)
	}
}

// RunGame smoke with the Restrict -> Init -> Landscapes wiring: games
// complete and stay deterministic for a seed whose selection includes
// the Knights slot.
func TestOrderedRunGameSmoke(t *testing.T) {
	seed := int64(-1)
	for s := int64(0); s < 500; s++ {
		for _, id := range SelectKingdomForSeed(s, nil, 10) {
			if id == KnightsPileRepresentativeID {
				seed = s
				break
			}
		}
		if seed >= 0 {
			break
		}
	}
	if seed < 0 {
		t.Fatal("no seed in [0,500) selects the Knights slot")
	}
	action := []CardCondition{{CardID: "smithy", Condition: always()}}
	treasure := []CardCondition{{CardID: "gold", Condition: always()}, {CardID: "silver", Condition: always()}, {CardID: "copper", Condition: always()}}
	trash := []CardCondition{{CardID: "estate", Condition: always()}, {CardID: "copper", Condition: always()}}
	mk := func(name string) *PlayerPriorities {
		return &PlayerPriorities{Name: name, BuyPriority: []CardCondition{{CardID: "gold", Condition: always()}, {CardID: "province", Condition: always()}}, ActionPlayPriority: action, TreasurePlayPriority: treasure, TrashPriority: trash}
	}
	r1, err := RunGame(seed, true, mk("p1"), mk("p2"))
	if err != nil {
		t.Fatalf("RunGame(seed=%d) failed: %v", seed, err)
	}
	r2, err := RunGame(seed, true, mk("p1"), mk("p2"))
	if err != nil {
		t.Fatalf("RunGame(seed=%d) repeat failed: %v", seed, err)
	}
	if r1 != r2 {
		t.Errorf("RunGame not deterministic for seed %d: %v vs %v", seed, r1, r2)
	}
}
