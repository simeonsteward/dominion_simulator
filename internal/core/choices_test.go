package core

import (
	"math/rand"
	"testing"
)

// Tests for the Wave-5 choice policy (choices.go): MayDo, ChooseMode,
// ChooseAmount, TrashPickIsExplicit, and the Chapel/Forager exemplar
// migrations. Helpers always() (game_test.go), neverCond()
// (hooks_test.go) and newTestPlayers() (cards_base_test.go) are reused.

func choiceTestPlayer(prio *PlayerPriorities) *Player {
	return NewPlayer("choice", prio, rand.New(rand.NewSource(1)))
}

func TestMayDoChoicePolicy(t *testing.T) {
	opp := choiceTestPlayer(testPriorities())
	k := NewKingdom(2)

	// No entry: defaultAllow wins, both ways; nil Priorities likewise.
	p := choiceTestPlayer(&PlayerPriorities{Name: "x"})
	if !p.MayDo("smithy", opp, k, true) {
		t.Fatal("no MayPriority entry: expected defaultAllow=true")
	}
	if p.MayDo("smithy", opp, k, false) {
		t.Fatal("no MayPriority entry: expected defaultAllow=false")
	}
	pNil := choiceTestPlayer(nil)
	if !pNil.MayDo("smithy", opp, k, true) || pNil.MayDo("smithy", opp, k, false) {
		t.Fatal("nil Priorities: expected defaultAllow both ways")
	}
	var pNone *Player
	if !pNone.MayDo("smithy", nil, nil, true) || pNone.MayDo("smithy", nil, nil, false) {
		t.Fatal("nil player: expected defaultAllow both ways")
	}

	// First entry for the card decides, whatever its result.
	pFirstTrue := choiceTestPlayer(&PlayerPriorities{MayPriority: []CardCondition{
		{CardID: "smithy", Condition: always()},
		{CardID: "smithy", Condition: neverCond()},
	}})
	if !pFirstTrue.MayDo("smithy", opp, k, false) {
		t.Fatal("first entry true: expected allow despite later false entry and default false")
	}
	pFirstFalse := choiceTestPlayer(&PlayerPriorities{MayPriority: []CardCondition{
		{CardID: "smithy", Condition: neverCond()},
		{CardID: "smithy", Condition: always()},
	}})
	if pFirstFalse.MayDo("smithy", opp, k, true) {
		t.Fatal("first entry false: expected deny despite later true entry and default true")
	}

	// Entries for other cards are ignored.
	pOther := choiceTestPlayer(&PlayerPriorities{MayPriority: []CardCondition{
		{CardID: "village", Condition: neverCond()},
	}})
	if !pOther.MayDo("smithy", opp, k, true) {
		t.Fatal("entry for another card: expected defaultAllow")
	}

	// Conditional entry (CountInDeck-style): allow only with 2+ Estates owned.
	atLeast2Estates := func(pl *Player, _ *Player, _ *Kingdom) bool {
		return pl.Cards["estate"] >= 2
	}
	pCond := choiceTestPlayer(&PlayerPriorities{MayPriority: []CardCondition{
		{CardID: "chapel", Condition: atLeast2Estates},
	}})
	pCond.Cards["estate"] = 1
	if pCond.MayDo("chapel", opp, k, true) {
		t.Fatal("conditional deny (1 estate): expected false from first entry, not default true")
	}
	pCond.Cards["estate"] = 2
	if !pCond.MayDo("chapel", opp, k, false) {
		t.Fatal("conditional allow (2 estates): expected true from first entry, not default false")
	}
	// Nil opponent/kingdom are passed through to conditions safely here.
	if !pCond.MayDo("chapel", nil, nil, false) {
		t.Fatal("nil opponent/kingdom: conditional allow should still evaluate")
	}
}

