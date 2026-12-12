package autostrategy

import (
	"math/rand"
	"sort"

	"github.com/simeonsteward/dominion_simulator/internal/core"
)

// This file implements the variation operators of the evolutionary
// optimizer in evolve.go. All operators act only on
// core.PlayerPriorities (never on core.Player: fields such as OverpayCap
// live on Player, not on the priorities, so they are out of scope here).
// Every operator is driven by the caller's *rand.Rand so a seeded run is
// fully reproducible.

// ---------------------------------------------------------------------------
// Compiled-condition constructors
//
// Mutations manufacture new core.CardCondition entries, so they need
// compiled conditions built in Go. These mirror the semantics of the
// JSON strategy schema (internal/strategy): True, CountInDeck comparisons
// (a GreaterThanOrEqualTo / EqualTo against an Int) and CountCoin
// (TotalCoinInDeck) comparisons. A nil player never satisfies a
// count/coin condition.
// ---------------------------------------------------------------------------

// trueCondition is the always-true compiled condition (schema "True").
func trueCondition() core.CompiledCondition {
	return func(_ *core.Player, _ *core.Player, _ *core.Kingdom) bool { return true }
}

// neverTrueCondition is the always-false compiled condition. Used by the
// May toggle: because core MayDo honours the FIRST MayPriority entry for
// a card, a never-true entry at the head of the list denies that card's
// optional effect regardless of any later allow entry.
func neverTrueCondition() core.CompiledCondition {
	return func(_ *core.Player, _ *core.Player, _ *core.Kingdom) bool { return false }
}

// countInDeckAtLeast compiles "count of cardID in deck >= n" (schema:
// GreaterThanOrEqualTo{CountInDeck(cardID), Int(n)}).
func countInDeckAtLeast(cardID string, n int) core.CompiledCondition {
	return func(p *core.Player, _ *core.Player, _ *core.Kingdom) bool {
		if p == nil {
			return false
		}
		return p.Cards[cardID] >= n
	}
}

// countInDeckIsZero compiles "count of cardID in deck == 0" (schema:
// EqualTo{CountInDeck(cardID), Int(0)}).
func countInDeckIsZero(cardID string) core.CompiledCondition {
	return func(p *core.Player, _ *core.Player, _ *core.Kingdom) bool {
		if p == nil {
			return false
		}
		return p.Cards[cardID] == 0
	}
}

// coinTotalInDeckAtLeast compiles "total coin value in deck >= n"
// (schema: GreaterThanOrEqualTo{CountCoin, Int(n)}, where CountCoin is
// Player.TotalCoinInDeck).
func coinTotalInDeckAtLeast(n int) core.CompiledCondition {
	return func(p *core.Player, _ *core.Player, _ *core.Kingdom) bool {
		if p == nil {
			return false
		}
		return p.TotalCoinInDeck() >= n
	}
}

// coinGateThresholds are the coin totals an inserted entry may be gated
// on (see randomInsertCondition).
var coinGateThresholds = []int{3, 5, 8}

// randomInsertCondition picks the condition for a newly inserted entry:
// mostly the always-true condition, sometimes a deck/coin gate so the
// evolved population can express "only once I own some" / "only while
// poor/rich" style rules. The count gate is on the inserted card itself.
func randomInsertCondition(rng *rand.Rand, cardID string) core.CompiledCondition {
	switch r := rng.Float64(); {
	case r < 0.60:
		return trueCondition()
	case r < 0.80:
		return countInDeckAtLeast(cardID, 1+rng.Intn(3))
	case r < 0.90:
		return countInDeckIsZero(cardID)
	default:
		return coinTotalInDeckAtLeast(coinGateThresholds[rng.Intn(len(coinGateThresholds))])
	}
}

// ---------------------------------------------------------------------------
// Cloning
// ---------------------------------------------------------------------------

func cloneCardConditions(in []core.CardCondition) []core.CardCondition {
	if in == nil {
		return nil
	}
	out := make([]core.CardCondition, len(in))
	copy(out, in)
	return out
}

func cloneModeChoices(in []core.ModeChoice) []core.ModeChoice {
	if in == nil {
		return nil
	}
	out := make([]core.ModeChoice, len(in))
	copy(out, in)
	return out
}

func cloneAmountChoices(in []core.AmountChoice) []core.AmountChoice {
	if in == nil {
		return nil
	}
	out := make([]core.AmountChoice, len(in))
	copy(out, in)
	return out
}

