package strategy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/simeonsteward/dominion_simulator/internal/core"
)

func TestCompileTrueCondition(t *testing.T) {
	cond, err := CompileCondition(ConditionType{"True": []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	p := core.NewPlayer("a", &core.PlayerPriorities{Name: "a"}, nil)
	o := core.NewPlayer("b", &core.PlayerPriorities{Name: "b"}, nil)
	if !cond(p, o, core.NewKingdom(2)) {
		t.Fatal("expected true condition")
	}
}

func TestLoadPriorityListSupportsStringCondition(t *testing.T) {
	items, err := LoadPriorityList("action_play_priority")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) == 0 {
		t.Fatal("expected non-empty strategy")
	}
	if _, ok := items[0].Condition["True"]; !ok {
		b, _ := json.Marshal(items[0].Condition)
		t.Fatalf("expected True unit variant, got %s", string(b))
	}
}

func compileConditionJSON(t *testing.T, s string) core.CompiledCondition {
	t.Helper()
	var ct ConditionType
	if err := json.Unmarshal([]byte(s), &ct); err != nil {
		t.Fatal(err)
	}
	cond, err := CompileCondition(ct)
	if err != nil {
		t.Fatal(err)
	}
	return cond
}

func newSchemaTestPlayers() (*core.Player, *core.Player, *core.Kingdom) {
	p := core.NewPlayer("a", &core.PlayerPriorities{Name: "a"}, nil)
	p.Potions = 2
	p.Debt = 3
	p.Coffers = 4
	p.Villagers = 5
	p.Favors = 6
	p.Exile = []string{"copper", "estate"}
	p.TavernMat = []string{"marketplace", "tactician", "bounty_hunter"}
	p.GainedThisTurn = []string{"copper"}
	p.BoughtThisTurn = []string{"silver", "gold"}
	p.CardsInPlay = []string{"village", "village", "smithy"}
	p.Hand = map[string]int{"copper": 3, "estate": 2}
	p.Actions = 2
	p.Buys = 1
	p.Coins = 7
	p.TurnNumber = 9
	p.JourneyFaceUp = true
	p.Cards = map[string]int{"copper": 7, "estate": 3, "silver": 0}

	o := core.NewPlayer("b", &core.PlayerPriorities{Name: "b"}, nil)
	o.Hand = map[string]int{"copper": 4, "witch": 1}

	k := &core.Kingdom{Supply: map[string]*core.SupplyPile{
		"copper": {CardID: "copper", Count: 0},
		"silver": {CardID: "silver", Count: 5},
		"gold":   {CardID: "gold", Count: 0},
		"estate": nil,
	}}
	return p, o, k
}

func TestNewConditionValues(t *testing.T) {
	p, o, k := newSchemaTestPlayers()
	cases := []struct {
		name  string
		first string // JSON form of the ConditionValue
		want  int
	}{
		{"CountPotions", `{"CountPotions":{}}`, 2},
		{"CountDebt", `{"CountDebt":{}}`, 3},
		{"CountCoffers", `{"CountCoffers":{}}`, 4},
		{"CountVillagers", `{"CountVillagers":{}}`, 5},
		{"CountFavors", `{"CountFavors":{}}`, 6},
		{"CountExile", `{"CountExile":{}}`, 2},
		{"CountTavern", `{"CountTavern":{}}`, 3},
		{"CountGainedThisTurn", `{"CountGainedThisTurn":{}}`, 1},
		{"CountBoughtThisTurn", `{"CountBoughtThisTurn":{}}`, 2},
		{"CountCardsInPlay", `{"CountCardsInPlay":{}}`, 3},
		{"CountCardInPlay", `{"CountCardInPlay":"Village"}`, 2},
		{"CountDistinctInPlay", `{"CountDistinctInPlay":{}}`, 2},
		{"CountHand", `{"CountHand":{}}`, 5},
		{"CountActions", `{"CountActions":{}}`, 2},
		{"CountBuysNow", `{"CountBuysNow":{}}`, 1},
		{"CountCoinsNow", `{"CountCoinsNow":{}}`, 7},
		{"CountTurnNumber", `{"CountTurnNumber":{}}`, 9},
		{"CountEmptyPiles", `{"CountEmptyPiles":{}}`, 2},
		{"CountOpponentHand", `{"CountOpponentHand":{}}`, 5},
		{"JourneyFaceUp", `"JourneyFaceUp"`, 1},
		{"CountDistinctNamesInDeck", `{"CountDistinctNamesInDeck":{}}`, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cond := compileConditionJSON(t, fmt.Sprintf(`{"EqualTo":{"first":%s,"second":{"Int":%d}}}`, tc.first, tc.want))
			if !cond(p, o, k) {
				t.Fatalf("expected %s == %d to be true", tc.name, tc.want)
			}
			condOff := compileConditionJSON(t, fmt.Sprintf(`{"EqualTo":{"first":%s,"second":{"Int":%d}}}`, tc.first, tc.want+100))
			if condOff(p, o, k) {
				t.Fatalf("expected %s == %d to be false", tc.name, tc.want+100)
			}
		})
	}
}