func TestChooseModeChoicePolicy(t *testing.T) {
	opp := choiceTestPlayer(testPriorities())
	k := NewKingdom(2)

	// Fallthrough: first true entry for the card wins.
	p := choiceTestPlayer(&PlayerPriorities{ModePriority: []ModeChoice{
		{CardCondition: CardCondition{CardID: "minion", Condition: neverCond()}, Mode: "attack"},
		{CardCondition: CardCondition{CardID: "village", Condition: always()}, Mode: "other"},
		{CardCondition: CardCondition{CardID: "minion", Condition: always()}, Mode: "discard"},
		{CardCondition: CardCondition{CardID: "minion", Condition: always()}, Mode: "later"},
	}})
	if got := p.ChooseMode("minion", opp, k, "default"); got != "discard" {
		t.Fatalf("ChooseMode fallthrough: got %q, want %q", got, "discard")
	}

	// No true entry for the card: default.
	pNone := choiceTestPlayer(&PlayerPriorities{ModePriority: []ModeChoice{
		{CardCondition: CardCondition{CardID: "minion", Condition: neverCond()}, Mode: "attack"},
	}})
	if got := pNone.ChooseMode("minion", opp, k, "default"); got != "default" {
		t.Fatalf("ChooseMode no true entry: got %q, want default", got)
	}
	if got := pNone.ChooseMode("count", opp, k, "default"); got != "default" {
		t.Fatalf("ChooseMode other card: got %q, want default", got)
	}

	// Conditional mode (CountInDeck-style on estate count).
	atLeast2Estates := func(pl *Player, _ *Player, _ *Kingdom) bool {
		return pl.Cards["estate"] >= 2
	}
	pCond := choiceTestPlayer(&PlayerPriorities{ModePriority: []ModeChoice{
		{CardCondition: CardCondition{CardID: "count", Condition: atLeast2Estates}, Mode: "trash_hand"},
		{CardCondition: CardCondition{CardID: "count", Condition: always()}, Mode: "coins"},
	}})
	pCond.Cards["estate"] = 2
	if got := pCond.ChooseMode("count", opp, k, "default"); got != "trash_hand" {
		t.Fatalf("ChooseMode conditional true: got %q, want trash_hand", got)
	}
	pCond.Cards["estate"] = 0
	if got := pCond.ChooseMode("count", nil, nil, "default"); got != "coins" {
		t.Fatalf("ChooseMode conditional fallthrough: got %q, want coins", got)
	}

	// Nil Priorities / nil player: default.
	if got := choiceTestPlayer(nil).ChooseMode("minion", opp, k, "default"); got != "default" {
		t.Fatalf("ChooseMode nil Priorities: got %q, want default", got)
	}
	var pNonePlayer *Player
	if got := pNonePlayer.ChooseMode("minion", nil, nil, "default"); got != "default" {
		t.Fatalf("ChooseMode nil player: got %q, want default", got)
	}
}

func TestChooseAmountChoicePolicy(t *testing.T) {
	opp := choiceTestPlayer(testPriorities())
	k := NewKingdom(2)

	entry := func(cardID string, cond CompiledCondition, amount int) AmountChoice {
		return AmountChoice{CardCondition: CardCondition{CardID: cardID, Condition: cond}, Amount: amount}
	}

	// First true entry wins; false entries fall through.
	p := choiceTestPlayer(&PlayerPriorities{AmountPriority: []AmountChoice{
		entry("chapel", neverCond(), 1),
		entry("chapel", always(), 3),
		entry("chapel", always(), 4),
	}})
	if got := p.ChooseAmount("chapel", opp, k, 4, 0); got != 3 {
		t.Fatalf("ChooseAmount first-true: got %d, want 3", got)
	}

	// Explicit amounts are clamped to [0, max].
	pHigh := choiceTestPlayer(&PlayerPriorities{AmountPriority: []AmountChoice{
		entry("chapel", always(), 99),
	}})
	if got := pHigh.ChooseAmount("chapel", opp, k, 4, 0); got != 4 {
		t.Fatalf("ChooseAmount clamp high: got %d, want 4", got)
	}
	pLow := choiceTestPlayer(&PlayerPriorities{AmountPriority: []AmountChoice{
		entry("chapel", always(), -5),
	}})
	if got := pLow.ChooseAmount("chapel", opp, k, 4, 2); got != 0 {
		t.Fatalf("ChooseAmount clamp low: got %d, want 0", got)
	}

	// No entry: defaultAmount clamped to [0, max].
	pDefault := choiceTestPlayer(&PlayerPriorities{})
	cases := []struct {
		max, def, want int
	}{
		{4, 2, 2},
		{4, 99, 4},
		{4, -1, 0},
		{0, 3, 0},
		{-1, 3, 0},
	}
	for _, c := range cases {
		if got := pDefault.ChooseAmount("chapel", opp, k, c.max, c.def); got != c.want {
			t.Fatalf("ChooseAmount default clamp max=%d def=%d: got %d, want %d", c.max, c.def, got, c.want)
		}
	}

	// Nil Priorities / nil player: clamped default.
	if got := choiceTestPlayer(nil).ChooseAmount("chapel", nil, nil, 4, 99); got != 4 {
		t.Fatalf("ChooseAmount nil Priorities: got %d, want 4", got)
	}
	var pNone *Player
	if got := pNone.ChooseAmount("chapel", nil, nil, 4, 2); got != 2 {
		t.Fatalf("ChooseAmount nil player: got %d, want 2", got)
	}
}

