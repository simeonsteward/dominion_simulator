package autostrategy

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/simeonsteward/dominion_simulator/internal/core"
)

func cc(cardID string) core.CardCondition {
	return core.CardCondition{CardID: cardID, Condition: trueCondition()}
}

// testBaseline is a big-money-ish strategy with action play and
// discard/trash lists populated, used across the mutation/evolution
// tests.
func testBaseline() *core.PlayerPriorities {
	return &core.PlayerPriorities{
		Name:                 "bigmoney",
		BuyPriority:          []core.CardCondition{cc("province"), cc("gold"), cc("silver")},
		ActionPlayPriority:   []core.CardCondition{cc("village"), cc("smithy")},
		TreasurePlayPriority: []core.CardCondition{cc("gold"), cc("silver"), cc("copper")},
		DiscardPriority:      []core.CardCondition{cc("estate"), cc("copper")},
		TrashPriority:        []core.CardCondition{cc("curse"), cc("estate"), cc("copper")},
	}
}

var testPool = []string{"province", "gold", "silver", "village", "smithy", "copper", "estate"}

// snapshotPriorities renders every priority list's card IDs (in order),
// the mode/amount choices, SpendFavors, and the name, for equality
// comparisons.
func snapshotPriorities(p *core.PlayerPriorities) string {
	var b strings.Builder
	fmt.Fprintf(&b, "name=%s favors=%v;", p.Name, p.SpendFavors)
	for _, l := range cardConditionLists(p) {
		for _, entry := range *l.list {
			b.WriteString(entry.CardID)
			b.WriteByte(',')
		}
		b.WriteByte(';')
	}
	for _, m := range p.ModePriority {
		fmt.Fprintf(&b, "mode:%s=%s;", m.CardID, m.Mode)
	}
	for _, a := range p.AmountPriority {
		fmt.Fprintf(&b, "amount:%s=%d;", a.CardID, a.Amount)
	}
	return b.String()
}

func TestClonePrioritiesIndependence(t *testing.T) {
	orig := testBaseline()
	orig.ModePriority = []core.ModeChoice{{CardCondition: cc("village"), Mode: "plus_card"}}
	orig.AmountPriority = []core.AmountChoice{{CardCondition: cc("smithy"), Amount: 2}}
	before := snapshotPriorities(orig)

	clone := ClonePriorities(orig)
	if clone == nil {
		t.Fatal("ClonePriorities returned nil for non-nil input")
	}

	// Hammer the clone: direct edits plus many mutations.
	clone.BuyPriority[0].CardID = "duchy"
	clone.ModePriority[0].Mode = "changed"
	clone.AmountPriority[0].Amount = 99
	rng := rand.New(rand.NewSource(99))
	modes := map[string][]string{"village": {"plus_card", "plus_action"}}
	for i := 0; i < 200; i++ {
		Mutate(rng, clone, testPool, modes)
	}

	if after := snapshotPriorities(orig); after != before {
		t.Fatalf("mutating clone affected original:\nbefore: %s\nafter:  %s", before, after)
	}
	if ClonePriorities(nil) != nil {
		t.Fatal("ClonePriorities(nil) should be nil")
	}
}

func TestConditionHelpers(t *testing.T) {
	p := core.NewPlayer("t", nil, nil)
	p.Cards["gold"] = 2
	p.Cards["silver"] = 1

	if !trueCondition()(p, nil, nil) {
		t.Error("trueCondition should be true")
	}
	if neverTrueCondition()(p, nil, nil) {
		t.Error("neverTrueCondition should be false")
	}
	if !countInDeckAtLeast("gold", 2)(p, nil, nil) {
		t.Error("countInDeckAtLeast(gold,2) with 2 gold should be true")
	}
	if countInDeckAtLeast("gold", 3)(p, nil, nil) {
		t.Error("countInDeckAtLeast(gold,3) with 2 gold should be false")
	}
	if !countInDeckIsZero("province")(p, nil, nil) {
		t.Error("countInDeckIsZero(province) with 0 provinces should be true")
	}
	if countInDeckIsZero("gold")(p, nil, nil) {
		t.Error("countInDeckIsZero(gold) with 2 gold should be false")
	}
	// 2 gold ($3 each) + 1 silver ($2) = $8 of coin in deck.
	if !coinTotalInDeckAtLeast(8)(p, nil, nil) {
		t.Error("coinTotalInDeckAtLeast(8) with $8 in deck should be true")
	}
	if coinTotalInDeckAtLeast(9)(p, nil, nil) {
		t.Error("coinTotalInDeckAtLeast(9) with $8 in deck should be false")
	}
	// Nil players satisfy nothing (and must not panic).
	if countInDeckAtLeast("gold", 0)(nil, nil, nil) || countInDeckIsZero("gold")(nil, nil, nil) || coinTotalInDeckAtLeast(0)(nil, nil, nil) {
		t.Error("count/coin conditions on a nil player should be false")
	}
}