func TestNewConditionComparisonsEndToEnd(t *testing.T) {
	p, o, k := newSchemaTestPlayers()
	expect := func(cond core.CompiledCondition, pp, oo *core.Player, kk *core.Kingdom, want bool, label string) {
		t.Helper()
		if got := cond(pp, oo, kk); got != want {
			t.Fatalf("%s: got %v, want %v", label, got, want)
		}
	}

	// CountPotions >= 1
	cond := compileConditionJSON(t, `{"GreaterThanOrEqualTo":{"first":{"CountPotions":{}},"second":{"Int":1}}}`)
	p.Potions = 1
	expect(cond, p, o, k, true, "CountPotions>=1 with 1 potion")
	p.Potions = 2
	expect(cond, p, o, k, true, "CountPotions>=1 with 2 potions")
	p.Potions = 0
	expect(cond, p, o, k, false, "CountPotions>=1 with 0 potions")

	// CountDebt == 0
	p.Debt = 0
	cond = compileConditionJSON(t, `{"EqualTo":{"first":{"CountDebt":{}},"second":{"Int":0}}}`)
	expect(cond, p, o, k, true, "CountDebt==0 with no debt")
	p.Debt = 2
	expect(cond, p, o, k, false, "CountDebt==0 with debt")

	// CountCoffers (unit string form)
	p.Coffers = 4
	cond = compileConditionJSON(t, `{"EqualTo":{"first":"CountCoffers","second":{"Int":4}}}`)
	expect(cond, p, o, k, true, "CountCoffers==4 string unit form")

	// CountEmptyPiles >= 2
	cond = compileConditionJSON(t, `{"GreaterThanOrEqualTo":{"first":{"CountEmptyPiles":{}},"second":{"Int":2}}}`)
	expect(cond, p, o, k, true, "CountEmptyPiles>=2 with two empty piles")
	expect(cond, p, o, &core.Kingdom{Supply: map[string]*core.SupplyPile{}}, false, "CountEmptyPiles>=2 with no piles")
	expect(cond, p, o, nil, false, "CountEmptyPiles>=2 with nil kingdom")

	// CountHand >= 5
	p.Hand = map[string]int{"copper": 3, "estate": 2}
	cond = compileConditionJSON(t, `{"GreaterThanOrEqualTo":{"first":{"CountHand":{}},"second":{"Int":5}}}`)
	expect(cond, p, o, k, true, "CountHand>=5 with 5 cards")
	p.Hand = map[string]int{"copper": 1}
	expect(cond, p, o, k, false, "CountHand>=5 with 1 card")

	// JourneyFaceUp flip
	p.JourneyFaceUp = true
	condUp := compileConditionJSON(t, `{"EqualTo":{"first":{"JourneyFaceUp":{}},"second":{"Int":1}}}`)
	condDown := compileConditionJSON(t, `{"EqualTo":{"first":{"JourneyFaceUp":{}},"second":{"Int":0}}}`)
	expect(condUp, p, o, k, true, "JourneyFaceUp==1 when face up")
	expect(condDown, p, o, k, false, "JourneyFaceUp==0 when face up")
	p.JourneyFaceUp = false
	expect(condUp, p, o, k, false, "JourneyFaceUp==1 when face down")
	expect(condDown, p, o, k, true, "JourneyFaceUp==0 when face down")

	// CountOpponentHand
	o.Hand = map[string]int{"copper": 4, "witch": 1}
	cond = compileConditionJSON(t, `{"GreaterThanOrEqualTo":{"first":{"CountOpponentHand":{}},"second":{"Int":5}}}`)
	expect(cond, p, o, k, true, "CountOpponentHand>=5 with opponent hand 5")
	expect(cond, p, nil, k, false, "CountOpponentHand>=5 with nil opponent")
	condZero := compileConditionJSON(t, `{"EqualTo":{"first":{"CountOpponentHand":{}},"second":{"Int":0}}}`)
	expect(condZero, p, nil, k, true, "CountOpponentHand==0 with nil opponent")
}

