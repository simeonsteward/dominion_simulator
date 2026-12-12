package strategy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/simeonsteward/dominion_simulator/internal/core"
)

type NameCondition struct {
	Card      string        `json:"card"`
	Condition ConditionType `json:"condition"`
}

// ModeNameCondition is the JSON form of a core.ModeChoice entry (Wave 5
// choice policy): "card" is normalized like NameCondition.Card, "mode" is
// preserved verbatim, and a missing "condition" field means True.
type ModeNameCondition struct {
	Card      string        `json:"card"`
	Mode      string        `json:"mode"`
	Condition ConditionType `json:"condition"`
}

// AmountNameCondition is the JSON form of a core.AmountChoice entry
// (Wave 5 choice policy): "card" is normalized like NameCondition.Card,
// "amount" is preserved verbatim, and a missing "condition" field means
// True.
type AmountNameCondition struct {
	Card      string        `json:"card"`
	Amount    int           `json:"amount"`
	Condition ConditionType `json:"condition"`
}

type ConditionType map[string]json.RawMessage
type ConditionValue map[string]json.RawMessage

func normalizeCardID(cardID string) string {
	cardID = strings.ToLower(strings.TrimSpace(cardID))
	cardID = strings.ReplaceAll(cardID, " ", "_")
	return cardID
}

func parseConditionType(raw json.RawMessage) (ConditionType, error) {
	// Rust serde external-tagged enum may serialize unit variants as strings, e.g. "True".
	var unit string
	if err := json.Unmarshal(raw, &unit); err == nil {
		return ConditionType{unit: json.RawMessage(`{}`)}, nil
	}
	var asObj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &asObj); err != nil {
		return nil, err
	}
	return ConditionType(asObj), nil
}

// parseConditionTypeOrTrue is parseConditionType with a missing condition
// (absent field or JSON null) treated as True, mirroring the unit-variant
// handling in parseConditionType. Used by the mode/amount loaders.
func parseConditionTypeOrTrue(raw json.RawMessage) (ConditionType, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ConditionType{"True": json.RawMessage(`{}`)}, nil
	}
	return parseConditionType(raw)
}

// compileConditionOrTrue compiles ct, treating an empty ConditionType
// (e.g. a hand-built ModeNameCondition/AmountNameCondition with no
// Condition set) as True.
func compileConditionOrTrue(ct ConditionType) (core.CompiledCondition, error) {
	if len(ct) == 0 {
		return CompileCondition(ConditionType{"True": json.RawMessage(`{}`)})
	}
	return CompileCondition(ct)
}

func parseConditionValue(raw json.RawMessage) (ConditionValue, error) {
	// Rust unit variants can arrive as strings, e.g. "CountCoin".
	var unit string
	if err := json.Unmarshal(raw, &unit); err == nil {
		return ConditionValue{unit: json.RawMessage(`{}`)}, nil
	}
	var asObj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &asObj); err != nil {
		return nil, err
	}
	return ConditionValue(asObj), nil
}

