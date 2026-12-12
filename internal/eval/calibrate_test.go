package eval

import (
	"math"
	"os"
	"strconv"
	"testing"
)

// Dataset generation determinism (same seeds -> same rows) and
// antisymmetry of the augmented swapped twins. Uses 6 games per
// generation to stay fast; strategy files are resolved by walking
// parents to the repo root (internal/strategy resolveStrategyPath).
func TestGenerateCalibrationDatasetDeterministicAndAntisymmetric(t *testing.T) {
	rows1, stats1, err := GenerateCalibrationDataset(0, 6)
	if err != nil {
		t.Fatalf("GenerateCalibrationDataset: %v", err)
	}
	rows2, stats2, err := GenerateCalibrationDataset(0, 6)
	if err != nil {
		t.Fatalf("GenerateCalibrationDataset (2nd): %v", err)
	}
	if len(rows1) != len(rows2) {
		t.Fatalf("row count differs between runs: %d vs %d", len(rows1), len(rows2))
	}
	if stats1 != stats2 {
		t.Fatalf("stats differ between runs: %+v vs %+v", stats1, stats2)
	}
	for i := range rows1 {
		if rows1[i] != rows2[i] {
			t.Fatalf("row %d differs between runs:\n %+v\n %+v", i, rows1[i], rows2[i])
		}
		if rows1[i].Label < 0 || rows1[i].Label > 1 {
			t.Fatalf("row %d label %v outside [0,1]", i, rows1[i].Label)
		}
	}
	if stats1.Games != 6 || len(rows1) == 0 {
		t.Fatalf("stats = %+v rows=%d, want 6 games and rows", stats1, len(rows1))
	}
	if stats1.AugmentedRows != len(rows1) || stats1.OriginalRows*2 != len(rows1) {
		t.Fatalf("augmentation counts: %+v rows=%d", stats1, len(rows1))
	}

	// Rows are (original, swapped) pairs in order.
	for i := 0; i+1 < len(rows1); i += 2 {
		orig, twin := rows1[i], rows1[i+1]
		if orig.Swapped || !twin.Swapped {
			t.Fatalf("rows %d/%d swapped flags = %v/%v, want false/true", i, i+1, orig.Swapped, twin.Swapped)
		}
		if orig.GameSeed != twin.GameSeed || orig.GameIndex != twin.GameIndex {
			t.Fatalf("twin game identity mismatch: %+v vs %+v", orig, twin)
		}
		if math.Abs(orig.Label+twin.Label-1) > 1e-12 {
			t.Fatalf("twin labels %v + %v != 1", orig.Label, twin.Label)
		}
		if splitForGameSeed(orig.GameSeed) != splitForGameSeed(twin.GameSeed) {
			t.Fatalf("twins in different splits (seed %d)", orig.GameSeed)
		}
		for j := 0; j < numDiffFeatures; j++ {
			if math.Abs(twin.Vector[j]+orig.Vector[j]) > 1e-9 {
				t.Fatalf("row %d feature %s antisymmetry: orig %v twin %v",
					i, DiffFeatureNames[j], orig.Vector[j], twin.Vector[j])
			}
		}
		if math.Abs(twin.Features.EmptyPiles-orig.Features.EmptyPiles) > 1e-12 {
			t.Fatalf("EmptyPiles is global and must match twins: %v vs %v",
				orig.Features.EmptyPiles, twin.Features.EmptyPiles)
		}
		if math.Abs(twin.HeuristicScore+orig.HeuristicScore) > 1e-9 {
			t.Fatalf("heuristic antisymmetry: %v vs %v", orig.HeuristicScore, twin.HeuristicScore)
		}
	}
}

func TestFitLogisticSyntheticSeparable(t *testing.T) {
	var rows []CalibrationRow
	for k := 0; k < 20; k++ {
		rows = append(rows, CalibrationRow{Vector: [numDiffFeatures]float64{2}, Label: 1})
		rows = append(rows, CalibrationRow{Vector: [numDiffFeatures]float64{-2}, Label: 0})
	}
	scales := featureScales(rows)
	if scales[0] != 2 {
		t.Fatalf("feature 0 scale = %v, want RMS 2", scales[0])
	}
	if scales[1] != 1 {
		t.Fatalf("constant feature scale = %v, want fallback 1", scales[1])
	}
	coef := fitLogistic(rows, scales)
	if coef[0] <= 0 {
		t.Fatalf("signal coefficient = %v, want > 0", coef[0])
	}
	if coef[1] != 0 {
		t.Fatalf("constant-feature coefficient = %v, want 0", coef[1])
	}
	raw := rawWeights(coef, scales)
	if raw[0] <= 0 {
		t.Fatalf("raw signal weight = %v, want > 0", raw[0])
	}
	pos := CalibrationRow{Vector: [numDiffFeatures]float64{2}, Label: 1}
	neg := CalibrationRow{Vector: [numDiffFeatures]float64{-2}, Label: 0}
	if p := fittedProb(pos, coef, scales); p <= 0.5 {
		t.Fatalf("fitted prob for positive cluster = %v, want > 0.5", p)
	}
	if p := fittedProb(neg, coef, scales); p >= 0.5 {
		t.Fatalf("fitted prob for negative cluster = %v, want < 0.5", p)
	}
	// Folding identity: raw-dot == standardized logit.
	for _, r := range []CalibrationRow{pos, neg} {
		if got, want := dotBasis(r.Vector, raw), coef[0]*(r.Vector[0]/scales[0]); math.Abs(got-want) > 1e-12 {
			t.Fatalf("raw folding mismatch: %v vs %v", got, want)
		}
	}
}

