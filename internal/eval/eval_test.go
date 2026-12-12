package eval

import (
	"math"
	"math/rand"
	"testing"

	"github.com/simeonsteward/dominion_simulator/internal/core"
)

// ownedPlayer builds a player whose owned totals (Player.Cards, the
// composition basis for every feature) are exactly cards.
func ownedPlayer(cards map[string]int) *core.Player {
	return &core.Player{Cards: cards}
}

func copyCards(cards map[string]int) map[string]int {
	out := make(map[string]int, len(cards))
	for id, n := range cards {
		out[id] = n
	}
	return out
}

func startingCards() map[string]int {
	return map[string]int{"copper": 7, "estate": 3}
}

func almost(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("%s = %v, want %v", name, got, want)
	}
}

func TestFeaturesExactValues(t *testing.T) {
	p := ownedPlayer(map[string]int{"copper": 7, "estate": 3, "village": 2, "gold": 1})
	p.Coffers, p.Villagers, p.Favors, p.Potions, p.Debt = 2, 1, 3, 1, 2
	p.Coins, p.TurnNumber = 4, 5

	o := ownedPlayer(map[string]int{"copper": 7, "estate": 3, "smithy": 2, "silver": 1})
	o.Debt = 1
	o.Coins, o.TurnNumber = 1, 3

	f := Extract(p, o, nil)
	almost(t, "ScoreDiff", f.ScoreDiff, 0)       // 3 estate VP each
	almost(t, "DeckCoinDiff", f.DeckCoinDiff, 1) // (7+3) - (7+2)
	almost(t, "DeckSizeDiff", f.DeckSizeDiff, 0) // 13 - 13
	almost(t, "ActionDensityDiff", f.ActionDensityDiff, 0)
	almost(t, "TerminalDensityDiff", f.TerminalDensityDiff, -2.0/13.0)
	almost(t, "AvgCardCostDiff", f.AvgCardCostDiff, 1.0/13.0) // 18/13 - 17/13
	almost(t, "CoinsNowDiff", f.CoinsNowDiff, 3)
	almost(t, "ResourcesDiff", f.ResourcesDiff, 6) // (2+1+3+1-2) - (0+0+0+0-1)
	almost(t, "ProvinceDiff", f.ProvinceDiff, 0)
	almost(t, "EmptyPiles", f.EmptyPiles, 0) // nil kingdom
	almost(t, "TurnDiff", f.TurnDiff, 2)
	almost(t, "DistinctNamesDiff", f.DistinctNamesDiff, 0)
}

func TestEmptyBoardNeutrality(t *testing.T) {
	// Two freshly initialized players with identical decks tie exactly.
	k := core.NewKingdom(2)
	p1 := core.NewPlayer("p1", &core.PlayerPriorities{}, rand.New(rand.NewSource(1)))
	p2 := core.NewPlayer("p2", &core.PlayerPriorities{}, rand.New(rand.NewSource(2)))
	if err := p1.Initialize(k); err != nil {
		t.Fatalf("p1.Initialize: %v", err)
	}
	if err := p2.Initialize(k); err != nil {
		t.Fatalf("p2.Initialize: %v", err)
	}
	if got := Evaluate(p1, p2, k); got != 0 {
		t.Fatalf("Evaluate(fresh vs fresh) = %v, want 0", got)
	}

	// Equal hand-built decks, and equal zero-value players, are neutral too.
	if got := Evaluate(ownedPlayer(startingCards()), ownedPlayer(startingCards()), nil); got != 0 {
		t.Fatalf("Evaluate(equal decks) = %v, want 0", got)
	}
	if got := Evaluate(&core.Player{}, &core.Player{}, nil); got != 0 {
		t.Fatalf("Evaluate(zero players) = %v, want 0", got)
	}
	if got := Evaluate(nil, nil, nil); got != 0 {
		t.Fatalf("Evaluate(nil, nil) = %v, want 0", got)
	}
}

