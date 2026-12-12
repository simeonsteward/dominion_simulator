package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/simeonsteward/dominion_simulator/internal/core"
	"github.com/simeonsteward/dominion_simulator/internal/sim"
	"github.com/simeonsteward/dominion_simulator/internal/strategy"
)

func mustPriority(name string) []core.CardCondition {
	p, err := strategy.GetPriorityList(name)
	if err != nil {
		panic(err)
	}
	return p
}

func loadPriorityOrEmpty(name string) []core.CardCondition {
	p, err := strategy.GetPriorityList(name)
	if err == nil {
		return p
	}
	if errors.Is(err, os.ErrNotExist) {
		return []core.CardCondition{}
	}
	panic(err)
}

// loadModeOrEmpty mirrors loadPriorityOrEmpty for mode-choice lists:
// empty name -> empty slice; missing file -> empty slice; any other
// error (file exists but is invalid) -> panic.
func loadModeOrEmpty(name string) []core.ModeChoice {
	if name == "" {
		return []core.ModeChoice{}
	}
	m, err := strategy.GetModeList(name)
	if err == nil {
		return m
	}
	if errors.Is(err, os.ErrNotExist) {
		return []core.ModeChoice{}
	}
	panic(err)
}

// loadAmountOrEmpty mirrors loadPriorityOrEmpty for amount-choice lists:
// empty name -> empty slice; missing file -> empty slice; any other
// error (file exists but is invalid) -> panic.
func loadAmountOrEmpty(name string) []core.AmountChoice {
	if name == "" {
		return []core.AmountChoice{}
	}
	a, err := strategy.GetAmountList(name)
	if err == nil {
		return a
	}
	if errors.Is(err, os.ErrNotExist) {
		return []core.AmountChoice{}
	}
	panic(err)
}

func main() {
	p1Name := flag.String("p1", "chapel_money", "player 1 buy priority strategy name")
	p2Name := flag.String("p2", "big_money_ultimate", "player 2 buy priority strategy name")
	actionName := flag.String("action", "action_play_priority", "action strategy name")
	treasureName := flag.String("treasure", "treasure_play_priority", "treasure strategy name")
	trashName := flag.String("trash", "trash_priority", "trash strategy name")
	discardMandatoryName := flag.String("discard-mandatory", "discard_mandatory_priority", "mandatory discard priority strategy name")
	discardBenefitName := flag.String("discard-benefit", "discard_benefit_priority", "beneficial discard priority strategy name")
	trashMandatoryName := flag.String("trash-mandatory", "trash_mandatory_priority", "mandatory trash priority strategy name")
	trashBenefitName := flag.String("trash-benefit", "trash_benefit_priority", "beneficial trash priority strategy name")
	trials := flag.Int("trials", 100000, "number of games")
	seed := flag.Int64("seed", 42, "base RNG seed")
	bench := flag.Bool("bench", false, "print compact bench output")
	nightName := flag.String("night", "night_play_priority", "night play priority strategy name (optional)")
	eventName := flag.String("event", "event_buy_priority", "event buy priority strategy name (optional)")
	projectName := flag.String("project", "project_buy_priority", "project buy priority strategy name (optional)")
	spendFavors := flag.Bool("spend-favors", false, "spend favors on ally abilities in buy phase")
	mayName := flag.String("may", "default_may_priority", "may-do priority strategy name (optional)")
	modeName := flag.String("mode", "default_mode_priority", "mode choice strategy name (optional)")
	amountName := flag.String("amount", "default_amount_priority", "amount choice strategy name (optional)")
	parityBaseline := flag.String("parity-baseline", "", "optional json baseline file")
	flag.Parse()

	action := mustPriority(*actionName)
	treasure := mustPriority(*treasureName)
	trash := mustPriority(*trashName)
	discardMandatory := loadPriorityOrEmpty(*discardMandatoryName)
	discardBenefit := loadPriorityOrEmpty(*discardBenefitName)
	trashMandatory := loadPriorityOrEmpty(*trashMandatoryName)
	trashBenefit := loadPriorityOrEmpty(*trashBenefitName)
	p1Buy := mustPriority(*p1Name)
	p2Buy := mustPriority(*p2Name)

	loadOpt := func(name string) []core.CardCondition {
		if name == "" {
			return []core.CardCondition{}
		}
		return loadPriorityOrEmpty(name)
	}
	night := loadOpt(*nightName)
	event := loadOpt(*eventName)
	project := loadOpt(*projectName)
	may := loadOpt(*mayName)
	mode := loadModeOrEmpty(*modeName)
	amount := loadAmountOrEmpty(*amountName)
	p1 := &core.PlayerPriorities{
		Name:                      *p1Name,
		BuyPriority:               p1Buy,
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
	}
	p2 := &core.PlayerPriorities{
		Name:                      *p2Name,
		BuyPriority:               p2Buy,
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
	}
	summary := sim.Run(sim.Config{Trials: *trials, Seed: *seed, P1: p1, P2: p2})

	if *bench {
		fmt.Printf("%s,%s,%d,%d,%d,%d\n", *p1Name, *p2Name, *trials, summary.Wins, summary.Losses, summary.Ties)
		return
	}

	fmt.Printf("%s wins: %d\n", *p1Name, summary.Wins)
	fmt.Printf("%s wins: %d\n", *p2Name, summary.Losses)
	fmt.Printf("ties: %d\n", summary.Ties)

	if *parityBaseline != "" {
		msg, err := sim.CompareWithBaseline(*parityBaseline, summary)
		if err != nil {
			fmt.Fprintf(os.Stderr, "parity compare error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(msg)
	}

	_ = os.MkdirAll("testdata", 0o755)
	out, _ := json.Marshal(summary)
	_ = os.WriteFile("testdata/latest-summary.json", out, 0o644)
}