func TestMutateChangesAndCoreInvariants(t *testing.T) {
	baseline := testBaseline()
	baselineSnapshot := snapshotPriorities(baseline)
	modes := map[string][]string{
		"village": {"plus_card", "plus_action"},
		"smithy":  {"draw"},
	}
	rng := rand.New(rand.NewSource(7))
	changed := 0
	modeSeen := false
	for trial := 0; trial < 300; trial++ {
		clone := ClonePriorities(baseline)
		Mutate(rng, clone, testPool, modes)
		// Core lists must never be emptied by mutation.
		if len(clone.BuyPriority) == 0 || len(clone.ActionPlayPriority) == 0 || len(clone.TreasurePlayPriority) == 0 {
			t.Fatalf("trial %d: core list emptied: buy=%d action=%d treasure=%d",
				trial, len(clone.BuyPriority), len(clone.ActionPlayPriority), len(clone.TreasurePlayPriority))
		}
		for _, m := range clone.ModePriority {
			if m.CardID == "village" && (m.Mode == "plus_card" || m.Mode == "plus_action") {
				modeSeen = true
			}
		}
		if snapshotPriorities(clone) != baselineSnapshot {
			changed++
		}
	}
	if changed == 0 {
		t.Fatal("Mutate never changed anything over 300 trials")
	}
	if !modeSeen {
		t.Fatal("mode mutator never produced a village mode entry over 300 trials")
	}
	// The baseline passed through Clone+Mutate cycles must be untouched.
	if snapshotPriorities(baseline) != baselineSnapshot {
		t.Fatal("baseline was modified through clones")
	}
}

func TestMutateEmptyPriorities(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	p := &core.PlayerPriorities{}
	for i := 0; i < 50; i++ {
		Mutate(rng, p, testPool, nil) // must not panic on empty lists
	}
	// Nil-safety of the exported operators.
	Mutate(rng, nil, testPool, nil)
	Mutate(nil, p, testPool, nil)
}

func equalCardIDs(a, b []core.CardCondition) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].CardID != b[i].CardID {
			return false
		}
	}
	return true
}

func TestCrossoverPicksFromParents(t *testing.T) {
	a := &core.PlayerPriorities{
		Name:               "a",
		BuyPriority:        []core.CardCondition{cc("province")},
		ActionPlayPriority: []core.CardCondition{cc("village")},
		ModePriority:       []core.ModeChoice{{CardCondition: cc("village"), Mode: "plus_card"}},
	}
	b := &core.PlayerPriorities{
		Name:               "b",
		SpendFavors:        true,
		BuyPriority:        []core.CardCondition{cc("gold"), cc("silver")},
		ActionPlayPriority: []core.CardCondition{cc("smithy")},
		ModePriority:       []core.ModeChoice{{CardCondition: cc("village"), Mode: "plus_action"}},
	}
	rng := rand.New(rand.NewSource(11))
	sawABuy, sawBBuy := false, false
	for trial := 0; trial < 200; trial++ {
		child := Crossover(rng, a, b)
		if equalCardIDs(child.BuyPriority, a.BuyPriority) {
			sawABuy = true
		} else if equalCardIDs(child.BuyPriority, b.BuyPriority) {
			sawBBuy = true
		} else {
			t.Fatalf("trial %d: child BuyPriority matches neither parent", trial)
		}
		if !equalCardIDs(child.ActionPlayPriority, a.ActionPlayPriority) && !equalCardIDs(child.ActionPlayPriority, b.ActionPlayPriority) {
			t.Fatalf("trial %d: child ActionPlayPriority matches neither parent", trial)
		}
		if len(child.ModePriority) != 1 || (child.ModePriority[0].Mode != "plus_card" && child.ModePriority[0].Mode != "plus_action") {
			t.Fatalf("trial %d: child ModePriority = %+v, want one parent's village mode", trial, child.ModePriority)
		}
		if child.Name != "a" && child.Name != "b" {
			t.Fatalf("trial %d: child Name = %q, want a parent name", trial, child.Name)
		}
		// Child lists are clones: editing the child must not reach parents.
		if len(child.BuyPriority) > 0 {
			child.BuyPriority[0].CardID = "mutated"
		}
	}
	if !sawABuy || !sawBBuy {
		t.Fatalf("crossover never picked one parent's buy list (sawA=%v sawB=%v)", sawABuy, sawBBuy)
	}
	if a.BuyPriority[0].CardID != "province" || b.BuyPriority[0].CardID != "gold" {
		t.Fatal("crossover child aliased a parent's slice")
	}
	// Nil parents.
	if Crossover(rng, nil, nil) != nil {
		t.Fatal("Crossover(nil, nil) should be nil")
	}
	if got := Crossover(rng, nil, b); got == nil || got.Name != "b" || !equalCardIDs(got.BuyPriority, b.BuyPriority) {
		t.Fatal("Crossover(nil, b) should clone b")
	}
}