// writeTempStrategy writes content to strategies/<name>.json under the
// repo root (found by walking parents from the test CWD, mirroring
// resolveStrategyPath) and removes it at cleanup. Loaders under test
// resolve the file via resolveStrategyPath.
func writeTempStrategy(t *testing.T, name, content string) {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cur := wd
	for {
		candidateDir := filepath.Join(cur, "strategies")
		if info, err := os.Stat(candidateDir); err == nil && info.IsDir() {
			path := filepath.Join(candidateDir, name+".json")
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Remove(path) })
			return
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			t.Fatalf("strategies directory not found walking up from %s", wd)
		}
		cur = parent
	}
}

func TestTrashConditionValues(t *testing.T) {
	p, o, k := newSchemaTestPlayers()
	// copper/silver are treasures with qty>0; gold qty==0 is excluded;
	// estate is not a treasure; witch qty==0 is excluded; unknown_card
	// is not a registered treasure but still counts as a distinct
	// trashed ID / trashed card.
	k.Trash = map[string]int{
		"copper":       2,
		"silver":       1,
		"gold":         0,
		"estate":       3,
		"witch":        0,
		"unknown_card": 4,
	}
	cases := []struct {
		name  string
		first string
		want  int
	}{
		{"CountDistinctTreasuresInTrash", `{"CountDistinctTreasuresInTrash":{}}`, 2},
		{"CountCardsInTrash", `{"CountCardsInTrash":{}}`, 10},
		{"CountDistinctInTrash", `{"CountDistinctInTrash":{}}`, 4},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cond := compileConditionJSON(t, fmt.Sprintf(`{"EqualTo":{"first":%s,"second":{"Int":%d}}}`, tc.first, tc.want))
			if !cond(p, o, k) {
				t.Fatalf("expected %s == %d to be true", tc.name, tc.want)
			}
			// Nil kingdom -> 0 for every trash value.
			condZero := compileConditionJSON(t, fmt.Sprintf(`{"EqualTo":{"first":%s,"second":{"Int":0}}}`, tc.first))
			if !condZero(p, o, nil) {
				t.Fatalf("expected %s == 0 with nil kingdom", tc.name)
			}
		})
	}

	// GreaterThan with CountDistinctTreasuresInTrash (payload-style use
	// in mode/amount conditions).
	cond := compileConditionJSON(t, `{"GreaterThan":{"first":{"CountDistinctTreasuresInTrash":{}},"second":{"Int":1}}}`)
	if !cond(p, o, k) {
		t.Fatal("expected CountDistinctTreasuresInTrash > 1 to be true")
	}
	cond = compileConditionJSON(t, `{"GreaterThan":{"first":{"CountDistinctTreasuresInTrash":{}},"second":{"Int":2}}}`)
	if cond(p, o, k) {
		t.Fatal("expected CountDistinctTreasuresInTrash > 2 to be false")
	}
	// Nil Trash map -> 0.
	if dtCond := compileConditionJSON(t, `{"EqualTo":{"first":{"CountDistinctTreasuresInTrash":{}},"second":{"Int":0}}}`); !dtCond(p, o, &core.Kingdom{}) {
		t.Fatal("expected CountDistinctTreasuresInTrash == 0 with nil Trash map")
	}
}