func TestAntisymmetry(t *testing.T) {
	p := ownedPlayer(map[string]int{"province": 1, "estate": 2, "copper": 7, "gold": 2, "smithy": 1})
	p.Coffers, p.Favors, p.Debt = 1, 2, 1
	p.Coins, p.TurnNumber = 3, 6

	o := ownedPlayer(map[string]int{"duchy": 1, "estate": 2, "copper": 7, "village": 2})
	o.Villagers, o.Potions = 2, 1
	o.Coins, o.TurnNumber = 1, 4

	k := core.NewKingdom(2)
	k.Supply["copper"].Count = 0
	k.Supply["silver"].Count = 0
	k.OrderedQueues["knights"] = []string{} // empty queue tombstone

	forward := Evaluate(p, o, k)
	backward := Evaluate(o, p, k)
	almost(t, "Evaluate antisymmetry", backward, -forward)
	if forward == 0 {
		t.Fatal("test fixture is symmetric; forward eval unexpectedly 0")
	}

	f := Extract(p, o, k)
	b := Extract(o, p, k)
	negated := []struct {
		name     string
		forward  float64
		backward float64
	}{
		{"ScoreDiff", f.ScoreDiff, b.ScoreDiff},
		{"DeckCoinDiff", f.DeckCoinDiff, b.DeckCoinDiff},
		{"DeckSizeDiff", f.DeckSizeDiff, b.DeckSizeDiff},
		{"ActionDensityDiff", f.ActionDensityDiff, b.ActionDensityDiff},
		{"TerminalDensityDiff", f.TerminalDensityDiff, b.TerminalDensityDiff},
		{"AvgCardCostDiff", f.AvgCardCostDiff, b.AvgCardCostDiff},
		{"CoinsNowDiff", f.CoinsNowDiff, b.CoinsNowDiff},
		{"ResourcesDiff", f.ResourcesDiff, b.ResourcesDiff},
		{"ProvinceDiff", f.ProvinceDiff, b.ProvinceDiff},
		{"TurnDiff", f.TurnDiff, b.TurnDiff},
		{"DistinctNamesDiff", f.DistinctNamesDiff, b.DistinctNamesDiff},
	}
	for _, tc := range negated {
		almost(t, tc.name+" antisymmetry", tc.backward, -tc.forward)
	}
	// EmptyPiles is global context: unchanged by swapping, and 3 here
	// (copper + silver piles plus the empty knights queue).
	almost(t, "EmptyPiles forward", f.EmptyPiles, 3)
	almost(t, "EmptyPiles backward", b.EmptyPiles, 3)
}

func TestEmptyPilesExcludedFromEvaluate(t *testing.T) {
	p := ownedPlayer(map[string]int{"province": 1, "estate": 2, "copper": 7})
	o := ownedPlayer(map[string]int{"duchy": 1, "estate": 2, "copper": 7})

	withEmpty := core.NewKingdom(2)
	withEmpty.Supply["copper"].Count = 0
	withEmpty.Supply["gold"].Count = 0
	withEmpty.OrderedQueues["ruins"] = []string{}
	full := core.NewKingdom(2)

	almost(t, "EmptyPiles", Extract(p, o, withEmpty).EmptyPiles, 3)
	almost(t, "Evaluate ignores EmptyPiles", Evaluate(p, o, withEmpty), Evaluate(p, o, full))
}

func TestProvinceAdvantage(t *testing.T) {
	p := ownedPlayer(map[string]int{"province": 1, "estate": 2, "copper": 7})
	o := ownedPlayer(map[string]int{"duchy": 1, "estate": 2, "copper": 7})

	f := Extract(p, o, nil)
	almost(t, "ScoreDiff", f.ScoreDiff, 3) // province 6VP vs duchy 3VP
	almost(t, "ProvinceDiff", f.ProvinceDiff, 1)
	// Calibrated weights: 3*weightScore + 1*weightProvince
	// + (12/10-9/10)*weightAvgCardCost.
	almost(t, "Evaluate", Evaluate(p, o, nil), 0.9765031873340428)
	if Evaluate(p, o, nil) <= 0 {
		t.Fatal("province deck should evaluate above duchy deck")
	}
}

