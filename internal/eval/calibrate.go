package eval

// Calibration of the heuristic evaluator weights from self-play game
// logs (see docs/state-evaluator.md "Calibration plan" and the results
// section appended there). This file generates a dataset from
// core.RunGameWithLog snapshots, fits an L2-regularized logistic
// regression with no intercept (so antisymmetry is preserved by
// construction), and compares it against the current heuristic weights
// mapped through a train-fitted Platt scale. Fitted weights are only
// adopted (by updating the weight* constants in eval.go) when they
// beat the heuristic on held-out validation log-loss; the decision is
// exposed in CalibrationReport and applied manually, never by this
// package at runtime.
//
// Documented scheme and approximations:
//
//   - Game i (0-based) uses seed = baseSeed + i. Seats and first
//     player cycle with period 4 so neither strategy is confounded
//     with seat or going first:
//     i%4==0: p1=chapel_money, p2=big_money_ultimate, p1First=true
//     i%4==1: p1=big_money_ultimate, p2=chapel_money, p1First=true
//     i%4==2: p1=chapel_money, p2=big_money_ultimate, p1First=false
//     i%4==3: p1=big_money_ultimate, p2=chapel_money, p1First=false
//   - Priorities are loaded exactly like cmd/engine defaults (same
//     strategy names, SpendFavors=false) using internal/strategy.
//   - Each turn_start snapshot is paired with the opponent's most
//     recent prior snapshot (game_start seeds the pairing), per
//     docs/game-logging.md. Synthetic players/kingdom are rebuilt
//     from snapshots; Extract only needs Cards + numeric fields +
//     Landscapes (for landmark VP), so hand contents are an empty
//     map and deck order is unused.
//   - Queued piles have no Supply entries in snapshots and the
//     synthetic kingdom does not reconstruct OrderedQueues, so
//     PileCountFor-style reads for queued cards (and any Points /
//     LandmarkScore hook reading supply queues, trash, counters,
//     projects, miserable state, or other transient player fields
//     the snapshot does not carry) see zeros. This affects only the
//     ScoreDiff reconstruction, and is a documented noise source.
//   - The regression basis is the 11 Evaluate terms (density diffs
//     already multiplied by avgSize), which is the form fitted
//     weights can be folded back into without changing Evaluate.
//     EmptyPiles (global, not a diff) is excluded, as planned.
//   - Standardization is scale-only: each basis feature is divided
//     by its train RMS scale (equal to its std on the antisymmetrically
//     augmented train set, whose means are zero); no centering, so
//     oddness under player swap is preserved.
//   - Logistic fit: full-batch gradient descent, 500 iterations,
//     lr=0.5, initialized at zero. Objective is mean log-loss plus
//     (lambda/(2n))||w||^2 with lambda=1.0 (i.e. the usual sum-form
//     L2 penalty lambda/2 * ||w||^2).
//   - Splits are by game seed (splitmix64 hash of the seed, buckets
//     70/15/15), assigned before augmentation so each swapped twin
//     stays in its original game's split.

import (
	"errors"
	"fmt"
	"math"
	"os"

	"github.com/simeonsteward/dominion_simulator/internal/core"
	"github.com/simeonsteward/dominion_simulator/internal/strategy"
)

// DefaultCalibrationBaseSeed and DefaultCalibrationNumGames are the
// defaults for a full calibration run: 200 games, seeds 0..199.
const (
	DefaultCalibrationBaseSeed int64 = 0
	DefaultCalibrationNumGames       = 200
)

// numDiffFeatures is the number of difference features in the
// regression basis (the 11 Evaluate terms; EmptyPiles excluded).
const numDiffFeatures = 11

// DiffFeatureNames names the regression basis in order. The two
// density entries are the Evaluate basis terms (density diff times
// avgSize), matching the weightActionCard / weightTerminalCard terms.
var DiffFeatureNames = [numDiffFeatures]string{
	"ScoreDiff",
	"DeckCoinDiff",
	"DeckSizeDiff",
	"ActionDensityDiff*avgSize",
	"TerminalDensityDiff*avgSize",
	"AvgCardCostDiff",
	"CoinsNowDiff",
	"ResourcesDiff",
	"ProvinceDiff",
	"TurnDiff",
	"DistinctNamesDiff",
}