func TestSplitByGameSeedDisjointAndCovering(t *testing.T) {
	seenSplit := map[int64]Split{}
	counts := map[Split]int{}
	for seed := int64(-50); seed < 1000; seed++ {
		s := splitForGameSeed(seed)
		if prev, ok := seenSplit[seed]; ok && prev != s {
			t.Fatalf("seed %d assigned to both %v and %v", seed, prev, s)
		}
		seenSplit[seed] = s
		counts[s]++
	}
	for _, s := range []Split{SplitTrain, SplitVal, SplitTest} {
		if counts[s] == 0 {
			t.Fatalf("split %v has no seeds in -50..999", s)
		}
	}
	// Deterministic.
	for seed := int64(0); seed < 200; seed++ {
		if splitForGameSeed(seed) != splitForGameSeed(seed) {
			t.Fatalf("splitForGameSeed(%d) nondeterministic", seed)
		}
	}
}

func TestShouldAdoptFittedOnlyIfBetter(t *testing.T) {
	cases := []struct {
		name     string
		fitted   float64
		heur     float64
		wantBool bool
	}{
		{"strictly better", 0.40, 0.50, true},
		{"equal is not better", 0.50, 0.50, false},
		{"worse", 0.60, 0.50, false},
		{"nan fitted", math.NaN(), 0.50, false},
		{"nan heuristic", 0.40, math.NaN(), false},
	}
	for _, tc := range cases {
		if got := shouldAdoptFitted(tc.fitted, tc.heur); got != tc.wantBool {
			t.Fatalf("%s: shouldAdoptFitted(%v,%v)=%v want %v", tc.name, tc.fitted, tc.heur, got, tc.wantBool)
		}
	}

	var raw, heur [numDiffFeatures]float64
	for j := range raw {
		raw[j] = float64(j + 1)
		heur[j] = -float64(j + 1)
	}
	gotW, gotScale := adoptedWeights(raw, heur, true)
	if gotW != raw || gotScale != 1.0 {
		t.Fatalf("adopted (beats): weights=%v scale=%v, want raw weights scale 1", gotW, gotScale)
	}
	gotW, gotScale = adoptedWeights(raw, heur, false)
	if gotW != heur || gotScale != WinProbScale {
		t.Fatalf("adopted (loses): weights=%v scale=%v, want heuristic weights scale %v", gotW, gotScale, WinProbScale)
	}
}

// TestCalibrationFullRunEnvGated runs the real calibration (default
// 200 games) and logs the report. It is skipped unless
// EVAL_CALIBRATE_FULL=1 so the default test suite stays fast.
//
//	EVAL_CALIBRATE_FULL=1 go test ./internal/eval/ -run TestCalibrationFullRunEnvGated -v
//	EVAL_CALIBRATE_GAMES=200 EVAL_CALIBRATE_BASE_SEED=0 (optional overrides)
func TestCalibrationFullRunEnvGated(t *testing.T) {
	if os.Getenv("EVAL_CALIBRATE_FULL") == "" {
		t.Skip("set EVAL_CALIBRATE_FULL=1 to run the full calibration")
	}
	numGames := DefaultCalibrationNumGames
	if v := os.Getenv("EVAL_CALIBRATE_GAMES"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			t.Fatalf("EVAL_CALIBRATE_GAMES: %v", err)
		}
		numGames = n
	}
	baseSeed := DefaultCalibrationBaseSeed
	if v := os.Getenv("EVAL_CALIBRATE_BASE_SEED"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			t.Fatalf("EVAL_CALIBRATE_BASE_SEED: %v", err)
		}
		baseSeed = n
	}
	rep, err := RunCalibration(baseSeed, numGames)
	if err != nil {
		t.Fatalf("RunCalibration: %v", err)
	}
	t.Logf("stats: %+v", rep.Stats)
	t.Logf("platt scale (a, train-fitted for heuristic): %v  (effective WinProbScale=%v)", rep.PlattScale, 1/rep.PlattScale)
	t.Logf("split | heuristic logloss/brier/acc | fitted logloss/brier/acc")
	t.Logf("train | %v/%v/%v | %v/%v/%v",
		rep.HeuristicTrain.LogLoss, rep.HeuristicTrain.Brier, rep.HeuristicTrain.Accuracy,
		rep.FittedTrain.LogLoss, rep.FittedTrain.Brier, rep.FittedTrain.Accuracy)
	t.Logf("val   | %v/%v/%v | %v/%v/%v",
		rep.HeuristicVal.LogLoss, rep.HeuristicVal.Brier, rep.HeuristicVal.Accuracy,
		rep.FittedVal.LogLoss, rep.FittedVal.Brier, rep.FittedVal.Accuracy)
	t.Logf("test  | %v/%v/%v | %v/%v/%v",
		rep.HeuristicTest.LogLoss, rep.HeuristicTest.Brier, rep.HeuristicTest.Accuracy,
		rep.FittedTest.LogLoss, rep.FittedTest.Brier, rep.FittedTest.Accuracy)
	t.Logf("fitted beats heuristic on val: %v", rep.FittedBeatsHeuristic)
	t.Logf("adopted WinProbScale: %v", rep.AdoptedWinProbScale)
	for j := 0; j < numDiffFeatures; j++ {
		t.Logf("weight %-22s heuristic=%v rawFitted=%v adopted=%v scale=%v coefStd=%v",
			WeightNames[j], rep.HeuristicWeights[j], rep.RawWeights[j], rep.AdoptedWeights[j], rep.FeatureScales[j], rep.FittedCoefStd[j])
	}
}
