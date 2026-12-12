// Command matrix runs a full pairwise (round-robin) tournament over
// named buy-priority strategies and fits Bradley-Terry ratings to the
// results. See docs/matrix.md for usage and the bundle model.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/simeonsteward/dominion_simulator/internal/core"
	"github.com/simeonsteward/dominion_simulator/internal/sim"
	"github.com/simeonsteward/dominion_simulator/internal/strategy"
)

// mustPriority mirrors cmd/engine: the file must exist and be valid.
func mustPriority(name string) ([]core.CardCondition, error) {
	p, err := strategy.GetPriorityList(name)
	if err != nil {
		return nil, fmt.Errorf("strategy %q: %w", name, err)
	}
	return p, nil
}

// loadPriorityOrEmpty mirrors cmd/engine: missing file -> empty list,
// any other error (file exists but is invalid) is reported.
func loadPriorityOrEmpty(name string) ([]core.CardCondition, error) {
	p, err := strategy.GetPriorityList(name)
	if err == nil {
		return p, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return []core.CardCondition{}, nil
	}
	return nil, fmt.Errorf("strategy %q: %w", name, err)
}

// loadModeOrEmpty mirrors cmd/engine: empty name -> empty list,
// missing file -> empty list, invalid file -> error.
func loadModeOrEmpty(name string) ([]core.ModeChoice, error) {
	if name == "" {
		return []core.ModeChoice{}, nil
	}
	m, err := strategy.GetModeList(name)
	if err == nil {
		return m, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return []core.ModeChoice{}, nil
	}
	return nil, fmt.Errorf("strategy %q: %w", name, err)
}

// loadAmountOrEmpty mirrors cmd/engine: empty name -> empty list,
// missing file -> empty list, invalid file -> error.
func loadAmountOrEmpty(name string) ([]core.AmountChoice, error) {
	if name == "" {
		return []core.AmountChoice{}, nil
	}
	a, err := strategy.GetAmountList(name)
	if err == nil {
		return a, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return []core.AmountChoice{}, nil
	}
	return nil, fmt.Errorf("strategy %q: %w", name, err)
}

// loadOptPriority mirrors cmd/engine's loadOpt: empty name -> empty
// list, otherwise loadPriorityOrEmpty.
func loadOptPriority(name string) ([]core.CardCondition, error) {
	if name == "" {
		return []core.CardCondition{}, nil
	}
	return loadPriorityOrEmpty(name)
}

// strategyBasename normalizes a -strategies token to the buy-strategy
// basename used both as the file name (strategies/<name>.json) and as
// the entry name: surrounding whitespace, a trailing ".json", and any
// directory components are stripped.
func strategyBasename(token string) string {
	name := strings.TrimSpace(token)
	name = strings.TrimSuffix(name, ".json")
	name = filepath.Base(name)
	return name
}

type output struct {
	Entries []string          `json:"entries"`
	Trials  int               `json:"trials"`
	Seed    int64             `json:"seed"`
	Matches []sim.MatchResult `json:"matches"`
	Ratings sim.Ratings       `json:"ratings"`
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "matrix: "+format+"\n", args...)
	os.Exit(1)
}