// WeightNames names the eval.go weight constants in DiffFeatureNames
// order.
var WeightNames = [numDiffFeatures]string{
	"weightScore",
	"weightDeckCoin",
	"weightDeckSize",
	"weightActionCard",
	"weightTerminalCard",
	"weightAvgCardCost",
	"weightCoinsNow",
	"weightResources",
	"weightProvince",
	"weightTurn",
	"weightDistinctNames",
}

// Logistic-regression hyperparameters (fixed, deterministic).
const (
	logisticIterations = 500
	logisticLR         = 0.5
	logisticLambda     = 1.0
)

// CalibrationRow is one training/evaluation row: the 11-term Evaluate
// basis vector for the perspective player, the extracted Features it
// came from, the current heuristic score, and the eventual outcome
// label from the perspective player's point of view (1 win, 0.5 tie,
// 0 loss). Swapped rows are recomputed via Extract with the players
// exchanged (not merely negated) and carry label 1-y.
type CalibrationRow struct {
	Vector         [numDiffFeatures]float64
	Features       Features
	HeuristicScore float64
	Label          float64
	GameSeed       int64
	GameIndex      int
	Swapped        bool
}

// CalibrationDatasetStats summarizes a generated dataset.
type CalibrationDatasetStats struct {
	Games         int
	OriginalRows  int
	AugmentedRows int
	P1Wins        int
	Ties          int
	P1Losses      int
	TrainGames    int
	ValGames      int
	TestGames     int
	TrainRows     int
	ValRows       int
	TestRows      int
}

// Split is a train/val/test assignment for a game.
type Split int

const (
	SplitTrain Split = iota
	SplitVal
	SplitTest
)

func (s Split) String() string {
	switch s {
	case SplitTrain:
		return "train"
	case SplitVal:
		return "val"
	case SplitTest:
		return "test"
	default:
		return fmt.Sprintf("split(%d)", int(s))
	}
}

// Metrics are the per-split probability metrics.
type Metrics struct {
	N        int
	LogLoss  float64
	Brier    float64
	Accuracy float64 // at 0.5: (prob>=0.5) == (label>=0.5)
}

// CalibrationReport is the full result of RunCalibration.
type CalibrationReport struct {
	Stats CalibrationDatasetStats

	// HeuristicWeights are the current eval.go weight constants in
	// basis order; RawWeights are the fitted coefficients folded
	// back to the raw basis (coef_std / scale).
	HeuristicWeights [numDiffFeatures]float64
	FeatureScales    [numDiffFeatures]float64
	FittedCoefStd    [numDiffFeatures]float64
	RawWeights       [numDiffFeatures]float64

	// PlattScale is the single scale a fitted on train for the
	// heuristic baseline: prob = logistic(a * heuristicScore).
	PlattScale float64

	HeuristicTrain Metrics
	HeuristicVal   Metrics
	HeuristicTest  Metrics
	FittedTrain    Metrics
	FittedVal      Metrics
	FittedTest     Metrics

	// FittedBeatsHeuristic is the adoption decision: fitted val
	// log-loss strictly below heuristic (Platt-scaled) val log-loss.
	FittedBeatsHeuristic bool
	// AdoptedWeights / AdoptedWinProbScale are what eval.go should
	// hold after the decision. When the fitted model wins these are
	// the raw fitted weights with WinProbScale=1.0 (the fitted logit
	// is exactly Evaluate's value, and WinProb applies
	// logistic(eval/WinProbScale)); otherwise they are the current
	// heuristic constants unchanged.
	AdoptedWeights      [numDiffFeatures]float64
	AdoptedWinProbScale float64
}

// --- strategy loading (mirrors cmd/engine defaults) ---

func loadPriorityList(name string) ([]core.CardCondition, error) {
	return strategy.GetPriorityList(name)
}

