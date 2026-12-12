package core

import (
	"math/rand"
	"slices"
	"testing"
)

// Supply readers rewired onto PileAvailable/candidateSupplyIDs see
// queue fronts only: a buried Knight is skipped by both the
// Workshop-style chooseBuyUpToCost path and card-file pickers
// (empiresBestSupplyAction, menagerieChooseActionFromSupply and
// risingsunGainMoreThanCoin), and becomes pickable once it reaches
// the front.
func TestSupplyReaderSweepKnightFrontOnly(t *testing.T) {
	k := orderedManualKingdom(map[string]int{
		"dame_anna": 10, "sir_destry": 10, // knights queue [dame_anna, sir_destry] (nil rng)
		"catapult": 10, "rocks": 10, // split queue [catapult x5, rocks x5]
		"smithy": 10, // normal pile
	})
	k.InitOrderedPiles(nil)

	owner := NewPlayer("p", &PlayerPriorities{
		Name: "p",
		BuyPriority: []CardCondition{
			{CardID: "sir_destry", Condition: always()}, // buried knight, named first
			{CardID: "dame_anna", Condition: always()},  // queue front
		},
	}, rand.New(rand.NewSource(1)))

	if got := owner.chooseBuyUpToCost(nil, k, 10, false); got != "dame_anna" {
		t.Errorf("chooseBuyUpToCost = %q, want dame_anna (front knight, buried sir_destry skipped)", got)
	}
	if got := empiresBestSupplyAction(owner, k); got != "dame_anna" {
		t.Errorf("empiresBestSupplyAction = %q, want dame_anna", got)
	}

	// Fallback enumeration (no priorities): only fronts are
	// candidates — catapult (front) wins alphabetically over
	// dame_anna/smithy; buried rocks/sir_destry never appear.
	noPriorities := NewPlayer("q", &PlayerPriorities{Name: "q"}, rand.New(rand.NewSource(1)))
	if got := empiresBestSupplyAction(noPriorities, k); got != "catapult" {
		t.Errorf("empiresBestSupplyAction fallback = %q, want catapult (queue front)", got)
	}
	if got := menagerieChooseActionFromSupply(noPriorities, nil, k); got != "catapult" {
		t.Errorf("menagerieChooseActionFromSupply = %q, want catapult (queue front)", got)
	}
	if got := menagerieChooseExileFromSupply(k); got == "rocks" || got == "sir_destry" {
		t.Errorf("menagerieChooseExileFromSupply = %q, want a front/pile card, not a buried queued card", got)
	}

	// Card-file gain picker: the only $5-and-under... strictly more
	// than $4 front is dame_anna ($5); gaining her uncovers sir_destry.
	gained, ok := risingsunGainMoreThanCoin(owner, k, 4)
	if !ok || gained != "dame_anna" {
		t.Fatalf("risingsunGainMoreThanCoin = %q,%v, want dame_anna", gained, ok)
	}
	if !k.PileAvailable("sir_destry") {
		t.Fatal("sir_destry should be the knights front after dame_anna was gained")
	}
	if got := owner.chooseBuyUpToCost(nil, k, 10, false); got != "sir_destry" {
		t.Errorf("chooseBuyUpToCost after uncover = %q, want sir_destry", got)
	}
}