func TestTrashPickIsExplicitChoicePolicy(t *testing.T) {
	opp := choiceTestPlayer(testPriorities())
	k := NewKingdom(2)
	cond := func(id string, c CompiledCondition) CardCondition {
		return CardCondition{CardID: id, Condition: c}
	}

	// Beneficial list hit: the first matching entry decides.
	p := choiceTestPlayer(&PlayerPriorities{BeneficialTrashPriority: []CardCondition{
		cond("gold", always()),
		cond("copper", always()),
	}})
	p.Hand["gold"] = 1
	p.Hand["copper"] = 1
	if !p.TrashPickIsExplicit("gold", opp, k) {
		t.Fatal("beneficial first match gold: expected explicit true")
	}
	if p.TrashPickIsExplicit("copper", opp, k) {
		t.Fatal("copper is ranked second, gold matches first: expected explicit false")
	}
	if p.TrashPickIsExplicit("silver", opp, k) {
		t.Fatal("silver not in hand and not ranked: expected explicit false")
	}

	// A false condition does not match; the next true entry decides.
	pFalse := choiceTestPlayer(&PlayerPriorities{BeneficialTrashPriority: []CardCondition{
		cond("gold", neverCond()),
		cond("copper", always()),
	}})
	pFalse.Hand["gold"] = 1
	pFalse.Hand["copper"] = 1
	if pFalse.TrashPickIsExplicit("gold", opp, k) {
		t.Fatal("gold condition false: expected explicit false")
	}
	if !pFalse.TrashPickIsExplicit("copper", opp, k) {
		t.Fatal("copper is first true match: expected explicit true")
	}

	// Fallback to TrashPriority when BeneficialTrashPriority is empty.
	pTrash := choiceTestPlayer(&PlayerPriorities{TrashPriority: []CardCondition{
		cond("estate", always()),
	}})
	pTrash.Hand["estate"] = 1
	pTrash.Hand["silver"] = 1
	if !pTrash.TrashPickIsExplicit("estate", opp, k) {
		t.Fatal("TrashPriority fallback (beneficial empty): expected explicit true for estate")
	}
	if pTrash.TrashPickIsExplicit("silver", opp, k) {
		t.Fatal("silver would be a fallback pick only: expected explicit false")
	}

	// Non-empty beneficial list replaces (does not extend) TrashPriority.
	pPref := choiceTestPlayer(&PlayerPriorities{
		BeneficialTrashPriority: []CardCondition{cond("silver", always())},
		TrashPriority:           []CardCondition{cond("gold", always())},
	})
	pPref.Hand["gold"] = 1
	if pPref.TrashPickIsExplicit("gold", opp, k) {
		t.Fatal("beneficial non-empty but unmatched: gold in TrashPriority must not count")
	}
	pPref.Hand["silver"] = 1
	if !pPref.TrashPickIsExplicit("silver", opp, k) {
		t.Fatal("beneficial first match silver: expected explicit true")
	}

	// MandatoryTrashPriority is not consulted (resolution is beneficial=true).
	pMandatory := choiceTestPlayer(&PlayerPriorities{MandatoryTrashPriority: []CardCondition{
		cond("gold", always()),
	}})
	pMandatory.Hand["gold"] = 1
	if pMandatory.TrashPickIsExplicit("gold", opp, k) {
		t.Fatal("mandatory-only entry: expected explicit false under beneficial resolution")
	}

	// Fallback miss: no entry matches, so the weakest-card fallback is not explicit.
	pMiss := choiceTestPlayer(&PlayerPriorities{})
	pMiss.Hand["curse"] = 1
	pMiss.Hand["silver"] = 1
	if pMiss.TrashPickIsExplicit("curse", opp, k) {
		t.Fatal("no ranking entries: expected explicit false (fallback pick)")
	}

	// Nil Priorities / nil player: false.
	pNil := choiceTestPlayer(nil)
	pNil.Hand["gold"] = 1
	if pNil.TrashPickIsExplicit("gold", nil, nil) {
		t.Fatal("nil Priorities: expected explicit false")
	}
	var pNone *Player
	if pNone.TrashPickIsExplicit("gold", nil, nil) {
		t.Fatal("nil player: expected explicit false")
	}
}