func valueFunc(v ConditionValue) (func(*core.Player, *core.Player, *core.Kingdom) int, error) {
	if raw, ok := v["Int"]; ok {
		var i int
		if err := json.Unmarshal(raw, &i); err != nil {
			return nil, err
		}
		return func(_ *core.Player, _ *core.Player, _ *core.Kingdom) int { return i }, nil
	}
	if raw, ok := v["CountInDeck"]; ok {
		var cardID string
		if err := json.Unmarshal(raw, &cardID); err != nil {
			return nil, err
		}
		cardID = normalizeCardID(cardID)
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int { return p.Cards[cardID] }, nil
	}
	if raw, ok := v["CountTypeInDeck"]; ok {
		var ct core.CardType
		if err := json.Unmarshal(raw, &ct); err != nil {
			return nil, err
		}
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			total := 0
			for cardID, qty := range p.Cards {
				if core.MustCard(cardID).HasType(ct) {
					total += qty
				}
			}
			return total
		}, nil
	}
	if raw, ok := v["CountInSupply"]; ok {
		var cardID string
		if err := json.Unmarshal(raw, &cardID); err != nil {
			return nil, err
		}
		cardID = normalizeCardID(cardID)
		return func(_ *core.Player, _ *core.Player, k *core.Kingdom) int {
			if k == nil {
				return 0
			}
			// Queue-aware (ordered piles have no Supply entries).
			return k.PileCountFor(cardID)
		}, nil
	}
	if _, ok := v["CountAllCardsInDeck"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			t := 0
			for _, qty := range p.Cards {
				t += qty
			}
			return t
		}, nil
	}
	if _, ok := v["CountVp"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int { return p.VP() }, nil
	}
	if _, ok := v["CountOpponentVp"]; ok {
		return func(_ *core.Player, o *core.Player, _ *core.Kingdom) int {
			if o == nil {
				return 0
			}
			return o.VP()
		}, nil
	}
	if _, ok := v["CountCoin"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int { return p.TotalCoinInDeck() }, nil
	}
	if _, ok := v["CountPotions"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return p.Potions
		}, nil
	}
	if _, ok := v["CountDebt"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return p.Debt
		}, nil
	}
	if _, ok := v["CountCoffers"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return p.Coffers
		}, nil
	}
	if _, ok := v["CountVillagers"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return p.Villagers
		}, nil
	}
	if _, ok := v["CountFavors"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return p.Favors
		}, nil
	}
	if _, ok := v["CountExile"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return len(p.Exile)
		}, nil
	}
	if _, ok := v["CountTavern"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return len(p.TavernMat)
		}, nil
	}
	if _, ok := v["CountGainedThisTurn"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return len(p.GainedThisTurn)
		}, nil
	}
	if _, ok := v["CountBoughtThisTurn"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return len(p.BoughtThisTurn)
		}, nil
	}
	if _, ok := v["CountCardsInPlay"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return len(p.CardsInPlay)
		}, nil
	}
	if raw, ok := v["CountCardInPlay"]; ok {
		var cardID string
		if err := json.Unmarshal(raw, &cardID); err != nil {
			return nil, err
		}
		cardID = normalizeCardID(cardID)
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			n := 0
			for _, id := range p.CardsInPlay {
				if id == cardID {
					n++
				}
			}
			return n
		}, nil
	}
	if _, ok := v["CountDistinctInPlay"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			seen := make(map[string]struct{}, len(p.CardsInPlay))
			for _, id := range p.CardsInPlay {
				seen[id] = struct{}{}
			}
			return len(seen)
		}, nil
	}
	if _, ok := v["CountHand"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			t := 0
			for _, qty := range p.Hand {
				t += qty
			}
			return t
		}, nil
	}
	if _, ok := v["CountActions"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return p.Actions
		}, nil
	}
	if _, ok := v["CountBuysNow"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return p.Buys
		}, nil
	}
	if _, ok := v["CountCoinsNow"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return p.Coins
		}, nil
	}
	if _, ok := v["CountTurnNumber"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			return p.TurnNumber
		}, nil
	}
	if _, ok := v["CountEmptyPiles"]; ok {
		return func(_ *core.Player, _ *core.Player, k *core.Kingdom) int {
			if k == nil {
				return 0
			}
			n := 0
			for _, pile := range k.Supply {
				if pile != nil && pile.Count <= 0 {
					n++
				}
			}
			return n
		}, nil
	}
	if _, ok := v["CountOpponentHand"]; ok {
		return func(_ *core.Player, o *core.Player, _ *core.Kingdom) int {
			if o == nil {
				return 0
			}
			t := 0
			for _, qty := range o.Hand {
				t += qty
			}
			return t
		}, nil
	}
	if _, ok := v["JourneyFaceUp"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p != nil && p.JourneyFaceUp {
				return 1
			}
			return 0
		}, nil
	}
	if _, ok := v["CountDistinctNamesInDeck"]; ok {
		return func(p *core.Player, _ *core.Player, _ *core.Kingdom) int {
			if p == nil {
				return 0
			}
			n := 0
			for _, qty := range p.Cards {
				if qty > 0 {
					n++
				}
			}
			return n
		}, nil
	}
	if _, ok := v["CountDistinctTreasuresInTrash"]; ok {
		return func(_ *core.Player, _ *core.Player, k *core.Kingdom) int {
			if k == nil {
				return 0
			}
			n := 0
			for cardID, qty := range k.Trash {
				if qty > 0 && core.IsCard(cardID) && core.MustCard(cardID).HasType(core.CardTypeTreasure) {
					n++
				}
			}
			return n
		}, nil
	}
	if _, ok := v["CountCardsInTrash"]; ok {
		return func(_ *core.Player, _ *core.Player, k *core.Kingdom) int {
			if k == nil {
				return 0
			}
			t := 0
			for _, qty := range k.Trash {
				if qty > 0 {
					t += qty
				}
			}
			return t
		}, nil
	}
	if _, ok := v["CountDistinctInTrash"]; ok {
		return func(_ *core.Player, _ *core.Player, k *core.Kingdom) int {
			if k == nil {
				return 0
			}
			n := 0
			for _, qty := range k.Trash {
				if qty > 0 {
					n++
				}
			}
			return n
		}, nil
	}
	return nil, fmt.Errorf("unsupported condition value")
}