func TestModesAndAmountsToCardPriority(t *testing.T) {
	p, o, _ := newSchemaTestPlayers()
	k := &core.Kingdom{Trash: map[string]int{"copper": 2, "silver": 1, "estate": 3}}

	modes, err := ModesToCardPriority([]ModeNameCondition{
		{Card: "Pawn", Mode: "+2 Cards", Condition: ConditionType{"True": []byte("{}")}},
		{Card: "Moneylender", Mode: "trash_copper", Condition: ConditionType{
			"GreaterThan": []byte(`{"first":{"CountDistinctTreasuresInTrash":{}},"second":{"Int":1}}`),
		}},
		// Empty Condition (hand-built, no Condition set) means True.
		{Card: "Minion", Mode: "discard_hand"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(modes) != 3 {
		t.Fatalf("expected 3 mode choices, got %d", len(modes))
	}
	if modes[0].CardID != "pawn" {
		t.Fatalf("expected normalized card ID %q, got %q", "pawn", modes[0].CardID)
	}
	if modes[0].Mode != "+2 Cards" {
		t.Fatalf("expected mode preserved verbatim, got %q", modes[0].Mode)
	}
	if !modes[0].Condition(p, o, k) {
		t.Fatal("expected True condition to compile and hold")
	}
	if modes[1].Mode != "trash_copper" {
		t.Fatalf("expected mode %q preserved, got %q", "trash_copper", modes[1].Mode)
	}
	// Distinct treasures in trash: copper, silver = 2 > 1.
	if !modes[1].Condition(p, o, k) {
		t.Fatal("expected CountDistinctTreasuresInTrash > 1 to hold")
	}
	if !modes[2].Condition(p, o, k) {
		t.Fatal("expected empty condition to mean True")
	}

	amounts, err := AmountsToCardPriority([]AmountNameCondition{
		{Card: "Hunting Party", Amount: 7, Condition: ConditionType{
			"GreaterThan": []byte(`{"first":{"CountDistinctTreasuresInTrash":{}},"second":{"Int":1}}`),
		}},
		{Card: "Patrol", Amount: 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(amounts) != 2 {
		t.Fatalf("expected 2 amount choices, got %d", len(amounts))
	}
	if amounts[0].CardID != "hunting_party" {
		t.Fatalf("expected normalized card ID %q, got %q", "hunting_party", amounts[0].CardID)
	}
	if amounts[0].Amount != 7 {
		t.Fatalf("expected amount 7 preserved, got %d", amounts[0].Amount)
	}
	if !amounts[0].Condition(p, o, k) {
		t.Fatal("expected CountDistinctTreasuresInTrash > 1 to hold for amount condition")
	}
	if amounts[1].Amount != 3 || amounts[1].CardID != "patrol" {
		t.Fatalf("expected patrol/3, got %s/%d", amounts[1].CardID, amounts[1].Amount)
	}
	if !amounts[1].Condition(p, o, k) {
		t.Fatal("expected empty amount condition to mean True")
	}
}

func TestModesAndAmountsUnknownCard(t *testing.T) {
	_, err := ModesToCardPriority([]ModeNameCondition{
		{Card: "no_such_card_wave5", Mode: "x", Condition: ConditionType{"True": []byte("{}")}},
	})
	if err == nil || !strings.Contains(err.Error(), "unknown card") {
		t.Fatalf("expected unknown card error from ModesToCardPriority, got %v", err)
	}
	_, err = AmountsToCardPriority([]AmountNameCondition{
		{Card: "no_such_card_wave5", Amount: 1, Condition: ConditionType{"True": []byte("{}")}},
	})
	if err == nil || !strings.Contains(err.Error(), "unknown card") {
		t.Fatalf("expected unknown card error from AmountsToCardPriority, got %v", err)
	}
}

func TestLoadModeAndAmountLists(t *testing.T) {
	writeTempStrategy(t, "wave5_test_mode_tmp", `[
		{"card": "Pawn", "mode": "+2 Cards", "condition": "True"},
		{"card": "Minion", "mode": "discard_hand"},
		{"card": "Moneylender", "mode": "trash_copper", "condition": {"GreaterThan": {"first": {"CountDistinctTreasuresInTrash": {}}, "second": {"Int": 1}}}}
	]`)
	writeTempStrategy(t, "wave5_test_amount_tmp", `[
		{"card": "Hunting Party", "amount": 7, "condition": {"GreaterThan": {"first": {"CountDistinctTreasuresInTrash": {}}, "second": {"Int": 1}}}},
		{"card": "Patrol", "amount": 3}
	]`)

	modes, err := LoadModeList("wave5_test_mode_tmp")
	if err != nil {
		t.Fatal(err)
	}
	if len(modes) != 3 {
		t.Fatalf("expected 3 mode entries, got %d", len(modes))
	}
	if _, ok := modes[0].Condition["True"]; !ok {
		t.Fatalf("expected string True condition parsed, got %v", modes[0].Condition)
	}
	if modes[0].Mode != "+2 Cards" {
		t.Fatalf("expected mode preserved, got %q", modes[0].Mode)
	}
	// Missing condition field -> True.
	if _, ok := modes[1].Condition["True"]; !ok {
		t.Fatalf("expected missing condition to default to True, got %v", modes[1].Condition)
	}
	if _, ok := modes[2].Condition["GreaterThan"]; !ok {
		t.Fatalf("expected GreaterThan condition parsed, got %v", modes[2].Condition)
	}

	amounts, err := LoadAmountList("wave5_test_amount_tmp")
	if err != nil {
		t.Fatal(err)
	}
	if len(amounts) != 2 {
		t.Fatalf("expected 2 amount entries, got %d", len(amounts))
	}
	if amounts[0].Amount != 7 {
		t.Fatalf("expected amount 7 preserved, got %d", amounts[0].Amount)
	}
	if _, ok := amounts[1].Condition["True"]; !ok {
		t.Fatalf("expected missing condition to default to True, got %v", amounts[1].Condition)
	}

	// Get*List compiles end-to-end (normalization + condition compile).
	p, o, _ := newSchemaTestPlayers()
	k := &core.Kingdom{Trash: map[string]int{"copper": 1, "silver": 1}}
	gotModes, err := GetModeList("wave5_test_mode_tmp")
	if err != nil {
		t.Fatal(err)
	}
	if len(gotModes) != 3 || gotModes[0].CardID != "pawn" || gotModes[0].Mode != "+2 Cards" {
		t.Fatalf("unexpected compiled modes: %+v", gotModes)
	}
	if !gotModes[2].Condition(p, o, k) {
		t.Fatal("expected compiled GreaterThan CountDistinctTreasuresInTrash condition to hold")
	}
	gotAmounts, err := GetAmountList("wave5_test_amount_tmp")
	if err != nil {
		t.Fatal(err)
	}
	if len(gotAmounts) != 2 || gotAmounts[0].CardID != "hunting_party" || gotAmounts[0].Amount != 7 {
		t.Fatalf("unexpected compiled amounts: %+v", gotAmounts)
	}
	if !gotAmounts[1].Condition(p, o, k) {
		t.Fatal("expected missing-condition amount entry to compile as True")
	}
}