func TestChapelChoicePolicyDefaultJunkOnly(t *testing.T) {
	// Default (no AmountPriority): identical to the pre-Wave-5 junk gate
	// under the default junk-first TrashPriority.
	p, o, k := newTestPlayers()
	for _, id := range []string{"curse", "estate", "copper", "silver", "gold"} {
		p.Hand[id] = 1
		p.Cards[id] = 1
	}
	MustCard("chapel").PlayAction(p, o, k)
	for _, id := range []string{"curse", "estate", "copper"} {
		if k.Trash[id] != 1 || p.Hand[id] != 0 || p.Cards[id] != 0 {
			t.Fatalf("%s should be trashed by default chapel: trash=%d hand=%v cards=%v", id, k.Trash[id], p.Hand, p.Cards)
		}
	}
	if p.Hand["silver"] != 1 || p.Hand["gold"] != 1 || k.Trash["silver"] != 0 || k.Trash["gold"] != 0 {
		t.Fatalf("silver/gold must survive default chapel, hand=%v trash=%v", p.Hand, k.Trash)
	}

	// Default amount is capped at 4 even with more junk in hand.
	p2, o2, k2 := newTestPlayers()
	p2.Hand["copper"] = 5
	p2.Cards["copper"] = 5
	MustCard("chapel").PlayAction(p2, o2, k2)
	if k2.Trash["copper"] != 4 || p2.Hand["copper"] != 1 {
		t.Fatalf("default chapel must trash exactly 4 of 5 coppers: trash=%d hand=%d", k2.Trash["copper"], p2.Hand["copper"])
	}
}

func TestChapelChoicePolicyAmountOverride(t *testing.T) {
	// AmountPriority amount=4 with Province ranked first in the
	// beneficial trash priorities: strategy-ranked picks are trashed
	// even though Province is not junk.
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{
		BeneficialTrashPriority: []CardCondition{
			{CardID: "province", Condition: always()},
			{CardID: "estate", Condition: always()},
			{CardID: "copper", Condition: always()},
		},
		AmountPriority: []AmountChoice{
			{CardCondition: CardCondition{CardID: "chapel", Condition: always()}, Amount: 4},
		},
	}
	for _, id := range []string{"province", "estate", "copper"} {
		p.Hand[id] = 1
		p.Cards[id] = 1
	}
	MustCard("chapel").PlayAction(p, o, k)
	for _, id := range []string{"province", "estate", "copper"} {
		if k.Trash[id] != 1 || p.Hand[id] != 0 || p.Cards[id] != 0 {
			t.Fatalf("%s should be trashed under chapel amount override: trash=%d hand=%v cards=%v", id, k.Trash[id], p.Hand, p.Cards)
		}
	}

	// Amount 0 override suppresses even junk trashing.
	p2, o2, k2 := newTestPlayers()
	p2.Priorities = &PlayerPriorities{
		TrashPriority: []CardCondition{{CardID: "copper", Condition: always()}},
		AmountPriority: []AmountChoice{
			{CardCondition: CardCondition{CardID: "chapel", Condition: always()}, Amount: 0},
		},
	}
	p2.Hand["copper"] = 1
	p2.Cards["copper"] = 1
	MustCard("chapel").PlayAction(p2, o2, k2)
	if p2.Hand["copper"] != 1 || len(k2.Trash) != 0 {
		t.Fatalf("chapel amount=0 override must trash nothing: hand=%v trash=%v", p2.Hand, k2.Trash)
	}
}