func TestGoldRichDeckBeatsCopperDeck(t *testing.T) {
	p := ownedPlayer(map[string]int{"gold": 5, "copper": 5, "estate": 3})
	o := ownedPlayer(map[string]int{"copper": 10, "estate": 3})

	f := Extract(p, o, nil)
	almost(t, "DeckCoinDiff", f.DeckCoinDiff, 10) // (15+5) - 10
	almost(t, "ScoreDiff", f.ScoreDiff, 0)
	if got := Evaluate(p, o, nil); got <= 0 {
		t.Fatalf("gold-rich deck Evaluate = %v, want > 0", got)
	}
	if got := Evaluate(o, p, nil); got >= 0 {
		t.Fatalf("copper deck Evaluate = %v, want < 0", got)
	}
}

func TestDebtPenaltyAndTokenCredit(t *testing.T) {
	mk := func() *core.Player { return ownedPlayer(startingCards()) }

	inDebt, clean := mk(), mk()
	inDebt.Debt = 3
	almost(t, "ResourcesDiff (debt)", Extract(inDebt, clean, nil).ResourcesDiff, -3)
	almost(t, "Evaluate (debt)", Evaluate(inDebt, clean, nil), -0.445709422131101)
	if Evaluate(inDebt, clean, nil) >= 0 {
		t.Fatal("debt should evaluate below an otherwise identical deck")
	}

	withCoffers, plain := mk(), mk()
	withCoffers.Coffers = 2
	almost(t, "Evaluate (coffers)", Evaluate(withCoffers, plain, nil), 0.2971396147540673)
}

func TestTurnDiffPenalty(t *testing.T) {
	p, o := ownedPlayer(startingCards()), ownedPlayer(startingCards())
	p.TurnNumber, o.TurnNumber = 7, 5
	almost(t, "TurnDiff", Extract(p, o, nil).TurnDiff, 2)
	almost(t, "Evaluate", Evaluate(p, o, nil), -0.33374039481815365)
}

func TestVillageDensityBeatsTerminalDensity(t *testing.T) {
	// Same size, same action count, same coin and VP; only the action
	// quality differs: Village (non-terminal) vs Smithy (terminal).
	p := ownedPlayer(map[string]int{"village": 4, "copper": 7, "estate": 3})
	o := ownedPlayer(map[string]int{"smithy": 4, "copper": 7, "estate": 3})

	f := Extract(p, o, nil)
	almost(t, "ActionDensityDiff", f.ActionDensityDiff, 0)
	almost(t, "TerminalDensityDiff", f.TerminalDensityDiff, -4.0/14.0)
	if got := Evaluate(p, o, nil); got <= 0 {
		t.Fatalf("village deck Evaluate = %v, want > 0 over smithy deck", got)
	}
}

func TestNilSafety(t *testing.T) {
	if got := Extract(nil, nil, nil); got != (Features{}) {
		t.Fatalf("Extract(nil, nil, nil) = %+v, want zero Features", got)
	}

	p := ownedPlayer(startingCards())
	f := Extract(p, nil, nil)
	almost(t, "ScoreDiff vs nil", f.ScoreDiff, 3)
	almost(t, "DeckCoinDiff vs nil", f.DeckCoinDiff, 7)
	almost(t, "DeckSizeDiff vs nil", f.DeckSizeDiff, 10)
	if got := Evaluate(p, nil, nil); got <= 0 {
		t.Fatalf("Evaluate(p, nil) = %v, want > 0 for a starting deck vs empty", got)
	}
	if got := Evaluate(nil, p, nil); got >= 0 {
		t.Fatalf("Evaluate(nil, p) = %v, want < 0", got)
	}
	// Antisymmetry extends to nil players via the empty-player substitute.
	almost(t, "nil antisymmetry", Evaluate(nil, p, nil), -Evaluate(p, nil, nil))

	// Zero-value players (nil maps/slices everywhere) must not panic and
	// must produce finite values.
	z := &core.Player{Name: "zero"}
	got := Evaluate(z, p, core.NewKingdom(2))
	if math.IsNaN(got) || math.IsInf(got, 0) {
		t.Fatalf("Evaluate(zero player) = %v, want finite", got)
	}
	Extract(z, nil, nil)
}