// KingdomPileIDs holds one slot per split pile (the top card only),
// and RestrictToKingdom keeps the bottom pile when the top is
// selected (required-extra rule over selected ∪ extras).
func TestSplitPileSlotSelectionAndRestrict(t *testing.T) {
	pool := KingdomPileIDs()
	for _, pair := range splitPilePairs {
		if slices.Contains(pool, pair[1]) {
			t.Errorf("split bottom %q must not be a selectable slot (top %q is)", pair[1], pair[0])
		}
		if !slices.Contains(pool, pair[0]) {
			t.Errorf("split top %q must be a selectable slot", pair[0])
		}
		if !splitBottomPileIDs[pair[1]] {
			t.Errorf("splitBottomPileIDs missing %q (disagrees with splitPilePairs)", pair[1])
		}
	}

	// Top selected -> bottom kept (all five pairs).
	k := NewKingdom(2)
	tops := []string{}
	for _, pair := range splitPilePairs {
		tops = append(tops, pair[0])
	}
	k.RestrictToKingdom(tops, nil)
	for _, pair := range splitPilePairs {
		if !setupHasPile(k, pair[0]) {
			t.Errorf("selected split top %q missing after Restrict", pair[0])
		}
		if !setupHasPile(k, pair[1]) {
			t.Errorf("split bottom %q must be kept when top %q is selected", pair[1], pair[0])
		}
	}
	// ...so InitOrderedPiles forms the queue from it.
	k.InitOrderedPiles(nil)
	for _, pair := range splitPilePairs {
		if len(k.OrderedQueues[pair[0]]) != 10 {
			t.Errorf("split queue for %q len=%d, want 10", pair[0], len(k.OrderedQueues[pair[0]]))
		}
	}

	// Bottom listed directly (legacy/manual selections) is kept as
	// an effective ID, without its top: it stays a normal pile.
	k2 := NewKingdom(2)
	k2.RestrictToKingdom([]string{"rocks"}, nil)
	if !setupHasPile(k2, "rocks") || setupHasPile(k2, "catapult") {
		t.Error("bottom-only selection should keep rocks without catapult")
	}
}

// assertOrderedConsistency checks that PileAvailable agrees with the
// queues for every grouped card and that no queued member has a
// stray Supply pile. Used after Divine Wind re-deals.
func assertOrderedConsistency(t *testing.T, k *Kingdom) {
	t.Helper()
	// Knights group.
	if queue, ok := k.OrderedQueues["knights"]; ok {
		if len(queue) != 10 {
			t.Errorf("knights queue len=%d, want 10 (%v)", len(queue), queue)
		}
		for _, id := range KnightPileIDs {
			if orderedCountIn(queue, id) != 1 {
				t.Errorf("knights queue holds %q x%d, want 1", id, orderedCountIn(queue, id))
			}
			if setupHasPile(k, id) {
				t.Errorf("knight %q has a stray Supply pile alongside its queue", id)
			}
		}
	} else {
		for _, id := range KnightPileIDs {
			if k.PileAvailable(id) {
				t.Errorf("knight %q available but no knights queue (stale membership)", id)
			}
			if setupHasPile(k, id) {
				t.Errorf("knight %q has a Supply pile but no knights queue on a queued kingdom", id)
			}
		}
	}
	// Split groups.
	for _, pair := range splitPilePairs {
		queue, ok := k.OrderedQueues[pair[0]]
		if !ok {
			for _, id := range pair {
				if k.PileAvailable(id) || setupHasPile(k, id) {
					t.Errorf("split card %q present but no %q queue (stale membership)", id, pair[0])
				}
			}
			continue
		}
		if len(queue) != 10 {
			t.Errorf("split queue %q len=%d, want 10", pair[0], len(queue))
		}
		for _, id := range pair {
			if setupHasPile(k, id) {
				t.Errorf("split card %q has a stray Supply pile alongside its queue", id)
			}
		}
	}
	// Every queue: front available (when non-empty), no other
	// distinct member available.
	for group, queue := range k.OrderedQueues {
		if len(queue) == 0 {
			continue
		}
		if !k.PileAvailable(queue[0]) {
			t.Errorf("queue %q front %q not available", group, queue[0])
		}
		seen := map[string]bool{}
		for _, id := range queue {
			if seen[id] {
				continue
			}
			seen[id] = true
			if id != queue[0] && k.PileAvailable(id) {
				t.Errorf("buried card %q of queue %q is available", id, group)
			}
		}
	}
}