func main() {
	strategiesFlag := flag.String("strategies", "", "comma-separated buy-priority strategy basenames (required), e.g. chapel_money,big_money_ultimate,smithy_money")
	trials := flag.Int("trials", 200, "number of games per pairing")
	seed := flag.Int64("seed", 42, "base RNG seed (each pairing uses seed+i*97+j; see sim.RoundRobin)")
	out := flag.String("out", "matrix-results.json", "JSON output path")
	actionName := flag.String("action", "action_play_priority", "action strategy name")
	treasureName := flag.String("treasure", "treasure_play_priority", "treasure strategy name")
	trashName := flag.String("trash", "trash_priority", "trash strategy name")
	discardMandatoryName := flag.String("discard-mandatory", "discard_mandatory_priority", "mandatory discard priority strategy name")
	discardBenefitName := flag.String("discard-benefit", "discard_benefit_priority", "beneficial discard priority strategy name")
	trashMandatoryName := flag.String("trash-mandatory", "trash_mandatory_priority", "mandatory trash priority strategy name")
	trashBenefitName := flag.String("trash-benefit", "trash_benefit_priority", "beneficial trash priority strategy name")
	nightName := flag.String("night", "night_play_priority", "night play priority strategy name (optional)")
	eventName := flag.String("event", "event_buy_priority", "event buy priority strategy name (optional)")
	projectName := flag.String("project", "project_buy_priority", "project buy priority strategy name (optional)")
	spendFavors := flag.Bool("spend-favors", false, "spend favors on ally abilities in buy phase")
	mayName := flag.String("may", "default_may_priority", "may-do priority strategy name (optional)")
	modeName := flag.String("mode", "default_mode_priority", "mode choice strategy name (optional)")
	amountName := flag.String("amount", "default_amount_priority", "amount choice strategy name (optional)")
	flag.Parse()

	// --- Parse and validate the strategy list. ---
	if strings.TrimSpace(*strategiesFlag) == "" {
		fatalf("-strategies is required (comma-separated buy-strategy basenames)")
	}
	var names []string
	seen := make(map[string]struct{})
	for _, token := range strings.Split(*strategiesFlag, ",") {
		name := strategyBasename(token)
		if name == "" || name == "." {
			continue
		}
		if _, dup := seen[name]; dup {
			fatalf("duplicate strategy %q in -strategies", name)
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	if len(names) < 2 {
		fatalf("at least 2 strategies are required for a pairwise matrix, got %d (%q)", len(names), *strategiesFlag)
	}
	if *trials <= 0 {
		fatalf("-trials must be positive, got %d", *trials)
	}

	// --- Load the shared play/choice lists once (engine defaults =
	// flag defaults above). These lists are shared by every entry;
	// only the buy priority differs per strategy. ---
	action, err := mustPriority(*actionName)
	if err != nil {
		fatalf("%v", err)
	}
	treasure, err := mustPriority(*treasureName)
	if err != nil {
		fatalf("%v", err)
	}
	trash, err := mustPriority(*trashName)
	if err != nil {
		fatalf("%v", err)
	}
	discardMandatory, err := loadPriorityOrEmpty(*discardMandatoryName)
	if err != nil {
		fatalf("%v", err)
	}
	discardBenefit, err := loadPriorityOrEmpty(*discardBenefitName)
	if err != nil {
		fatalf("%v", err)
	}
	trashMandatory, err := loadPriorityOrEmpty(*trashMandatoryName)
	if err != nil {
		fatalf("%v", err)
	}
	trashBenefit, err := loadPriorityOrEmpty(*trashBenefitName)
	if err != nil {
		fatalf("%v", err)
	}
	night, err := loadOptPriority(*nightName)
	if err != nil {
		fatalf("%v", err)
	}
	event, err := loadOptPriority(*eventName)
	if err != nil {
		fatalf("%v", err)
	}
	project, err := loadOptPriority(*projectName)
	if err != nil {
		fatalf("%v", err)
	}
	may, err := loadOptPriority(*mayName)
	if err != nil {
		fatalf("%v", err)
	}
	mode, err := loadModeOrEmpty(*modeName)
	if err != nil {
		fatalf("%v", err)
	}
	amount, err := loadAmountOrEmpty(*amountName)
	if err != nil {
		fatalf("%v", err)
	}

	// --- Build one entry per buy strategy. ---
	entries := make([]sim.Entry, 0, len(names))
	for _, name := range names {
		buy, err := strategy.GetPriorityList(name)
		if err != nil {
			// Name the offending buy file explicitly: a strategy in
			// -strategies that cannot be loaded is a usage error,
			// never a silent empty buy list.
			fatalf("buy strategy %q (strategies/%s.json) failed to load: %v", name, name, err)
		}
		entries = append(entries, sim.Entry{
			Name: name,
			Priorities: &core.PlayerPriorities{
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
				SpendFavors:               *spendFavors,
				MayPriority:               may,
				ModePriority:              mode,
				AmountPriority:            amount,
			},
		})
	}

	// --- Run the full pairwise matrix. RoundRobin seeds each pairing
	// with seed+i*97+j (kept as-is for reproducibility); within a
	// pairing, sim.Run alternates the first player per trial and
	// spreads trials over workers with per-trial seeds seed+i*13. ---
	matches := sim.RoundRobin(entries, *trials, *seed)
	if matches == nil {
		matches = []sim.MatchResult{}
	}
	ratings := sim.BradleyTerry(matches)

	// --- Write JSON output. ---
	result := output{
		Entries: names,
		Trials:  *trials,
		Seed:    *seed,
		Matches: matches,
		Ratings: ratings,
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		fatalf("marshaling results: %v", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fatalf("writing %s: %v", *out, err)
	}

	// --- Leaderboard: rating desc, name asc as tie-break. ---
	type standing struct {
		name   string
		rating float64
		wins   uint64
		ties   uint64
		losses uint64
	}
	totals := make(map[string]*standing, len(names))
	for _, name := range names {
		totals[name] = &standing{name: name, rating: ratings[name]}
	}
	for _, m := range matches {
		a, okA := totals[m.AName]
		b, okB := totals[m.BName]
		if !okA || !okB {
			continue
		}
		a.wins += m.Summary.Wins
		a.ties += m.Summary.Ties
		a.losses += m.Summary.Losses
		b.wins += m.Summary.Losses
		b.ties += m.Summary.Ties
		b.losses += m.Summary.Wins
	}
	ranked := make([]*standing, 0, len(names))
	for _, s := range totals {
		ranked = append(ranked, s)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].rating != ranked[j].rating {
			return ranked[i].rating > ranked[j].rating
		}
		return ranked[i].name < ranked[j].name
	})

	fmt.Printf("Bradley-Terry ratings (%d trials per pairing, seed %d)\n", *trials, *seed)
	fmt.Printf("%-4s %-24s %8s %9s %s\n", "rank", "strategy", "rating", "win%", "W-T-L vs field")
	for i, s := range ranked {
		games := s.wins + s.ties + s.losses
		winPct := 0.0
		if games > 0 {
			// Ties count half, matching the rating fit.
			winPct = 100 * (float64(s.wins) + 0.5*float64(s.ties)) / float64(games)
		}
		fmt.Printf("%-4d %-24s %8.4f %8.1f%% %d-%d-%d\n", i+1, s.name, s.rating, winPct, s.wins, s.ties, s.losses)
	}

	// --- Pairwise matrix: wins-losses-ties from the row player's
	// perspective, columns indexed by the legend order (the order
	// strategies were given on the command line) to stay compact. ---
	fmt.Println()
	fmt.Println("Pairwise matrix (row vs column, W-L-T from row perspective; columns are legend indices)")
	indexOf := make(map[string]int, len(names))
	for i, name := range names {
		indexOf[name] = i
		fmt.Printf("  %d = %s\n", i+1, name)
	}
	cells := make([][]string, len(names))
	for i := range cells {
		cells[i] = make([]string, len(names))
		for j := range cells[i] {
			if i == j {
				cells[i][j] = "-"
			} else {
				cells[i][j] = "0-0-0"
			}
		}
	}
	for _, m := range matches {
		i, okI := indexOf[m.AName]
		j, okJ := indexOf[m.BName]
		if !okI || !okJ {
			continue
		}
		cells[i][j] = fmt.Sprintf("%d-%d-%d", m.Summary.Wins, m.Summary.Losses, m.Summary.Ties)
		cells[j][i] = fmt.Sprintf("%d-%d-%d", m.Summary.Losses, m.Summary.Wins, m.Summary.Ties)
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	header := make([]string, 0, len(names)+1)
	header = append(header, "row\\col")
	for j := range names {
		header = append(header, fmt.Sprintf("%d", j+1))
	}
	fmt.Fprintln(w, strings.Join(header, "\t"))
	for i, name := range names {
		row := append([]string{name}, cells[i]...)
		fmt.Fprintln(w, strings.Join(row, "\t"))
	}
	if err := w.Flush(); err != nil {
		fatalf("writing matrix table: %v", err)
	}

	fmt.Printf("\nWrote %s (%d pairings)\n", *out, len(matches))
}
