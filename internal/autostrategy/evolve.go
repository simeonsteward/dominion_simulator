package autostrategy

import (
	"math/rand"
	"sort"

	"github.com/simeonsteward/dominion_simulator/internal/core"
	"github.com/simeonsteward/dominion_simulator/internal/sim"
)

// Candidate is one evaluated member of an evolved population.
type Candidate struct {
	Name       string
	Priorities *core.PlayerPriorities
	Score      float64
}

// EvolveConfig configures EvolveWithConfig. Zero values select defaults:
// Population <= 0 means 10, Generations <= 0 means 1, TrialsPerGame <= 0
// means 200, and EliteKeep <= 0 means Population/2 (the resolved
// EliteKeep is clamped to [1, Population]). An empty Pool is derived
// from the baseline's card IDs (see derivePool).
type EvolveConfig struct {
	Seed          int64
	Baseline      *core.PlayerPriorities
	Population    int
	Generations   int
	TrialsPerGame int
	Pool          []string
	ModesByCard   map[string][]string
	EliteKeep     int
}

// Evolve runs the evolutionary optimizer with the original positional
// signature (kept for backward compatibility) and default trial counts:
// it delegates to EvolveWithConfig with TrialsPerGame 200 and a pool
// derived from the baseline.
func Evolve(seed int64, baseline *core.PlayerPriorities, population int, generations int) []Candidate {
	return EvolveWithConfig(EvolveConfig{
		Seed:        seed,
		Baseline:    baseline,
		Population:  population,
		Generations: generations,
	})
}

// EvolveWithConfig evolves mutated clones of cfg.Baseline, scoring every
// candidate against the baseline itself via sim.Run (fitness = wins +
// 0.5*ties over TrialsPerGame games, plus a sub-0.001 seeded jitter so
// ties break deterministically).
//
// Generation 0 is a set of clones of the baseline, each mutated once.
// Every generation re-evaluates the whole population, sorts by score,
// keeps the top EliteKeep elites untouched, and refills the remaining
// slots with crossover+mutation offspring of randomly chosen elites.
// The returned candidates are sorted by final-generation score,
// descending. A nil Baseline returns nil.
//
// Determinism: a single rng seeded with cfg.Seed drives all variation
// (initial mutation, score jitter, elite parent picks, crossover,
// offspring mutation), and game seeds are seed+g*1000+i per candidate,
// so two runs with the same config produce identical scores.
func EvolveWithConfig(cfg EvolveConfig) []Candidate {
	baseline := cfg.Baseline
	if baseline == nil {
		return nil
	}
	population := cfg.Population
	if population <= 0 {
		population = 10
	}
	generations := cfg.Generations
	if generations <= 0 {
		generations = 1
	}
	trials := cfg.TrialsPerGame
	if trials <= 0 {
		trials = 200
	}
	eliteKeep := cfg.EliteKeep
	if eliteKeep <= 0 {
		eliteKeep = population / 2
	}
	if eliteKeep < 1 {
		eliteKeep = 1
	}
	if eliteKeep > population {
		eliteKeep = population
	}
	pool := cfg.Pool
	if len(pool) == 0 {
		pool = derivePool(baseline)
	}

	rng := rand.New(rand.NewSource(cfg.Seed))
	cands := make([]Candidate, population)
	for i := range cands {
		clone := ClonePriorities(baseline)
		Mutate(rng, clone, pool, cfg.ModesByCard)
		cands[i] = Candidate{Name: baseline.Name, Priorities: clone}
	}

	for g := 0; g < generations; g++ {
		for i := range cands {
			s := sim.Run(sim.Config{Trials: trials, Seed: cfg.Seed + int64(g*1000+i), P1: cands[i].Priorities, P2: baseline})
			cands[i].Score = float64(s.Wins) + 0.5*float64(s.Ties) + rng.Float64()*0.001
		}
		sort.Slice(cands, func(i, j int) bool { return cands[i].Score > cands[j].Score })
		if g == generations-1 {
			break
		}
		for i := eliteKeep; i < population; i++ {
			parentA := cands[rng.Intn(eliteKeep)].Priorities
			parentB := cands[rng.Intn(eliteKeep)].Priorities
			child := Crossover(rng, parentA, parentB)
			Mutate(rng, child, pool, cfg.ModesByCard)
			cands[i] = Candidate{Name: baseline.Name, Priorities: child}
		}
	}
	return cands
}

// derivePool collects the distinct card IDs appearing anywhere in the
// baseline's priority lists (all CardCondition lists plus Mode/Amount
// choices), in first-appearance order. It is the default candidate pool
// for insert/May-toggle mutations when EvolveConfig.Pool is empty.
func derivePool(baseline *core.PlayerPriorities) []string {
	seen := make(map[string]bool)
	var pool []string
	add := func(cardID string) {
		if cardID == "" || seen[cardID] {
			return
		}
		seen[cardID] = true
		pool = append(pool, cardID)
	}
	for _, list := range cardConditionLists(baseline) {
		for _, entry := range *list.list {
			add(entry.CardID)
		}
	}
	for _, entry := range baseline.ModePriority {
		add(entry.CardID)
	}
	for _, entry := range baseline.AmountPriority {
		add(entry.CardID)
	}
	return pool
}