func loadPriorityOrEmpty(name string) ([]core.CardCondition, error) {
	p, err := loadPriorityList(name)
	if err == nil {
		return p, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return []core.CardCondition{}, nil
	}
	return nil, err
}

func loadModeOrEmpty(name string) ([]core.ModeChoice, error) {
	m, err := strategy.GetModeList(name)
	if err == nil {
		return m, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return []core.ModeChoice{}, nil
	}
	return nil, err
}

func loadAmountOrEmpty(name string) ([]core.AmountChoice, error) {
	a, err := strategy.GetAmountList(name)
	if err == nil {
		return a, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return []core.AmountChoice{}, nil
	}
	return nil, err
}

// loadDefaultTemplates loads the cmd/engine default strategy lists
// once and builds the chapel_money and big_money_ultimate player
// templates (SpendFavors=false, as in cmd/engine's default).
func loadDefaultTemplates() (chapel, big *core.PlayerPriorities, err error) {
	action, err := loadPriorityOrEmptyRequired("action_play_priority")
	if err != nil {
		return nil, nil, err
	}
	treasure, err := loadPriorityOrEmptyRequired("treasure_play_priority")
	if err != nil {
		return nil, nil, err
	}
	trash, err := loadPriorityOrEmptyRequired("trash_priority")
	if err != nil {
		return nil, nil, err
	}
	discardMandatory, err := loadPriorityOrEmpty("discard_mandatory_priority")
	if err != nil {
		return nil, nil, err
	}
	discardBenefit, err := loadPriorityOrEmpty("discard_benefit_priority")
	if err != nil {
		return nil, nil, err
	}
	trashMandatory, err := loadPriorityOrEmpty("trash_mandatory_priority")
	if err != nil {
		return nil, nil, err
	}
	trashBenefit, err := loadPriorityOrEmpty("trash_benefit_priority")
	if err != nil {
		return nil, nil, err
	}
	chapelBuy, err := loadPriorityOrEmptyRequired("chapel_money")
	if err != nil {
		return nil, nil, err
	}
	bigBuy, err := loadPriorityOrEmptyRequired("big_money_ultimate")
	if err != nil {
		return nil, nil, err
	}
	night, err := loadPriorityOrEmpty("night_play_priority")
	if err != nil {
		return nil, nil, err
	}
	event, err := loadPriorityOrEmpty("event_buy_priority")
	if err != nil {
		return nil, nil, err
	}
	project, err := loadPriorityOrEmpty("project_buy_priority")
	if err != nil {
		return nil, nil, err
	}
	may, err := loadPriorityOrEmpty("default_may_priority")
	if err != nil {
		return nil, nil, err
	}
	mode, err := loadModeOrEmpty("default_mode_priority")
	if err != nil {
		return nil, nil, err
	}
	amount, err := loadAmountOrEmpty("default_amount_priority")
	if err != nil {
		return nil, nil, err
	}
	mk := func(name string, buy []core.CardCondition) *core.PlayerPriorities {
		return &core.PlayerPriorities{
			Name:                      name,
			BuyPriority:               buy,
			ActionPlayPriority:        action,
			TreasurePlayPriority:      treasure,
			TrashPriority:             trash,
			MandatoryDiscardPriority:  discardMandatory,
			BeneficialDiscardPriority: discardBenefit,
			MandatoryTrashPriority:    trashMandatory,
			BeneficialTrashPriority:   trashBenefit,
			NightPlayPriority:         night,
			EventBuyPriority:          event,
			ProjectBuyPriority:        project,
			SpendFavors:               false,
			MayPriority:               may,
			ModePriority:              mode,
			AmountPriority:            amount,
		}
	}
	return mk("chapel_money", chapelBuy), mk("big_money_ultimate", bigBuy), nil
}

// loadPriorityOrEmptyRequired is cmd/engine's mustPriority with error
// return instead of panic.
func loadPriorityOrEmptyRequired(name string) ([]core.CardCondition, error) {
	p, err := loadPriorityList(name)
	if err != nil {
		return nil, fmt.Errorf("load priority %q: %w", name, err)
	}
	return p, nil
}