func TestDerivePool(t *testing.T) {
	baseline := testBaseline()
	baseline.ModePriority = []core.ModeChoice{{CardCondition: cc("market"), Mode: "x"}}
	pool := derivePool(baseline)
	seen := map[string]bool{}
	for _, id := range pool {
		if seen[id] {
			t.Fatalf("derivePool returned duplicate %q", id)
		}
		seen[id] = true
	}
	for _, want := range []string{"province", "gold", "silver", "village", "smithy", "copper", "estate", "curse", "market"} {
		if !seen[want] {
			t.Errorf("derivePool missing %q (pool=%v)", want, pool)
		}
	}
}

func TestEvolveSmokeDeterministic(t *testing.T) {
	baseline := testBaseline()
	before := snapshotPriorities(baseline)
	cfg := EvolveConfig{
		Seed:          42,
		Baseline:      baseline,
		Population:    4,
		Generations:   2,
		TrialsPerGame: 20,
		Pool:          []string{"province", "gold", "silver", "village", "smithy"},
	}

	run1 := EvolveWithConfig(cfg)
	run2 := EvolveWithConfig(cfg)

	if len(run1) != 4 {
		t.Fatalf("EvolveWithConfig returned %d candidates, want 4", len(run1))
	}
	for i, c := range run1 {
		if c.Priorities == nil {
			t.Fatalf("candidate %d has nil Priorities", i)
		}
		if c.Name != baseline.Name {
			t.Errorf("candidate %d Name = %q, want baseline name %q", i, c.Name, baseline.Name)
		}
		if i > 0 && run1[i-1].Score < c.Score {
			t.Errorf("candidates not sorted descending: [%d]=%v < [%d]=%v", i-1, run1[i-1].Score, i, c.Score)
		}
		if run2[i].Score != c.Score || run2[i].Name != c.Name {
			t.Errorf("same-seed rerun differs at candidate %d: (%v,%q) vs (%v,%q)",
				i, c.Score, c.Name, run2[i].Score, run2[i].Name)
		}
	}
	if snapshotPriorities(baseline) != before {
		t.Fatal("EvolveWithConfig modified the baseline")
	}
}

func TestEvolveNilAndDefaults(t *testing.T) {
	if got := Evolve(1, nil, 4, 2); got != nil {
		t.Fatalf("Evolve with nil baseline = %v, want nil", got)
	}
	if got := EvolveWithConfig(EvolveConfig{Baseline: nil}); got != nil {
		t.Fatalf("EvolveWithConfig with nil baseline = %v, want nil", got)
	}
	// Generations <= 0 defaults to a single generation.
	got := EvolveWithConfig(EvolveConfig{
		Seed:          5,
		Baseline:      testBaseline(),
		Population:    2,
		TrialsPerGame: 5,
	})
	if len(got) != 2 {
		t.Fatalf("default-generations run returned %d candidates, want 2", len(got))
	}
}

func TestEvolveLegacySignature(t *testing.T) {
	got := Evolve(9, testBaseline(), 2, 1)
	if len(got) != 2 {
		t.Fatalf("legacy Evolve returned %d candidates, want 2", len(got))
	}
	if got[0].Score < got[1].Score {
		t.Fatal("legacy Evolve candidates not sorted descending")
	}
}