func divineWindQueuedSetup(t *testing.T) (*Player, *Player, *Kingdom) {
	t.Helper()
	k := NewKingdom(2)
	selected := []string{"dame_anna", "marauder", "catapult", "witch", "smithy", "village", "moat", "chapel", "workshop", "bazaar"}
	k.RestrictToKingdom(selected, nil)
	k.InitOrderedPiles(rand.New(rand.NewSource(3)))
	if len(k.OrderedQueues["knights"]) != 10 || len(k.OrderedQueues["ruins"]) != 50 || len(k.OrderedQueues["catapult"]) != 10 {
		t.Fatalf("precondition: queued kingdom queues=%v", k.OrderedQueues)
	}
	k.AddLandscape("divine_wind")
	p := NewPlayer("p1", testPriorities(), rand.New(rand.NewSource(1)))
	o := NewPlayer("p2", testPriorities(), rand.New(rand.NewSource(2)))
	return p, o, k
}

// Divine Wind on a queued kingdom: affected queues (knights/splits)
// are rebuilt from the re-dealt piles, the kept ruins queue is
// untouched, and no stale queue membership shadows the new piles.
// Identical pre-activation states deal identical queues.
func TestDivineWindQueuedKingdomConsistency(t *testing.T) {
	p, o, k := divineWindQueuedSetup(t)
	ruinsBefore := append([]string(nil), k.OrderedQueues["ruins"]...)

	p.SunTokens = 5
	p.AdvanceSun(o, k, 0)
	if !slices.Contains(k.ActivatedProphecies, "divine_wind") {
		t.Fatalf("divine_wind not activated: %v", k.ActivatedProphecies)
	}
	assertOrderedConsistency(t, k)
	if !slices.Equal(k.OrderedQueues["ruins"], ruinsBefore) {
		t.Error("ruins queue must be untouched by Divine Wind (Ruins stay, part-drained state kept)")
	}
	if _, ok := k.OrderedQueues["loot"]; ok {
		t.Error("loot queue must not form: no Loot piles were re-dealt")
	}
	if setupHasPile(k, "witch") && len(k.OrderedQueues) == 0 {
		t.Error("sanity: queued kingdom should still have queues after re-deal")
	}

	// Determinism: an identical setup deals identical queues/piles.
	_, _, k2 := divineWindQueuedSetup(t)
	risingsunDivineWind(k2)
	if len(k.OrderedQueues) != len(k2.OrderedQueues) {
		t.Fatalf("queue group counts differ: %d vs %d", len(k.OrderedQueues), len(k2.OrderedQueues))
	}
	for group, queue := range k.OrderedQueues {
		if !slices.Equal(queue, k2.OrderedQueues[group]) {
			t.Errorf("queue %q differs between identical Divine Wind deals: %v vs %v", group, queue, k2.OrderedQueues[group])
		}
	}
}

// Divine Wind with an exhausted (tombstone) knights queue: the
// tombstone is cleared before re-init, its empty slot is restored,
// and no stale front shadows the re-dealt piles.
func TestDivineWindTombstonedKnightsQueue(t *testing.T) {
	_, _, k := divineWindQueuedSetup(t)
	for len(k.OrderedQueues["knights"]) > 0 {
		front := k.OrderedQueues["knights"][0]
		if !k.RemoveFromSupply(front, 1) {
			t.Fatalf("draining knights queue at %q failed", front)
		}
	}
	if len(k.OrderedQueues["knights"]) != 0 || k.EmptyPilesTo != 2 {
		t.Fatalf("precondition: tombstone queue len=%v EmptyPilesTo=%d, want empty/2", k.OrderedQueues["knights"], k.EmptyPilesTo)
	}

	risingsunDivineWind(k)
	assertOrderedConsistency(t, k)
	if k.EmptyPilesTo != 3 {
		t.Errorf("EmptyPilesTo=%d, want 3 (deleted empty knights slot restored, tombstone cleared)", k.EmptyPilesTo)
	}
	if k.GameState == GameOver {
		t.Error("game must not be over after Divine Wind slot restoration")
	}
}

func selectedHasAny(selected, ids []string) bool {
	for _, id := range selected {
		if slices.Contains(ids, id) {
			return true
		}
	}
	return false
}

