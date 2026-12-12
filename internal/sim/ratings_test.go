package sim

import (
	"math"
	"testing"
)

func mustFinitePositive(t *testing.T, ratings Ratings, names ...string) {
	t.Helper()
	for _, name := range names {
		v, ok := ratings[name]
		if !ok {
			t.Fatalf("rating for %q missing from %v", name, ratings)
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			t.Fatalf("rating for %q is not finite: %v", name, v)
		}
		if v <= 0 {
			t.Fatalf("rating for %q must be > 0, got %v", name, v)
		}
	}
}

func TestBradleyTerryTransitiveOrder(t *testing.T) {
	// A beats B, A beats C, B beats C; ties included so the half-win
	// handling is exercised. Summaries are from AName's perspective.
	results := []MatchResult{
		{AName: "A", BName: "B", Summary: Summary{Wins: 80, Ties: 10, Losses: 10}},
		{AName: "A", BName: "C", Summary: Summary{Wins: 90, Ties: 0, Losses: 10}},
		{AName: "B", BName: "C", Summary: Summary{Wins: 70, Ties: 10, Losses: 20}},
	}
	ratings := BradleyTerry(results)
	mustFinitePositive(t, ratings, "A", "B", "C")
	if !(ratings["A"] > ratings["B"] && ratings["B"] > ratings["C"]) {
		t.Fatalf("expected transitive order A > B > C, got %v", ratings)
	}
	// Sum-to-n normalization.
	sum := ratings["A"] + ratings["B"] + ratings["C"]
	if math.Abs(sum-3) > 1e-9 {
		t.Fatalf("expected ratings to sum to 3, got %v (%v)", sum, ratings)
	}
}

func TestBradleyTerryUndefeatedAndWinless(t *testing.T) {
	// A undefeated, C winless, B in the middle.
	results := []MatchResult{
		{AName: "A", BName: "B", Summary: Summary{Wins: 100, Losses: 0}},
		{AName: "A", BName: "C", Summary: Summary{Wins: 100, Losses: 0}},
		{AName: "B", BName: "C", Summary: Summary{Wins: 100, Losses: 0}},
	}
	ratings := BradleyTerry(results)
	// Prior smoothing keeps both extremes finite and positive.
	mustFinitePositive(t, ratings, "A", "B", "C")
	if !(ratings["A"] > ratings["B"] && ratings["B"] > ratings["C"]) {
		t.Fatalf("expected A > B > C, got %v", ratings)
	}
	if ratings["C"] <= 0 {
		t.Fatalf("winless player must have a finite rating > 0, got %v", ratings["C"])
	}
}

func TestBradleyTerryAllTiesEqual(t *testing.T) {
	// Ties count as half-wins on both sides, so an all-tie match-up
	// must rate both players equally (at the average, with n=2).
	results := []MatchResult{
		{AName: "A", BName: "B", Summary: Summary{Ties: 50}},
	}
	ratings := BradleyTerry(results)
	mustFinitePositive(t, ratings, "A", "B")
	if math.Abs(ratings["A"]-ratings["B"]) > 1e-9 {
		t.Fatalf("expected equal ratings for all ties, got %v", ratings)
	}
	if math.Abs(ratings["A"]-1) > 1e-9 {
		t.Fatalf("expected rating 1.0 (field average) for all ties, got %v", ratings)
	}
}

func TestBradleyTerryMissingPairing(t *testing.T) {
	// A vs C never played; this must not produce NaN or Inf.
	results := []MatchResult{
		{AName: "A", BName: "B", Summary: Summary{Wins: 60, Ties: 5, Losses: 35}},
		{AName: "B", BName: "C", Summary: Summary{Wins: 55, Ties: 5, Losses: 40}},
	}
	ratings := BradleyTerry(results)
	mustFinitePositive(t, ratings, "A", "B", "C")
	sum := ratings["A"] + ratings["B"] + ratings["C"]
	if math.Abs(sum-3) > 1e-9 {
		t.Fatalf("expected ratings to sum to 3, got %v (%v)", sum, ratings)
	}
	// Order is still transitive through B.
	if !(ratings["A"] > ratings["B"] && ratings["B"] > ratings["C"]) {
		t.Fatalf("expected A > B > C via the played pairs, got %v", ratings)
	}
}

func TestBradleyTerryEmpty(t *testing.T) {
	for _, results := range [][]MatchResult{nil, {}} {
		ratings := BradleyTerry(results)
		if len(ratings) != 0 {
			t.Fatalf("expected empty ratings for no matches, got %v", ratings)
		}
	}
}

func TestBradleyTerryDeterminism(t *testing.T) {
	results := []MatchResult{
		{AName: "A", BName: "B", Summary: Summary{Wins: 80, Ties: 10, Losses: 10}},
		{AName: "A", BName: "C", Summary: Summary{Wins: 90, Ties: 0, Losses: 10}},
		{AName: "B", BName: "C", Summary: Summary{Wins: 70, Ties: 10, Losses: 20}},
		{AName: "C", BName: "A", Summary: Summary{Wins: 5, Ties: 5, Losses: 90}},
	}
	first := BradleyTerry(results)
	second := BradleyTerry(results)
	if len(first) != len(second) {
		t.Fatalf("rating counts differ: %v vs %v", first, second)
	}
	for name, want := range first {
		if got := second[name]; got != want {
			t.Fatalf("rating for %q differs between runs: %v vs %v", name, want, got)
		}
	}
	// Input order must not matter either: names are sorted internally
	// and aggregation of integer/half counts is exact.
	reordered := []MatchResult{results[2], results[3], results[0], results[1]}
	third := BradleyTerry(reordered)
	for name, want := range first {
		if got := third[name]; got != want {
			t.Fatalf("rating for %q depends on input order: %v vs %v", name, want, got)
		}
	}
}