// ClonePriorities deep-copies p: every priority slice gets its own
// backing array, so mutating the clone (reordering, inserting, removing,
// editing entries) never affects the original. CardCondition and
// ModeChoice/AmountChoice structs are copied by value; their Condition
// funcs are shared closures, which is fine because compiled conditions
// are immutable. A nil p clones to nil.
func ClonePriorities(p *core.PlayerPriorities) *core.PlayerPriorities {
	if p == nil {
		return nil
	}
	return &core.PlayerPriorities{
		Name:                      p.Name,
		BuyPriority:               cloneCardConditions(p.BuyPriority),
		ActionPlayPriority:        cloneCardConditions(p.ActionPlayPriority),
		TreasurePlayPriority:      cloneCardConditions(p.TreasurePlayPriority),
		NightPlayPriority:         cloneCardConditions(p.NightPlayPriority),
		EventBuyPriority:          cloneCardConditions(p.EventBuyPriority),
		ProjectBuyPriority:        cloneCardConditions(p.ProjectBuyPriority),
		SpendFavors:               p.SpendFavors,
		DiscardPriority:           cloneCardConditions(p.DiscardPriority),
		TrashPriority:             cloneCardConditions(p.TrashPriority),
		MandatoryDiscardPriority:  cloneCardConditions(p.MandatoryDiscardPriority),
		BeneficialDiscardPriority: cloneCardConditions(p.BeneficialDiscardPriority),
		MandatoryTrashPriority:    cloneCardConditions(p.MandatoryTrashPriority),
		BeneficialTrashPriority:   cloneCardConditions(p.BeneficialTrashPriority),
		MayPriority:               cloneCardConditions(p.MayPriority),
		ModePriority:              cloneModeChoices(p.ModePriority),
		AmountPriority:            cloneAmountChoices(p.AmountPriority),
	}
}

// ---------------------------------------------------------------------------
// CardCondition lists
//
// All thirteen []core.CardCondition fields of PlayerPriorities, as
// pointers to the slice header so mutators can swap/move/insert/remove
// in place. The first three (Buy/Action/Treasure) are the core lists:
// the remove mutator never empties them below one entry. The rest are
// optional lists that may be emptied. ModePriority/AmountPriority have
// different element types and are handled separately (mode mutator,
// crossover, cloning).
// ---------------------------------------------------------------------------

type cardConditionList struct {
	core bool // core list: removal must keep at least one entry
	list *[]core.CardCondition
}

func cardConditionLists(p *core.PlayerPriorities) []cardConditionList {
	return []cardConditionList{
		{core: true, list: &p.BuyPriority},
		{core: true, list: &p.ActionPlayPriority},
		{core: true, list: &p.TreasurePlayPriority},
		{core: false, list: &p.NightPlayPriority},
		{core: false, list: &p.EventBuyPriority},
		{core: false, list: &p.ProjectBuyPriority},
		{core: false, list: &p.DiscardPriority},
		{core: false, list: &p.TrashPriority},
		{core: false, list: &p.MandatoryDiscardPriority},
		{core: false, list: &p.BeneficialDiscardPriority},
		{core: false, list: &p.MandatoryTrashPriority},
		{core: false, list: &p.BeneficialTrashPriority},
		{core: false, list: &p.MayPriority},
	}
}

// pickList returns a uniformly random list satisfying eligible, or
// (_, false) when no list qualifies.
func pickList(rng *rand.Rand, p *core.PlayerPriorities, eligible func(cardConditionList) bool) (cardConditionList, bool) {
	lists := cardConditionLists(p)
	var candidates []cardConditionList
	for _, l := range lists {
		if eligible(l) {
			candidates = append(candidates, l)
		}
	}
	if len(candidates) == 0 {
		return cardConditionList{}, false
	}
	return candidates[rng.Intn(len(candidates))], true
}

// ---------------------------------------------------------------------------
// Individual mutators. Each returns whether it actually applied a change.
// ---------------------------------------------------------------------------

// mutateSwap exchanges two entries of a random list that has at least
// two entries.
func mutateSwap(rng *rand.Rand, p *core.PlayerPriorities) bool {
	l, ok := pickList(rng, p, func(l cardConditionList) bool { return len(*l.list) >= 2 })
	if !ok {
		return false
	}
	s := *l.list
	i := rng.Intn(len(s))
	j := rng.Intn(len(s))
	if i == j {
		j = (i + 1) % len(s)
	}
	s[i], s[j] = s[j], s[i]
	return true
}

// mutateMove relocates one entry of a random list (length >= 2) to a
// different random position in the same list.
func mutateMove(rng *rand.Rand, p *core.PlayerPriorities) bool {
	l, ok := pickList(rng, p, func(l cardConditionList) bool { return len(*l.list) >= 2 })
	if !ok {
		return false
	}
	s := *l.list
	i := rng.Intn(len(s))
	j := rng.Intn(len(s))
	if i == j {
		j = (i + 1) % len(s)
	}
	entry := s[i]
	s = append(s[:i], s[i+1:]...)
	s = append(s, core.CardCondition{})
	copy(s[j+1:], s[j:])
	s[j] = entry
	*l.list = s
	return true
}