func parseBinary(ct ConditionType, key string) (ConditionValue, ConditionValue, bool) {
	raw, ok := ct[key]
	if !ok {
		return nil, nil, false
	}
	var vals struct {
		First  json.RawMessage `json:"first"`
		Second json.RawMessage `json:"second"`
	}
	if err := json.Unmarshal(raw, &vals); err != nil {
		return nil, nil, false
	}
	first, err := parseConditionValue(vals.First)
	if err != nil {
		return nil, nil, false
	}
	second, err := parseConditionValue(vals.Second)
	if err != nil {
		return nil, nil, false
	}
	return first, second, true
}

func CompileCondition(ct ConditionType) (core.CompiledCondition, error) {
	if _, ok := ct["True"]; ok {
		return func(_ *core.Player, _ *core.Player, _ *core.Kingdom) bool { return true }, nil
	}
	buildCmp := func(first, second ConditionValue, cmp func(int, int) bool) (core.CompiledCondition, error) {
		f, err := valueFunc(first)
		if err != nil {
			return nil, err
		}
		s, err := valueFunc(second)
		if err != nil {
			return nil, err
		}
		return func(p *core.Player, o *core.Player, k *core.Kingdom) bool { return cmp(f(p, o, k), s(p, o, k)) }, nil
	}
	if f, s, ok := parseBinary(ct, "EqualTo"); ok {
		return buildCmp(f, s, func(a, b int) bool { return a == b })
	}
	if f, s, ok := parseBinary(ct, "NotEqualTo"); ok {
		return buildCmp(f, s, func(a, b int) bool { return a != b })
	}
	if f, s, ok := parseBinary(ct, "GreaterThan"); ok {
		return buildCmp(f, s, func(a, b int) bool { return a > b })
	}
	if f, s, ok := parseBinary(ct, "GreaterThanOrEqualTo"); ok {
		return buildCmp(f, s, func(a, b int) bool { return a >= b })
	}
	if f, s, ok := parseBinary(ct, "LessThan"); ok {
		return buildCmp(f, s, func(a, b int) bool { return a < b })
	}
	if f, s, ok := parseBinary(ct, "LessThanOrEqualTo"); ok {
		return buildCmp(f, s, func(a, b int) bool { return a <= b })
	}
	return nil, fmt.Errorf("unsupported condition type")
}

func NamedToCardPriority(named []NameCondition) ([]core.CardCondition, error) {
	out := make([]core.CardCondition, 0, len(named))
	for _, n := range named {
		cardID := normalizeCardID(n.Card)
		if !core.IsCard(cardID) {
			return nil, fmt.Errorf("unknown card %s", n.Card)
		}
		compiled, err := CompileCondition(n.Condition)
		if err != nil {
			return nil, err
		}
		out = append(out, core.CardCondition{CardID: cardID, Condition: compiled})
	}
	return out, nil
}

// ModesToCardPriority converts named mode choices to compiled
// core.ModeChoice entries, mirroring NamedToCardPriority: card IDs are
// normalized, unknown cards are an error, and each Condition is compiled
// (an empty Condition means True). Mode strings are preserved verbatim.
// Semantics in core: ChooseMode returns the Mode of the first entry for
// the card whose Condition is true (default if none match).
func ModesToCardPriority(named []ModeNameCondition) ([]core.ModeChoice, error) {
	out := make([]core.ModeChoice, 0, len(named))
	for _, n := range named {
		cardID := normalizeCardID(n.Card)
		if !core.IsCard(cardID) {
			return nil, fmt.Errorf("unknown card %s", n.Card)
		}
		compiled, err := compileConditionOrTrue(n.Condition)
		if err != nil {
			return nil, err
		}
		out = append(out, core.ModeChoice{
			CardCondition: core.CardCondition{CardID: cardID, Condition: compiled},
			Mode:          n.Mode,
		})
	}
	return out, nil
}

// AmountsToCardPriority converts named amount choices to compiled
// core.AmountChoice entries, mirroring NamedToCardPriority: card IDs are
// normalized, unknown cards are an error, and each Condition is compiled
// (an empty Condition means True). Amounts are preserved verbatim.
// Semantics in core: ChooseAmount returns the Amount of the first entry
// for the card whose Condition is true (clamped default if none match).
func AmountsToCardPriority(named []AmountNameCondition) ([]core.AmountChoice, error) {
	out := make([]core.AmountChoice, 0, len(named))
	for _, n := range named {
		cardID := normalizeCardID(n.Card)
		if !core.IsCard(cardID) {
			return nil, fmt.Errorf("unknown card %s", n.Card)
		}
		compiled, err := compileConditionOrTrue(n.Condition)
		if err != nil {
			return nil, err
		}
		out = append(out, core.AmountChoice{
			CardCondition: core.CardCondition{CardID: cardID, Condition: compiled},
			Amount:        n.Amount,
		})
	}
	return out, nil
}