func TestUnknownCardIDsAreSafe(t *testing.T) {
	// zz_* IDs are registered only inside package core's tests; here they
	// are unknown. Composition must not panic (core VP/TotalCoinInDeck
	// would, via MustCard), unknowns count toward size/distinct only.
	p := ownedPlayer(map[string]int{"copper": 7, "estate": 3, "zz_test_unknown": 5})
	o := ownedPlayer(startingCards())

	f := Extract(p, o, nil)
	almost(t, "ScoreDiff", f.ScoreDiff, 0)
	almost(t, "DeckSizeDiff", f.DeckSizeDiff, 5)
	almost(t, "DistinctNamesDiff", f.DistinctNamesDiff, 1)
	almost(t, "DeckCoinDiff", f.DeckCoinDiff, 0)
	// Calibrated weights: weightDeckSize*5 + weightAvgCardCost*(6/15-6/10)
	// + weightDistinctNames*1.
	almost(t, "Evaluate", Evaluate(p, o, nil), -0.6015177172419689)
}

func TestUnknownIDsWithVineyardDoNotPanic(t *testing.T) {
	// Vineyard's Points hook iterates the whole Cards map through
	// MustCard, so the fallback must sanitize before calling it. With
	// no Action cards, Vineyard is worth 0 and the scores tie.
	p := ownedPlayer(map[string]int{"vineyard": 1, "estate": 3, "zz_test_unknown": 3})
	o := ownedPlayer(map[string]int{"estate": 3})
	almost(t, "ScoreDiff", Extract(p, o, nil).ScoreDiff, 0)
	if got := Evaluate(p, o, nil); math.IsNaN(got) || math.IsInf(got, 0) {
		t.Fatalf("Evaluate = %v, want finite", got)
	}
}

func TestDeckOrderAndHandDoNotAffectFeatures(t *testing.T) {
	// Fairness contract: features come from owned totals and public
	// numeric fields, never from draw-pile order or hand contents.
	// Same Cards but different Deck slices and Hand maps must extract
	// identically.
	cards := map[string]int{"copper": 7, "estate": 3, "gold": 2}

	p1 := ownedPlayer(copyCards(cards))
	p1.Deck = []string{"gold", "copper", "estate", "gold", "copper"}
	p1.Hand = map[string]int{}

	p2 := ownedPlayer(copyCards(cards))
	p2.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "estate", "estate", "estate"}
	p2.Hand = map[string]int{"gold": 2}

	o := ownedPlayer(startingCards())
	f1, f2 := Extract(p1, o, nil), Extract(p2, o, nil)
	if f1 != f2 {
		t.Fatalf("deck order/hand changed features:\n p1=%+v\n p2=%+v", f1, f2)
	}
	if e1, e2 := Evaluate(p1, o, nil), Evaluate(p2, o, nil); e1 != e2 {
		t.Fatalf("deck order/hand changed eval: %v vs %v", e1, e2)
	}
}

func TestWinProb(t *testing.T) {
	if got := WinProb(0); got != 0.5 {
		t.Fatalf("WinProb(0) = %v, want 0.5", got)
	}
	// WinProbScale=1.0 after calibration: WinProb(6) = logistic(6).
	almost(t, "WinProb(6)", WinProb(6), 0.9975273768433653)
	almost(t, "WinProb(-6)", WinProb(-6), 0.002472623156634774)

	// Monotonicity and bounds over a wide sweep, extremes included.
	xs := []float64{-1e9, -100, -60, -12, -6, -1, 0, 1, 6, 12, 60, 100, 1e9}
	prev := math.Inf(-1)
	for _, x := range xs {
		pr := WinProb(x)
		if math.IsNaN(pr) || pr < 0 || pr > 1 {
			t.Fatalf("WinProb(%v) = %v, want probability in [0,1]", x, pr)
		}
		if pr < prev {
			t.Fatalf("WinProb not monotonic: WinProb(%v)=%v < previous %v", x, pr, prev)
		}
		prev = pr
	}
	for _, x := range []float64{1, 6, 20, 100} {
		almost(t, "WinProb symmetry", WinProb(-x), 1-WinProb(x))
	}
	if got := WinProb(math.Inf(1)); got != 1 {
		t.Fatalf("WinProb(+Inf) = %v, want 1", got)
	}
	if got := WinProb(math.Inf(-1)); got != 0 {
		t.Fatalf("WinProb(-Inf) = %v, want 0", got)
	}
}