// RunGame setup, heirloom rule: on a seed whose selected 10 include
// a Nocturne Kingdom card, both players start with 7 copies of the
// same seeded Heirloom instead of Coppers (via the same
// setupStartingDecks helper RunGame uses), and the setup takes do
// not count toward the 3-empty-pile end.
func TestSetupStartingDecksHeirloomFromRunGameSeed(t *testing.T) {
	found := false
	for seed := int64(0); seed < 500 && !found; seed++ {
		selected := SelectKingdomForSeed(seed, nil, 10)
		if !selectedHasAny(selected, NocturneKingdomIDs) {
			continue
		}
		k := NewKingdom(2)
		k.RestrictToKingdom(selected, nil)
		setupYoungWitchBane(k, seed, selected)
		k.InitOrderedPiles(rand.New(rand.NewSource(seed ^ 0x0dd0)))
		p1 := NewPlayer("p1", testPriorities(), rand.New(rand.NewSource(seed+1)))
		p2 := NewPlayer("p2", testPriorities(), rand.New(rand.NewSource(seed+2)))
		if err := setupStartingDecks(k, seed, p1, p2); err != nil {
			t.Fatalf("seed %d: setupStartingDecks failed: %v", seed, err)
		}
		heirloom := ""
		for _, id := range HeirloomPileIDs {
			if p1.Cards[id] == 7 {
				heirloom = id
			}
		}
		if heirloom == "" {
			t.Fatalf("seed %d (selected %v): neither player got a 7-copy Heirloom (p1 cards=%v)", seed, selected, p1.Cards)
		}
		if p2.Cards[heirloom] != 7 {
			t.Errorf("seed %d: p2 has %d %q, want 7", seed, p2.Cards[heirloom], heirloom)
		}
		if p1.Cards["copper"] != 0 || p2.Cards["copper"] != 0 {
			t.Errorf("seed %d: heirloom game must start with 0 Coppers (p1=%d p2=%d)", seed, p1.Cards["copper"], p2.Cards["copper"])
		}
		for _, p := range []*Player{p1, p2} {
			total := 0
			for _, n := range p.Cards {
				total += n
			}
			if total != 10 {
				t.Errorf("seed %d: starting deck size %d, want 10", seed, total)
			}
		}
		if k.EmptyPilesTo != 3 || k.GameState == GameOver {
			t.Errorf("seed %d: setup takes counted toward game end (EmptyPilesTo=%d GameState=%v)", seed, k.EmptyPilesTo, k.GameState)
		}
		found = true

		// The full RunGame on this seed completes deterministically.
		mk := func(name string) *PlayerPriorities {
			return &PlayerPriorities{Name: name, BuyPriority: []CardCondition{{CardID: "gold", Condition: always()}, {CardID: "province", Condition: always()}}, TreasurePlayPriority: []CardCondition{{CardID: "gold", Condition: always()}, {CardID: "silver", Condition: always()}, {CardID: "copper", Condition: always()}}}
		}
		r1, err := RunGame(seed, true, mk("p1"), mk("p2"))
		if err != nil {
			t.Fatalf("RunGame(seed=%d) failed: %v", seed, err)
		}
		r2, err := RunGame(seed, true, mk("p1"), mk("p2"))
		if err != nil || r1 != r2 {
			t.Errorf("RunGame(seed=%d) repeat = %v,%v, want identical %v", seed, r2, err, r1)
		}
	}
	if !found {
		t.Fatal("no seed in [0,500) selects a Nocturne Kingdom card")
	}
}