// calibrationGameSetup returns (p1First, swapSeats) for game i under
// the documented period-4 scheme.
func calibrationGameSetup(i int) (p1First, swapSeats bool) {
	swapSeats = i%2 == 1
	p1First = i%4 < 2
	return p1First, swapSeats
}

// --- synthetic state reconstruction from snapshots ---

func playerFromSnapshot(snap core.TurnSnapshot) *core.Player {
	cards := make(map[string]int, len(snap.Cards))
	for id, n := range snap.Cards {
		cards[id] = n
	}
	return &core.Player{
		Name:       fmt.Sprintf("snapshot_p%d", snap.PlayerIndex),
		Cards:      cards,
		Hand:       map[string]int{}, // identities unknown; Extract never reads Hand
		TurnNumber: snap.TurnNumber,
		Actions:    snap.Actions,
		Buys:       snap.Buys,
		Coins:      snap.Coins,
		VPTokens:   snap.VPTokens,
		Potions:    snap.Potions,
		Debt:       snap.Debt,
		Coffers:    snap.Coffers,
		Villagers:  snap.Villagers,
		Favors:     snap.Favors,
	}
}

func kingdomFromSnapshot(snap core.TurnSnapshot) *core.Kingdom {
	k := &core.Kingdom{
		Supply:              map[string]*core.SupplyPile{},
		Trash:               map[string]int{},
		OrderedQueues:       map[string][]string{}, // not reconstructed; see file comment
		Boons:               []string{},
		Hexes:               []string{},
		Landscapes:          append([]string{}, snap.Landscapes...),
		ActivatedProphecies: []string{},
		Traits:              map[string]string{},
	}
	for id, count := range snap.Supply {
		k.Supply[id] = &core.SupplyPile{CardID: id, Count: count}
	}
	for pileID, traitID := range snap.Traits {
		k.Traits[pileID] = traitID
	}
	return k
}

func basisFromExtract(f Features, avgSize float64) [numDiffFeatures]float64 {
	return [numDiffFeatures]float64{
		f.ScoreDiff,
		f.DeckCoinDiff,
		f.DeckSizeDiff,
		f.ActionDensityDiff * avgSize,
		f.TerminalDensityDiff * avgSize,
		f.AvgCardCostDiff,
		f.CoinsNowDiff,
		f.ResourcesDiff,
		f.ProvinceDiff,
		f.TurnDiff,
		f.DistinctNamesDiff,
	}
}

func heuristicWeights() [numDiffFeatures]float64 {
	return [numDiffFeatures]float64{
		weightScore, weightDeckCoin, weightDeckSize, weightActionCard,
		weightTerminalCard, weightAvgCardCost, weightCoinsNow,
		weightResources, weightProvince, weightTurn, weightDistinctNames,
	}
}