func strategyPath(name string) string {
	return filepath.Join("strategies", strings.TrimSpace(name)+".json")
}

func resolveStrategyPath(name string) string {
	rel := strategyPath(name)
	if _, err := os.Stat(rel); err == nil {
		return rel
	}
	wd, err := os.Getwd()
	if err != nil {
		return rel
	}
	cur := wd
	for {
		candidate := filepath.Join(cur, rel)
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return rel
}

func LoadPriorityList(name string) ([]NameCondition, error) {
	b, err := os.ReadFile(resolveStrategyPath(name))
	if err != nil {
		return nil, err
	}
	var rawItems []struct {
		Card      string          `json:"card"`
		Condition json.RawMessage `json:"condition"`
	}
	if err := json.Unmarshal(b, &rawItems); err != nil {
		return nil, err
	}
	out := make([]NameCondition, 0, len(rawItems))
	for _, item := range rawItems {
		condition, err := parseConditionType(item.Condition)
		if err != nil {
			return nil, err
		}
		out = append(out, NameCondition{
			Card:      item.Card,
			Condition: condition,
		})
	}
	return out, nil
}

func GetPriorityList(name string) ([]core.CardCondition, error) {
	named, err := LoadPriorityList(name)
	if err != nil {
		return nil, err
	}
	return NamedToCardPriority(named)
}

// LoadModeList loads a mode-choice strategy list (strategies/<name>.json)
// mirroring LoadPriorityList, except a missing condition field is treated
// as True (see parseConditionTypeOrTrue).
func LoadModeList(name string) ([]ModeNameCondition, error) {
	b, err := os.ReadFile(resolveStrategyPath(name))
	if err != nil {
		return nil, err
	}
	var rawItems []struct {
		Card      string          `json:"card"`
		Mode      string          `json:"mode"`
		Condition json.RawMessage `json:"condition"`
	}
	if err := json.Unmarshal(b, &rawItems); err != nil {
		return nil, err
	}
	out := make([]ModeNameCondition, 0, len(rawItems))
	for _, item := range rawItems {
		condition, err := parseConditionTypeOrTrue(item.Condition)
		if err != nil {
			return nil, err
		}
		out = append(out, ModeNameCondition{
			Card:      item.Card,
			Mode:      item.Mode,
			Condition: condition,
		})
	}
	return out, nil
}

// LoadAmountList loads an amount-choice strategy list
// (strategies/<name>.json) mirroring LoadPriorityList, except a missing
// condition field is treated as True (see parseConditionTypeOrTrue).
func LoadAmountList(name string) ([]AmountNameCondition, error) {
	b, err := os.ReadFile(resolveStrategyPath(name))
	if err != nil {
		return nil, err
	}
	var rawItems []struct {
		Card      string          `json:"card"`
		Amount    int             `json:"amount"`
		Condition json.RawMessage `json:"condition"`
	}
	if err := json.Unmarshal(b, &rawItems); err != nil {
		return nil, err
	}
	out := make([]AmountNameCondition, 0, len(rawItems))
	for _, item := range rawItems {
		condition, err := parseConditionTypeOrTrue(item.Condition)
		if err != nil {
			return nil, err
		}
		out = append(out, AmountNameCondition{
			Card:      item.Card,
			Amount:    item.Amount,
			Condition: condition,
		})
	}
	return out, nil
}

// GetModeList loads and compiles a mode-choice strategy list, mirroring
// GetPriorityList.
func GetModeList(name string) ([]core.ModeChoice, error) {
	named, err := LoadModeList(name)
	if err != nil {
		return nil, err
	}
	return ModesToCardPriority(named)
}

// GetAmountList loads and compiles an amount-choice strategy list,
// mirroring GetPriorityList.
func GetAmountList(name string) ([]core.AmountChoice, error) {
	named, err := LoadAmountList(name)
	if err != nil {
		return nil, err
	}
	return AmountsToCardPriority(named)
}

func SavePriorityList(priority []NameCondition, name string) error {
	b, err := json.MarshalIndent(priority, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(resolveStrategyPath(name), b, 0o644)
}