// Shelter rule: a Dark Ages selection plus a seeded flip (50% of
// seeds) replaces both players' Estates with the three Shelters;
// flip-failing seeds keep plain starting decks. Heirloom and
// Shelters combine when both rules fire.
func TestSetupStartingDecksSheltersSeededFlip(t *testing.T) {
	build := func(selected []string, seed int64) (*Player, *Player, *Kingdom) {
		k := NewKingdom(2)
		k.RestrictToKingdom(selected, nil)
		k.InitOrderedPiles(rand.New(rand.NewSource(5)))
		p1 := NewPlayer("p1", testPriorities(), rand.New(rand.NewSource(1)))
		p2 := NewPlayer("p2", testPriorities(), rand.New(rand.NewSource(2)))
		if err := setupStartingDecks(k, seed, p1, p2); err != nil {
			t.Fatalf("setupStartingDecks(selected=%v, seed=%d) failed: %v", selected, seed, err)
		}
		return p1, p2, k
	}
	hasShelters := func(p *Player) bool {
		return p.Cards["hovel"] == 1 && p.Cards["necropolis"] == 1 && p.Cards["overgrown_estate"] == 1
	}

	flipSeen, noFlipSeen := false, false
	for seed := int64(0); seed < 100 && !(flipSeen && noFlipSeen); seed++ {
		p1, p2, k := build([]string{"hermit", "witch"}, seed)
		if hasShelters(p1) {
			flipSeen = true
			if !hasShelters(p2) || p1.Cards["estate"] != 0 || p1.Cards["copper"] != 7 {
				t.Errorf("seed %d: shelter game decks wrong (p1=%v p2=%v)", seed, p1.Cards, p2.Cards)
			}
			if k.EmptyPilesTo != 3 || k.GameState == GameOver {
				t.Errorf("seed %d: shelter setup takes counted toward game end (EmptyPilesTo=%d)", seed, k.EmptyPilesTo)
			}
		} else {
			noFlipSeen = true
			if p1.Cards["estate"] != 3 || p1.Cards["copper"] != 7 || p1.Cards["hovel"] != 0 {
				t.Errorf("seed %d: no-flip game must keep plain decks (p1=%v)", seed, p1.Cards)
			}
		}
	}
	if !flipSeen || !noFlipSeen {
		t.Fatalf("seeded shelter flip did not show both outcomes in [0,100): flip=%v noFlip=%v", flipSeen, noFlipSeen)
	}

	// Both rules together: druid (Nocturne) + hermit (Dark Ages).
	combined := false
	for seed := int64(0); seed < 100 && !combined; seed++ {
		p1, p2, _ := build([]string{"druid", "hermit"}, seed)
		if !hasShelters(p1) {
			continue
		}
		combined = true
		heirloom := ""
		for _, id := range HeirloomPileIDs {
			if p1.Cards[id] == 7 {
				heirloom = id
			}
		}
		if heirloom == "" || p2.Cards[heirloom] != 7 || p1.Cards["copper"] != 0 || p1.Cards["estate"] != 0 {
			t.Errorf("seed %d: combined heirloom+shelter decks wrong (heirloom=%q p1=%v p2=%v)", seed, heirloom, p1.Cards, p2.Cards)
		}
	}
	if !combined {
		t.Fatal("no seed in [0,100) combined Heirloom + Shelters for druid+hermit")
	}
}

// Bane rule: a seed selecting Young Witch deals her a seeded $2/$3
// Bane outside the selected 10 (own pile of 10, recorded in
// BaneID); without Young Witch there is no Bane.
func TestSetupYoungWitchBane(t *testing.T) {
	found := false
	for seed := int64(0); seed < 2000 && !found; seed++ {
		selected := SelectKingdomForSeed(seed, nil, 10)
		if !slices.Contains(selected, "young_witch") {
			continue
		}
		build := func() *Kingdom {
			k := NewKingdom(2)
			k.RestrictToKingdom(selected, nil)
			setupYoungWitchBane(k, seed, selected)
			return k
		}
		k := build()
		if k.BaneID == "" {
			t.Fatalf("seed %d: BaneID empty with young_witch selected", seed)
		}
		bane := MustCard(k.BaneID)
		if bane.Cost < 2 || bane.Cost > 3 {
			t.Errorf("seed %d: Bane %q costs $%d, want $2/$3", seed, k.BaneID, bane.Cost)
		}
		if slices.Contains(selected, k.BaneID) {
			t.Errorf("seed %d: Bane %q is one of the selected piles %v", seed, k.BaneID, selected)
		}
		if splitBottomPileIDs[k.BaneID] {
			t.Errorf("seed %d: Bane %q is a split bottom (not a selectable slot)", seed, k.BaneID)
		}
		if got := k.PileCount(k.BaneID); got != 10 {
			t.Errorf("seed %d: Bane pile count=%d, want 10", seed, got)
		}
		if again := build(); again.BaneID != k.BaneID {
			t.Errorf("seed %d: Bane pick not deterministic (%q vs %q)", seed, k.BaneID, again.BaneID)
		}
		found = true
	}
	if !found {
		t.Fatal("no seed in [0,2000) selects young_witch")
	}

	// No Young Witch -> no Bane, and no pile is added.
	k := NewKingdom(2)
	selected := []string{"witch", "smithy"}
	k.RestrictToKingdom(selected, nil)
	pilesBefore := len(k.Supply)
	setupYoungWitchBane(k, 42, selected)
	if k.BaneID != "" {
		t.Errorf("BaneID=%q without young_witch, want \"\"", k.BaneID)
	}
	if len(k.Supply) != pilesBefore {
		t.Errorf("supply grew without young_witch: %d -> %d piles", pilesBefore, len(k.Supply))
	}
}