func TestForagerChoicePolicyDefaultGoldOnly(t *testing.T) {
	// Default: a gold-only hand (plus Forager itself) has no
	// junk/low-value candidate and no explicit Treasure ranking, so
	// nothing is trashed and no trash coins are paid.
	p, o, k := newTestPlayers()
	p.Hand["forager"] = 1
	p.Hand["gold"] = 1
	p.Cards["forager"] = 1
	p.Cards["gold"] = 1
	MustCard("forager").PlayAction(p, o, k)
	if p.Hand["gold"] != 1 || p.Hand["forager"] != 1 || k.Trash["gold"] != 0 {
		t.Fatalf("default forager must trash nothing with gold only: hand=%v trash=%v", p.Hand, k.Trash)
	}
	if p.Coins != 0 || p.Actions != 1 || p.Buys != 1 {
		t.Fatalf("default forager: expected only +1 Action/+1 Buy, coins=%d actions=%d buys=%d", p.Coins, p.Actions, p.Buys)
	}
}

func TestForagerChoicePolicyPayloadTreasureOverride(t *testing.T) {
	// Payload: the strategy explicitly ranks Gold first in its
	// beneficial trash priorities, so Forager trashes the Gold even
	// though it is not low-value. Coins = distinct Treasure names in
	// the trash after the trash: Copper and Silver (pre-seeded) + Gold.
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{
		BeneficialTrashPriority: []CardCondition{
			{CardID: "gold", Condition: always()},
		},
	}
	for _, id := range []string{"forager", "gold", "silver"} {
		p.Hand[id] = 1
		p.Cards[id] = 1
	}
	k.AddTrash("copper", 1)
	k.AddTrash("silver", 1)
	MustCard("forager").PlayAction(p, o, k)
	if p.Hand["gold"] != 0 || p.Cards["gold"] != 0 || k.Trash["gold"] != 1 {
		t.Fatalf("payload forager must trash gold: hand=%v cards=%v trashGold=%d", p.Hand, p.Cards, k.Trash["gold"])
	}
	if p.Hand["silver"] != 1 || p.Cards["silver"] != 1 {
		t.Fatalf("payload forager must keep silver: hand=%v cards=%v", p.Hand, p.Cards)
	}
	if p.Coins != 3 {
		t.Fatalf("payload forager coins: got %d, want 3 (distinct trashed Treasures copper/silver/gold)", p.Coins)
	}
	if p.Actions != 1 || p.Buys != 1 {
		t.Fatalf("payload forager: expected +1 Action/+1 Buy, actions=%d buys=%d", p.Actions, p.Buys)
	}
}

func TestForagerChoicePolicyVictoryGuard(t *testing.T) {
	// Guard: the default beneficial trash list ranks Duchy/Province,
	// but they are Victory cards, not Treasures, so the explicit
	// override must not trash them by default.
	for _, victory := range []string{"duchy", "province"} {
		p, o, k := newTestPlayers()
		p.Priorities = &PlayerPriorities{
			BeneficialTrashPriority: []CardCondition{
				{CardID: "curse", Condition: always()},
				{CardID: "estate", Condition: always()},
				{CardID: "copper", Condition: always()},
				{CardID: "duchy", Condition: always()},
				{CardID: "province", Condition: always()},
			},
		}
		p.Hand["forager"] = 1
		p.Hand[victory] = 1
		p.Hand["gold"] = 1
		p.Cards["forager"] = 1
		p.Cards[victory] = 1
		p.Cards["gold"] = 1
		// Sanity: the Victory pick really is the explicit rank-first
		// pick (it is the first beneficial entry present in hand), so
		// only the Treasure-type guard in Forager prevents the trash.
		if !p.TrashPickIsExplicit(victory, o, k) {
			t.Fatalf("test setup: %s should be the explicit first match", victory)
		}
		MustCard("forager").PlayAction(p, o, k)
		if p.Hand[victory] != 1 || k.Trash[victory] != 0 {
			t.Fatalf("default forager must not trash %s via explicit bypass: hand=%v trash=%v", victory, p.Hand, k.Trash)
		}
		if p.Hand["gold"] != 1 || len(k.Trash) != 0 {
			t.Fatalf("default forager must trash nothing here (%s hand): hand=%v trash=%v", victory, p.Hand, k.Trash)
		}
		if p.Coins != 0 {
			t.Fatalf("default forager (%s hand): expected 0 coins, got %d", victory, p.Coins)
		}
	}
}
