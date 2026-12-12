package sim

import (
	"math"
	"sort"
)

// Ratings holds one strength rating per player name, as fitted by
// BradleyTerry. Ratings are strictly positive and normalized so that
// they sum to the number of players (sum-to-n normalization): a rating
// of 1.0 is exactly average, ratings above 1.0 are stronger than
// average, and ratings below 1.0 are weaker. The implied probability
// that player i beats player j is p_i / (p_i + p_j).
type Ratings map[string]float64

// BradleyTerry fits Bradley-Terry strengths to pairwise match results
// (as produced by RoundRobin) by iterative minorization-maximization
// (MM). It returns an empty (non-nil) Ratings when there are no
// matches.
//
// Model: each player i has a strength p_i > 0; P(i beats j) =
// p_i / (p_i + p_j). Given wins W_i and pair game counts N_ij, the MM
// update is
//
//	p_i <- W_i / sum_j ( N_ij / (p_i + p_j) )
//
// applied simultaneously (Jacobi-style, using the previous iterate for
// every player) from the all-ones starting point, for at most 200
// iterations, stopping early when the largest absolute change is below
// 1e-9. After every iteration the strengths are renormalized to sum
// to n (the number of players), which fixes the otherwise arbitrary
// scale of the model.
//
// Ties count as half a win and half a loss: a MatchResult contributes
// wins + 0.5*ties to player A and losses + 0.5*ties to player B (the
// Summary in a MatchResult is from AName's perspective, matching
// RoundRobin/Run). Multiple MatchResults for the same pair are summed,
// and only pairs actually played contribute a term (N_ij = 0 for
// missing pairings contributes nothing).
//
// Prior smoothing: each player also gets a pseudo-match against a
// hypothetical average-strength opponent (p = 1.0, the average under
// sum-to-n normalization) worth +0.5 wins and +0.5 losses. That is,
// W_i is increased by 0.5 and the denominator gains one term
// 1 / (p_i + 1.0). This keeps every rating finite and strictly
// positive: an undefeated player cannot diverge to infinity and a
// winless player cannot collapse to zero, because the pseudo-loss
// puts a ceiling (and the pseudo-win a floor) on the fixed point. It
// also makes strengths comparable across disconnected groups of
// players that never played each other.
//
// Determinism: players are processed in sorted name order and all
// updates are simultaneous, so the same input always produces
// bit-identical ratings. Self-matches (AName == BName) are ignored for
// fitting (the player is still rated, via the prior, against the
// field average).
func BradleyTerry(results []MatchResult) Ratings {
	if len(results) == 0 {
		return Ratings{}
	}

	// Collect the player set in sorted order for determinism.
	seen := make(map[string]struct{})
	for _, r := range results {
		seen[r.AName] = struct{}{}
		seen[r.BName] = struct{}{}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)

	index := make(map[string]int, len(names))
	for i, name := range names {
		index[name] = i
	}
	n := len(names)

	// wins[i] is i's total wins (ties = 0.5); games[i][j] is the number
	// of games played between i and j.
	wins := make([]float64, n)
	games := make([][]float64, n)
	for i := range games {
		games[i] = make([]float64, n)
	}
	for _, r := range results {
		if r.AName == r.BName {
			continue
		}
		a, b := index[r.AName], index[r.BName]
		ties := float64(r.Summary.Ties)
		wins[a] += float64(r.Summary.Wins) + 0.5*ties
		wins[b] += float64(r.Summary.Losses) + 0.5*ties
		played := float64(r.Summary.Wins + r.Summary.Ties + r.Summary.Losses)
		games[a][b] += played
		games[b][a] += played
	}

	// MM iteration. The pseudo-match terms (0.5 win, 0.5 loss against
	// an average opponent of strength 1.0) are folded in as constants:
	// numerator wins[i]+0.5, denominator extra term 1/(p_i+1.0).
	const (
		maxIterations = 200
		epsilon       = 1e-9
		pseudoWin     = 0.5
		pseudoGames   = 1.0 // 0.5 win + 0.5 loss
		fieldAverage  = 1.0 // average strength under sum-to-n
	)
	p := make([]float64, n)
	for i := range p {
		p[i] = 1.0
	}
	next := make([]float64, n)
	for iter := 0; iter < maxIterations; iter++ {
		for i := 0; i < n; i++ {
			denom := pseudoGames / (p[i] + fieldAverage)
			for j := 0; j < n; j++ {
				if j == i || games[i][j] == 0 {
					continue
				}
				denom += games[i][j] / (p[i] + p[j])
			}
			next[i] = (wins[i] + pseudoWin) / denom
		}
		// Sum-to-n normalization: scale so the ratings sum to n.
		total := 0.0
		for _, v := range next {
			total += v
		}
		maxDelta := 0.0
		if total > 0 {
			scale := float64(n) / total
			for i := range next {
				next[i] *= scale
				if delta := math.Abs(next[i] - p[i]); delta > maxDelta {
					maxDelta = delta
				}
			}
		}
		copy(p, next)
		if maxDelta < epsilon {
			break
		}
	}

	ratings := make(Ratings, n)
	for i, name := range names {
		ratings[name] = p[i]
	}
	return ratings
}