// The exported expansion ID lists match their registrations:
// NocturneKingdomIDs (33) and DarkAgeKingdomIDs (34, knights/ruins/
// shelters/extras excluded) are all registered cards, and the
// Heirloom/Shelter lists match NonSupplyPileIDs.
func TestExpansionKingdomIDLists(t *testing.T) {
	if len(NocturneKingdomIDs) != 33 {
		t.Errorf("NocturneKingdomIDs len=%d, want 33", len(NocturneKingdomIDs))
	}
	if len(DarkAgeKingdomIDs) != 34 {
		t.Errorf("DarkAgeKingdomIDs len=%d, want 34", len(DarkAgeKingdomIDs))
	}
	for _, id := range NocturneKingdomIDs {
		if !IsCard(id) {
			t.Errorf("NocturneKingdomIDs entry %q not registered", id)
		}
		if slices.Contains(HeirloomPileIDs, id) {
			t.Errorf("%q is an Heirloom, not a Nocturne Kingdom card", id)
		}
	}
	for _, id := range DarkAgeKingdomIDs {
		if !IsCard(id) {
			t.Errorf("DarkAgeKingdomIDs entry %q not registered", id)
		}
		if IsKnightCard(id) || NonSupplyPileIDs[id] {
			t.Errorf("DarkAgeKingdomIDs entry %q must exclude knights/ruins/shelters/extras", id)
		}
	}
	if len(HeirloomPileIDs) != 7 {
		t.Errorf("HeirloomPileIDs len=%d, want 7", len(HeirloomPileIDs))
	}
	for _, id := range HeirloomPileIDs {
		if !IsCard(id) || !MustCard(id).HasType(CardTypeHeirloom) {
			t.Errorf("HeirloomPileIDs entry %q must be a registered Heirloom", id)
		}
	}
	if len(ShelterPileIDs) != 3 {
		t.Errorf("ShelterPileIDs len=%d, want 3", len(ShelterPileIDs))
	}
	for _, id := range ShelterPileIDs {
		if !IsCard(id) || !MustCard(id).HasType(CardTypeShelter) {
			t.Errorf("ShelterPileIDs entry %q must be a registered Shelter", id)
		}
	}
	// Spot-check membership used by the setup rules.
	for _, id := range []string{"druid", "werewolf", "tragic_hero"} {
		if !slices.Contains(NocturneKingdomIDs, id) {
			t.Errorf("NocturneKingdomIDs missing %q", id)
		}
	}
	for _, id := range []string{"hermit", "poor_house", "hunting_grounds"} {
		if !slices.Contains(DarkAgeKingdomIDs, id) {
			t.Errorf("DarkAgeKingdomIDs missing %q", id)
		}
	}
	for _, id := range []string{"dame_anna", "hovel", "spoils", "abandoned_mine"} {
		if slices.Contains(DarkAgeKingdomIDs, id) {
			t.Errorf("DarkAgeKingdomIDs must exclude %q", id)
		}
	}
}