func dotBasis(a, b [numDiffFeatures]float64) float64 {
	s := 0.0
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

// GenerateCalibrationDataset plays numGames self-play games starting
// at baseSeed and returns the antisymmetrically augmented rows
// (original, swapped, original, swapped, ...) plus dataset stats.
// It is deterministic for fixed (baseSeed, numGames).
func GenerateCalibrationDataset(baseSeed int64, numGames int) ([]CalibrationRow, CalibrationDatasetStats, error) {
	var stats CalibrationDatasetStats
	if numGames < 0 {
		return nil, stats, fmt.Errorf("numGames must be >= 0, got %d", numGames)
	}
	chapel, big, err := loadDefaultTemplates()
	if err != nil {
		return nil, stats, err
	}
	var rows []CalibrationRow
	gameSplitSeen := map[Split]map[int64]bool{
		SplitTrain: {}, SplitVal: {}, SplitTest: {},
	}
	for i := 0; i < numGames; i++ {
		seed := baseSeed + int64(i)
		p1First, swapSeats := calibrationGameSetup(i)
		p1p, p2p := chapel, big
		if swapSeats {
			p1p, p2p = big, chapel
		}
		var snaps []core.TurnSnapshot
		result, err := core.RunGameWithLog(seed, p1First, p1p, p2p, func(s core.TurnSnapshot) {
			snaps = append(snaps, s)
		})
		if err != nil {
			return nil, stats, fmt.Errorf("game %d (seed %d): %w", i, seed, err)
		}
		stats.Games++
		var p1Label float64
		switch result {
		case core.GameResultWin:
			stats.P1Wins++
			p1Label = 1
		case core.GameResultTie:
			stats.Ties++
			p1Label = 0.5
		case core.GameResultLoss:
			stats.P1Losses++
			p1Label = 0
		}
		split := splitForGameSeed(seed)
		if !gameSplitSeen[split][seed] {
			gameSplitSeen[split][seed] = true
		}
		var last [2]*core.TurnSnapshot
		for idx := range snaps {
			snap := &snaps[idx]
			if snap.Phase == "game_start" {
				if snap.PlayerIndex == 0 || snap.PlayerIndex == 1 {
					last[snap.PlayerIndex] = snap
				}
				continue
			}
			if snap.Phase != "turn_start" {
				continue
			}
			oppIdx := 1 - snap.PlayerIndex
			if oppIdx < 0 || oppIdx > 1 || last[oppIdx] == nil {
				continue
			}
			oppSnap := last[oppIdx]
			xPlayer := playerFromSnapshot(*snap)
			oPlayer := playerFromSnapshot(*oppSnap)
			kingdom := kingdomFromSnapshot(*snap)
			fwd, avgSize := extract(xPlayer, oPlayer, kingdom)
			swp, avgSizeSwap := extract(oPlayer, xPlayer, kingdom)
			label := p1Label
			if snap.PlayerIndex == 1 {
				label = 1 - p1Label
			}
			hw := heuristicWeights()
			fwdBasis := basisFromExtract(fwd, avgSize)
			rows = append(rows, CalibrationRow{
				Vector:         fwdBasis,
				Features:       fwd,
				HeuristicScore: dotBasis(fwdBasis, hw),
				Label:          label,
				GameSeed:       seed,
				GameIndex:      i,
				Swapped:        false,
			})
			swpBasis := basisFromExtract(swp, avgSizeSwap)
			rows = append(rows, CalibrationRow{
				Vector:         swpBasis,
				Features:       swp,
				HeuristicScore: dotBasis(swpBasis, hw),
				Label:          1 - label,
				GameSeed:       seed,
				GameIndex:      i,
				Swapped:        true,
			})
			stats.OriginalRows++
			last[snap.PlayerIndex] = snap
		}
	}
	stats.AugmentedRows = len(rows)
	stats.TrainGames = len(gameSplitSeen[SplitTrain])
	stats.ValGames = len(gameSplitSeen[SplitVal])
	stats.TestGames = len(gameSplitSeen[SplitTest])
	for _, r := range rows {
		switch splitForGameSeed(r.GameSeed) {
		case SplitTrain:
			stats.TrainRows++
		case SplitVal:
			stats.ValRows++
		case SplitTest:
			stats.TestRows++
		}
	}
	return rows, stats, nil
}

// --- splits ---

// splitForGameSeed assigns a game seed to train/val/test by a
// splitmix64 hash bucketed 70/15/15. Deterministic for every seed.
func splitForGameSeed(seed int64) Split {
	x := uint64(seed) + 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	x = x ^ (x >> 31)
	bucket := x % 100
	switch {
	case bucket < 70:
		return SplitTrain
	case bucket < 85:
		return SplitVal
	default:
		return SplitTest
	}
}

func rowsForSplit(rows []CalibrationRow, split Split) []CalibrationRow {
	out := make([]CalibrationRow, 0, len(rows))
	for _, r := range rows {
		if splitForGameSeed(r.GameSeed) == split {
			out = append(out, r)
		}
	}
	return out
}

// --- logistic regression (no intercept, scale-only standardization) ---

func sigmoid(z float64) float64 {
	if z >= 0 {
		return 1 / (1 + math.Exp(-z))
	}
	e := math.Exp(z)
	return e / (1 + e)
}

// featureScales returns the RMS scale of each basis feature over
// rows (scale-only standardization; no centering). A zero (or
// near-zero) scale is replaced by 1 so the feature passes through
// unscaled (and is constant anyway).
func featureScales(rows []CalibrationRow) [numDiffFeatures]float64 {
	var scales [numDiffFeatures]float64
	if len(rows) == 0 {
		for j := range scales {
			scales[j] = 1
		}
		return scales
	}
	var sumsq [numDiffFeatures]float64
	for _, r := range rows {
		for j := 0; j < numDiffFeatures; j++ {
			sumsq[j] += r.Vector[j] * r.Vector[j]
		}
	}
	for j := 0; j < numDiffFeatures; j++ {
		s := math.Sqrt(sumsq[j] / float64(len(rows)))
		if s < 1e-12 || math.IsNaN(s) {
			s = 1
		}
		scales[j] = s
	}
	return scales
}

// fitLogistic fits no-intercept logistic regression on rows with
// scale-only standardized features via full-batch gradient descent
// (logisticIterations iterations at logisticLR, mean log-loss plus
// (logisticLambda/(2n))||w||^2). Deterministic: zero init, fixed
// iteration order.
func fitLogistic(rows []CalibrationRow, scales [numDiffFeatures]float64) [numDiffFeatures]float64 {
	var coef [numDiffFeatures]float64
	n := len(rows)
	if n == 0 {
		return coef
	}
	nf := float64(n)
	for iter := 0; iter < logisticIterations; iter++ {
		var grad [numDiffFeatures]float64
		for _, r := range rows {
			z := 0.0
			var xs [numDiffFeatures]float64
			for j := 0; j < numDiffFeatures; j++ {
				xs[j] = r.Vector[j] / scales[j]
				z += coef[j] * xs[j]
			}
			err := sigmoid(z) - r.Label
			for j := 0; j < numDiffFeatures; j++ {
				grad[j] += err * xs[j]
			}
		}
		for j := 0; j < numDiffFeatures; j++ {
			g := grad[j]/nf + (logisticLambda/nf)*coef[j]
			coef[j] -= logisticLR * g
		}
	}
	return coef
}

// rawWeights folds standardization back: raw_j = coef_j / scale_j,
// so dot(raw, x) == dot(coef, x/scale) for every basis vector x.
func rawWeights(coef, scales [numDiffFeatures]float64) [numDiffFeatures]float64 {
	var raw [numDiffFeatures]float64
	for j := 0; j < numDiffFeatures; j++ {
		raw[j] = coef[j] / scales[j]
	}
	return raw
}

func fittedProb(row CalibrationRow, coef, scales [numDiffFeatures]float64) float64 {
	z := 0.0
	for j := 0; j < numDiffFeatures; j++ {
		z += coef[j] * (row.Vector[j] / scales[j])
	}
	return sigmoid(z)
}

// fitPlattScale fits the single scale a in prob = sigmoid(a*s),
// s = heuristic score, by minimizing train log-loss (no intercept,
// preserving antisymmetry). Deterministic damped Newton iterations
// from a = 1/WinProbScale; the loss is convex in a.
func fitPlattScale(rows []CalibrationRow, weights [numDiffFeatures]float64) float64 {
	a := 1.0 / WinProbScale
	if len(rows) == 0 {
		return a
	}
	for iter := 0; iter < 100; iter++ {
		g, h := 0.0, 0.0
		for _, r := range rows {
			s := dotBasis(r.Vector, weights)
			p := sigmoid(a * s)
			g += (p - r.Label) * s
			h += p * (1 - p) * s * s
		}
		g /= float64(len(rows))
		h /= float64(len(rows))
		if h < 1e-12 || math.IsNaN(g) || math.IsNaN(h) {
			break
		}
		step := g / h
		if step > 1 {
			step = 1
		} else if step < -1 {
			step = -1
		}
		a -= step
		if math.Abs(step) < 1e-12 {
			break
		}
	}
	return a
}

func heuristicProb(row CalibrationRow, weights [numDiffFeatures]float64, a float64) float64 {
	return sigmoid(a * dotBasis(row.Vector, weights))
}

// --- metrics and decision ---

func computeMetrics(rows []CalibrationRow, probFn func(CalibrationRow) float64) Metrics {
	m := Metrics{N: len(rows)}
	if len(rows) == 0 {
		m.LogLoss, m.Brier, m.Accuracy = math.NaN(), math.NaN(), math.NaN()
		return m
	}
	ll, br, acc := 0.0, 0.0, 0.0
	for _, r := range rows {
		p := probFn(r)
		pc := p
		if pc < 1e-15 {
			pc = 1e-15
		} else if pc > 1-1e-15 {
			pc = 1 - 1e-15
		}
		ll -= r.Label*math.Log(pc) + (1-r.Label)*math.Log(1-pc)
		d := p - r.Label
		br += d * d
		if (p >= 0.5) == (r.Label >= 0.5) {
			acc++
		}
	}
	n := float64(len(rows))
	m.LogLoss = ll / n
	m.Brier = br / n
	m.Accuracy = acc / n
	return m
}

// shouldAdoptFitted is the adoption rule: fitted weights replace the
// heuristic only if fitted validation log-loss is strictly below the
// heuristic (Platt-scaled) validation log-loss.
func shouldAdoptFitted(fittedValLogLoss, heuristicValLogLoss float64) bool {
	if math.IsNaN(fittedValLogLoss) || math.IsNaN(heuristicValLogLoss) {
		return false
	}
	return fittedValLogLoss < heuristicValLogLoss
}

// adoptedWeights returns the weights/scale eval.go should hold given
// the decision. Fitted adopted => raw fitted weights, WinProbScale
// 1.0 (fitted logit == Evaluate value). Not adopted => current
// heuristic weights and WinProbScale unchanged.
func adoptedWeights(fittedRaw, heuristic [numDiffFeatures]float64, beats bool) ([numDiffFeatures]float64, float64) {
	if beats {
		return fittedRaw, 1.0
	}
	return heuristic, WinProbScale
}

// RunCalibration generates the dataset for (baseSeed, numGames),
// fits the logistic model on the train split, fits the Platt scale
// for the heuristic baseline on train, and reports metrics per split
// plus the adoption decision.
func RunCalibration(baseSeed int64, numGames int) (CalibrationReport, error) {
	var rep CalibrationReport
	rows, stats, err := GenerateCalibrationDataset(baseSeed, numGames)
	if err != nil {
		return rep, err
	}
	rep.Stats = stats
	rep.HeuristicWeights = heuristicWeights()
	train := rowsForSplit(rows, SplitTrain)
	val := rowsForSplit(rows, SplitVal)
	test := rowsForSplit(rows, SplitTest)
	if len(train) == 0 {
		return rep, fmt.Errorf("calibration: empty train split (%d games); increase numGames", numGames)
	}
	rep.FeatureScales = featureScales(train)
	rep.FittedCoefStd = fitLogistic(train, rep.FeatureScales)
	rep.RawWeights = rawWeights(rep.FittedCoefStd, rep.FeatureScales)
	rep.PlattScale = fitPlattScale(train, rep.HeuristicWeights)

	fittedFn := func(r CalibrationRow) float64 { return fittedProb(r, rep.FittedCoefStd, rep.FeatureScales) }
	heurFn := func(r CalibrationRow) float64 { return heuristicProb(r, rep.HeuristicWeights, rep.PlattScale) }
	rep.FittedTrain = computeMetrics(train, fittedFn)
	rep.FittedVal = computeMetrics(val, fittedFn)
	rep.FittedTest = computeMetrics(test, fittedFn)
	rep.HeuristicTrain = computeMetrics(train, heurFn)
	rep.HeuristicVal = computeMetrics(val, heurFn)
	rep.HeuristicTest = computeMetrics(test, heurFn)
	rep.FittedBeatsHeuristic = shouldAdoptFitted(rep.FittedVal.LogLoss, rep.HeuristicVal.LogLoss)
	rep.AdoptedWeights, rep.AdoptedWinProbScale = adoptedWeights(rep.RawWeights, rep.HeuristicWeights, rep.FittedBeatsHeuristic)
	return rep, nil
}