// mutateInsert inserts a card drawn from pool into a random
// CardCondition list at a random position. The new entry's condition is
// usually always-true, sometimes a count/coin gate (see
// randomInsertCondition). Lists with Mode/Amount element types are not
// used here.
func mutateInsert(rng *rand.Rand, p *core.PlayerPriorities, pool []string) bool {
	if len(pool) == 0 {
		return false
	}
	l, ok := pickList(rng, p, func(cardConditionList) bool { return true })
	if !ok {
		return false
	}
	cardID := pool[rng.Intn(len(pool))]
	entry := core.CardCondition{CardID: cardID, Condition: randomInsertCondition(rng, cardID)}
	s := *l.list
	pos := rng.Intn(len(s) + 1)
	s = append(s, core.CardCondition{})
	copy(s[pos+1:], s[pos:])
	s[pos] = entry
	*l.list = s
	return true
}

// mutateRemove deletes a random entry of a random non-empty list. Core
// lists (Buy/Action/Treasure) are never emptied below one entry;
// optional lists may become empty.
func mutateRemove(rng *rand.Rand, p *core.PlayerPriorities) bool {
	l, ok := pickList(rng, p, func(l cardConditionList) bool {
		n := len(*l.list)
		if l.core {
			return n > 1
		}
		return n >= 1
	})
	if !ok {
		return false
	}
	s := *l.list
	i := rng.Intn(len(s))
	*l.list = append(s[:i], s[i+1:]...)
	return true
}

// mutateToggleMay flips the effective May decision for a random pool
// card: it inserts a never-true entry at the head of MayPriority, and
// since MayDo honours the first entry for a card, that card's optional
// effect is now denied. (Repeated toggles stack further deny entries at
// the head; evolution and crossover can still discard them.)
func mutateToggleMay(rng *rand.Rand, p *core.PlayerPriorities, pool []string) bool {
	if len(pool) == 0 {
		return false
	}
	cardID := pool[rng.Intn(len(pool))]
	entry := core.CardCondition{CardID: cardID, Condition: neverTrueCondition()}
	p.MayPriority = append([]core.CardCondition{entry}, p.MayPriority...)
	return true
}

// mutateFlipSpendFavors toggles the SpendFavors flag.
func mutateFlipSpendFavors(_ *rand.Rand, p *core.PlayerPriorities) bool {
	p.SpendFavors = !p.SpendFavors
	return true
}

// eligibleModeCards returns, sorted, the cards in modesByCard that offer
// at least one mode. Sorting keeps Mutate deterministic for a given seed
// (Go map iteration order must never leak into the rng stream).
func eligibleModeCards(modesByCard map[string][]string) []string {
	var cards []string
	for cardID, modes := range modesByCard {
		if len(modes) > 0 {
			cards = append(cards, cardID)
		}
	}
	sort.Strings(cards)
	return cards
}

// mutateMode inserts or changes a ModePriority entry: pick a random card
// that has modes on offer and a random mode for it. If an entry for the
// card already exists, the first such entry's mode is changed (its
// condition kept); otherwise a new always-true entry is inserted at a
// random position.
func mutateMode(rng *rand.Rand, p *core.PlayerPriorities, modesByCard map[string][]string) bool {
	cards := eligibleModeCards(modesByCard)
	if len(cards) == 0 {
		return false
	}
	cardID := cards[rng.Intn(len(cards))]
	modes := modesByCard[cardID]
	mode := modes[rng.Intn(len(modes))]
	for i := range p.ModePriority {
		if p.ModePriority[i].CardID == cardID {
			p.ModePriority[i].Mode = mode
			return true
		}
	}
	entry := core.ModeChoice{
		CardCondition: core.CardCondition{CardID: cardID, Condition: trueCondition()},
		Mode:          mode,
	}
	pos := rng.Intn(len(p.ModePriority) + 1)
	p.ModePriority = append(p.ModePriority, core.ModeChoice{})
	copy(p.ModePriority[pos+1:], p.ModePriority[pos:])
	p.ModePriority[pos] = entry
	return true
}

// mutateStructural applies one uniformly random structural mutator:
// swap, move, remove, or (when pool is non-empty) insert.
func mutateStructural(rng *rand.Rand, p *core.PlayerPriorities, pool []string) bool {
	ops := []func() bool{
		func() bool { return mutateSwap(rng, p) },
		func() bool { return mutateMove(rng, p) },
		func() bool { return mutateRemove(rng, p) },
	}
	if len(pool) > 0 {
		ops = append(ops, func() bool { return mutateInsert(rng, p, pool) })
	}
	return ops[rng.Intn(len(ops))]()
}

// Mutate applies 1-3 random mutators to p in place. Each application is
// chosen by weight: structural mutators (swap/move/insert/remove) 70%,
// toggles (May deny-toggle or SpendFavors flip) 15%, and mode mutation
// 15% when modesByCard offers any modes; without modes the structural
// share absorbs the mode share (85%). pool supplies candidate card IDs
// for inserts and May toggles; an empty pool disables those mutators.
// A nil rng or nil p is a no-op.
func Mutate(rng *rand.Rand, p *core.PlayerPriorities, pool []string, modesByCard map[string][]string) {
	if rng == nil || p == nil {
		return
	}
	hasModes := len(eligibleModeCards(modesByCard)) > 0
	n := 1 + rng.Intn(3)
	for k := 0; k < n; k++ {
		switch r := rng.Float64(); {
		case hasModes && r < 0.15:
			mutateMode(rng, p, modesByCard)
		case r < 0.30:
			if len(pool) > 0 && rng.Float64() < 0.5 {
				mutateToggleMay(rng, p, pool)
			} else {
				mutateFlipSpendFavors(rng, p)
			}
		default:
			mutateStructural(rng, p, pool)
		}
	}
}

// ---------------------------------------------------------------------------
// Crossover
// ---------------------------------------------------------------------------

// Crossover builds a child of a and b by uniform per-list choice: every
// priority list (all thirteen CardCondition lists plus ModePriority and
// AmountPriority), the Name, and SpendFavors are each taken wholesale
// from a randomly chosen parent, independently per list. Lists are
// cloned, so mutating the child never disturbs either parent.
//
// A nil parent contributes nothing: Crossover(rng, nil, b) is a clone of
// b (and vice versa); two nils give nil. A nil rng degenerates to
// cloning a ("all lists from a").
func Crossover(rng *rand.Rand, a, b *core.PlayerPriorities) *core.PlayerPriorities {
	if a == nil {
		return ClonePriorities(b)
	}
	if b == nil {
		return ClonePriorities(a)
	}
	if rng == nil {
		return ClonePriorities(a)
	}
	fromA := func() bool { return rng.Intn(2) == 0 }
	pickConditions := func(x, y []core.CardCondition) []core.CardCondition {
		if fromA() {
			return cloneCardConditions(x)
		}
		return cloneCardConditions(y)
	}

	child := &core.PlayerPriorities{}
	if fromA() {
		child.Name = a.Name
		child.SpendFavors = a.SpendFavors
	} else {
		child.Name = b.Name
		child.SpendFavors = b.SpendFavors
	}
	child.BuyPriority = pickConditions(a.BuyPriority, b.BuyPriority)
	child.ActionPlayPriority = pickConditions(a.ActionPlayPriority, b.ActionPlayPriority)
	child.TreasurePlayPriority = pickConditions(a.TreasurePlayPriority, b.TreasurePlayPriority)
	child.NightPlayPriority = pickConditions(a.NightPlayPriority, b.NightPlayPriority)
	child.EventBuyPriority = pickConditions(a.EventBuyPriority, b.EventBuyPriority)
	child.ProjectBuyPriority = pickConditions(a.ProjectBuyPriority, b.ProjectBuyPriority)
	child.DiscardPriority = pickConditions(a.DiscardPriority, b.DiscardPriority)
	child.TrashPriority = pickConditions(a.TrashPriority, b.TrashPriority)
	child.MandatoryDiscardPriority = pickConditions(a.MandatoryDiscardPriority, b.MandatoryDiscardPriority)
	child.BeneficialDiscardPriority = pickConditions(a.BeneficialDiscardPriority, b.BeneficialDiscardPriority)
	child.MandatoryTrashPriority = pickConditions(a.MandatoryTrashPriority, b.MandatoryTrashPriority)
	child.BeneficialTrashPriority = pickConditions(a.BeneficialTrashPriority, b.BeneficialTrashPriority)
	child.MayPriority = pickConditions(a.MayPriority, b.MayPriority)
	if fromA() {
		child.ModePriority = cloneModeChoices(a.ModePriority)
	} else {
		child.ModePriority = cloneModeChoices(b.ModePriority)
	}
	if fromA() {
		child.AmountPriority = cloneAmountChoices(a.AmountPriority)
	} else {
		child.AmountPriority = cloneAmountChoices(b.AmountPriority)
	}
	return child
}
