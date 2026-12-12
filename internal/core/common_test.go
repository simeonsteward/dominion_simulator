package core

import (
	"math/rand"
	"reflect"
	"testing"
)

// Tests for the common mechanics layer in common.go. See
// docs/common-mechanics.md for the canonical semantics and the
// documented deviations from the old prefixed variants; the deviation
// test at the bottom pins several of those differences against the
// still-present old helpers.

func commonTestKingdom(piles map[string]int) *Kingdom {
	k := &Kingdom{
		Supply:       map[string]*SupplyPile{},
		Trash:        map[string]int{},
		EmptyPilesTo: 3,
	}
	for id, n := range piles {
		k.Supply[id] = &SupplyPile{CardID: id, Count: n}
	}
	return k
}

func commonTestPlayer(name string, buyPriority []CardCondition) *Player {
	p := NewPlayer(name, &PlayerPriorities{BuyPriority: buyPriority}, rand.New(rand.NewSource(1)))
	return p
}

func commonAlways(id string) CardCondition {
	return CardCondition{CardID: id, Condition: always()}
}

func commonNever(id string) CardCondition {
	return CardCondition{CardID: id, Condition: func(_, _ *Player, _ *Kingdom) bool { return false }}
}

func TestChooseGainUpToCostPriorityFirst(t *testing.T) {
	k := commonTestKingdom(map[string]int{"silver": 10, "gold": 10, "copper": 10})
	owner := commonTestPlayer("o", []CardCondition{commonAlways("silver"), commonAlways("gold")})
	opp := commonTestPlayer("x", nil)
	// BuyPriority wins even though the fallback would pick gold ($6).
	if got := ChooseGainUpToCost(owner, opp, k, 6, GainOptions{}); got != "silver" {
		t.Fatalf("priority-first: got %q, want silver", got)
	}
	// A false priority Condition falls through to the fallback (highest cost).
	owner2 := commonTestPlayer("o2", []CardCondition{commonNever("silver")})
	if got := ChooseGainUpToCost(owner2, opp, k, 6, GainOptions{}); got != "gold" {
		t.Fatalf("fallback after false condition: got %q, want gold", got)
	}
	// Nil opponent is safe for a condition that ignores it.
	if got := ChooseGainUpToCost(owner, nil, k, 6, GainOptions{}); got != "silver" {
		t.Fatalf("nil opponent: got %q, want silver", got)
	}
}

func TestChooseGainUpToCostFallbackTieAndFilters(t *testing.T) {
	opp := commonTestPlayer("x", nil)
	noPri := NewPlayer("np", nil, rand.New(rand.NewSource(1)))

	// Alphabetical tie-break in fallback: silver and village both cost $3.
	k := commonTestKingdom(map[string]int{"village": 10, "silver": 10, "copper": 10})
	if got := ChooseGainUpToCost(noPri, opp, k, 3, GainOptions{}); got != "silver" {
		t.Fatalf("tie-break: got %q, want silver", got)
	}
	// Nil owner still gets the deterministic fallback.
	if got := ChooseGainUpToCost(nil, opp, k, 3, GainOptions{}); got != "silver" {
		t.Fatalf("nil owner fallback: got %q, want silver", got)
	}
	// TreasureOnly / ActionOnly.
	k2 := commonTestKingdom(map[string]int{"province": 8, "gold": 10, "market": 10, "village": 10})
	if got := ChooseGainUpToCost(noPri, opp, k2, 8, GainOptions{TreasureOnly: true}); got != "gold" {
		t.Fatalf("TreasureOnly: got %q, want gold", got)
	}
	if got := ChooseGainUpToCost(noPri, opp, k2, 8, GainOptions{ActionOnly: true}); got != "market" {
		t.Fatalf("ActionOnly: got %q, want market", got)
	}
	// ExcludeID.
	k3 := commonTestKingdom(map[string]int{"gold": 10, "silver": 10})
	if got := ChooseGainUpToCost(noPri, opp, k3, 6, GainOptions{ExcludeID: "gold"}); got != "silver" {
		t.Fatalf("ExcludeID: got %q, want silver", got)
	}
	// Accept predicate applies in fallback and in the priority phase.
	nonTreasure := func(c *Card) bool { return !c.HasType(CardTypeTreasure) }
	k4 := commonTestKingdom(map[string]int{"gold": 10, "smithy": 10, "village": 10})
	owner := commonTestPlayer("o", []CardCondition{commonAlways("gold")})
	if got := ChooseGainUpToCost(owner, opp, k4, 6, GainOptions{Accept: nonTreasure}); got != "smithy" {
		t.Fatalf("Accept: got %q, want smithy", got)
	}
	victoryOnly := func(c *Card) bool { return c.HasType(CardTypeVictory) }
	if got := ChooseGainUpToCost(noPri, opp, k2, 8, GainOptions{Accept: victoryOnly}); got != "province" {
		t.Fatalf("Accept victory: got %q, want province", got)
	}
	// Cheapest affects only the fallback, not the priority phase.
	k5 := commonTestKingdom(map[string]int{"copper": 10, "silver": 10, "gold": 10})
	if got := ChooseGainUpToCost(noPri, opp, k5, 6, GainOptions{Cheapest: true}); got != "copper" {
		t.Fatalf("Cheapest fallback: got %q, want copper", got)
	}
	ownerGold := commonTestPlayer("og", []CardCondition{commonAlways("gold")})
	if got := ChooseGainUpToCost(ownerGold, opp, k5, 6, GainOptions{Cheapest: true}); got != "gold" {
		t.Fatalf("Cheapest priority-first: got %q, want gold", got)
	}
}

func TestChooseGainUpToCostPotionDebtAndEmpty(t *testing.T) {
	opp := commonTestPlayer("x", nil)
	noPri := NewPlayer("np", nil, rand.New(rand.NewSource(1)))

	// University costs $2 + 1 Potion; Overlord costs $0 + 8 Debt.
	// Gaining is not buying: both are skipped in fallback and priority.
	k := commonTestKingdom(map[string]int{"university": 10, "copper": 10})
	if got := ChooseGainUpToCost(noPri, opp, k, 5, GainOptions{ActionOnly: true}); got != "" {
		t.Fatalf("potion-only actions: got %q, want empty", got)
	}
	if got := ChooseGainUpToCost(noPri, opp, k, 5, GainOptions{}); got != "copper" {
		t.Fatalf("potion skipped: got %q, want copper", got)
	}
	kDebt := commonTestKingdom(map[string]int{"overlord": 10, "copper": 10})
	owner := commonTestPlayer("o", []CardCondition{commonAlways("overlord"), commonAlways("copper")})
	if got := ChooseGainUpToCost(owner, opp, kDebt, 5, GainOptions{}); got != "copper" {
		t.Fatalf("debt skipped in priority: got %q, want copper", got)
	}
	// Empty pile and absent pile are skipped; nothing affordable picks "".
	kEmpty := commonTestKingdom(map[string]int{"gold": 0, "silver": 10})
	if got := ChooseGainUpToCost(noPri, opp, kEmpty, 6, GainOptions{}); got != "silver" {
		t.Fatalf("empty pile skipped: got %q, want silver", got)
	}
	ownerAbsent := commonTestPlayer("oa", []CardCondition{commonAlways("province"), commonAlways("bogus_card_xyz"), commonAlways("silver")})
	if got := ChooseGainUpToCost(ownerAbsent, opp, kEmpty, 6, GainOptions{}); got != "silver" {
		t.Fatalf("absent/unknown priority skipped: got %q, want silver", got)
	}
	if got := ChooseGainUpToCost(noPri, opp, kEmpty, 2, GainOptions{}); got != "" {
		t.Fatalf("nothing <=$2 (silver is $3): got %q, want empty", got)
	}
	if got := ChooseGainUpToCost(noPri, opp, nil, 6, GainOptions{}); got != "" {
		t.Fatalf("nil kingdom: got %q, want empty", got)
	}
	// A nil priority Condition counts as true (no panic).
	ownerNilCond := commonTestPlayer("onc", []CardCondition{{CardID: "silver"}})
	if got := ChooseGainUpToCost(ownerNilCond, opp, kEmpty, 6, GainOptions{}); got != "silver" {
		t.Fatalf("nil condition: got %q, want silver", got)
	}
}

func TestGainUpToCostDestinations(t *testing.T) {
	opp := commonTestPlayer("x", nil)
	for _, tc := range []struct {
		name string
		dest GainDestination
	}{
		{"discard", GainToDiscard}, {"hand", GainToHandDest}, {"topdeck", GainToTopDeckDest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k := commonTestKingdom(map[string]int{"silver": 10})
			owner := commonTestPlayer("o", []CardCondition{commonAlways("silver")})
			if !GainUpToCost(owner, opp, k, 3, GainOptions{}, tc.dest) {
				t.Fatal("expected gain to succeed")
			}
			if k.Supply["silver"].Count != 9 {
				t.Fatalf("supply: got %d, want 9", k.Supply["silver"].Count)
			}
			if owner.Cards["silver"] != 1 {
				t.Fatalf("cards owned: got %d, want 1", owner.Cards["silver"])
			}
			switch tc.dest {
			case GainToDiscard:
				if len(owner.Discard) != 1 || owner.Discard[0] != "silver" || owner.Hand["silver"] != 0 {
					t.Fatalf("discard dest: discard=%v hand=%v", owner.Discard, owner.Hand)
				}
			case GainToHandDest:
				if owner.Hand["silver"] != 1 || len(owner.Discard) != 0 {
					t.Fatalf("hand dest: hand=%v discard=%v", owner.Hand, owner.Discard)
				}
			case GainToTopDeckDest:
				if len(owner.Deck) != 1 || owner.Deck[0] != "silver" {
					t.Fatalf("topdeck dest: deck=%v", owner.Deck)
				}
			}
		})
	}
	// Nothing eligible / nil safety.
	k := commonTestKingdom(map[string]int{"gold": 10})
	owner := commonTestPlayer("o", nil)
	if GainUpToCost(owner, opp, k, 3, GainOptions{}, GainToDiscard) {
		t.Fatal("over-cost gain should fail")
	}
	if GainUpToCost(nil, opp, k, 6, GainOptions{}, GainToDiscard) {
		t.Fatal("nil owner gain should fail")
	}
	if GainUpToCost(owner, opp, nil, 6, GainOptions{}, GainToDiscard) {
		t.Fatal("nil kingdom gain should fail")
	}
}

func TestChooseGainExactCost(t *testing.T) {
	opp := commonTestPlayer("x", nil)
	// feast and smithy both cost $4 and are Actions; feast is
	// alphabetically first, so a smithy pick proves priority-first.
	k := commonTestKingdom(map[string]int{"feast": 10, "smithy": 10, "village": 10})
	owner := commonTestPlayer("o", []CardCondition{commonAlways("smithy")})
	if got := ChooseGainExactCost(owner, opp, k, 4, true); got != "smithy" {
		t.Fatalf("priority exact: got %q, want smithy", got)
	}
	noPri := commonTestPlayer("np", []CardCondition{commonNever("smithy")})
	if got := ChooseGainExactCost(noPri, opp, k, 4, true); got != "feast" {
		t.Fatalf("fallback alphabetical exact: got %q, want feast", got)
	}
	// actionOnly filter: duchy (Victory) and market (Action) both $5.
	k2 := commonTestKingdom(map[string]int{"duchy": 10, "market": 10})
	if got := ChooseGainExactCost(noPri, opp, k2, 5, false); got != "duchy" {
		t.Fatalf("exact any: got %q, want duchy", got)
	}
	if got := ChooseGainExactCost(noPri, opp, k2, 5, true); got != "market" {
		t.Fatalf("exact actionOnly: got %q, want market", got)
	}
	// Potion/debt exclusion in both phases: university $2+Potion,
	// overlord $0+Debt, chapel $2, copper $0.
	k3 := commonTestKingdom(map[string]int{"university": 10, "chapel": 10, "overlord": 10, "copper": 10})
	owner3 := commonTestPlayer("o3", []CardCondition{commonAlways("university"), commonAlways("overlord")})
	if got := ChooseGainExactCost(owner3, opp, k3, 2, true); got != "chapel" {
		t.Fatalf("potion priority skipped: got %q, want chapel", got)
	}
	if got := ChooseGainExactCost(owner3, opp, k3, 0, false); got != "copper" {
		t.Fatalf("debt priority skipped: got %q, want copper", got)
	}
	// Empty pile skipped; no exact match; nil kingdom.
	k4 := commonTestKingdom(map[string]int{"feast": 0, "smithy": 10})
	if got := ChooseGainExactCost(noPri, opp, k4, 4, true); got != "smithy" {
		t.Fatalf("empty exact pile: got %q, want smithy", got)
	}
	if got := ChooseGainExactCost(noPri, opp, k, 7, false); got != "" {
		t.Fatalf("no exact $7 card: got %q, want empty", got)
	}
	if got := ChooseGainExactCost(noPri, opp, nil, 4, true); got != "" {
		t.Fatalf("nil kingdom exact: got %q, want empty", got)
	}
	if got := ChooseGainExactCost(nil, opp, k, 4, true); got != "feast" {
		t.Fatalf("nil owner exact fallback: got %q, want feast", got)
	}
}

func TestRemoveOneFromPlayAndDurationEntry(t *testing.T) {
	p := commonTestPlayer("p", nil)
	p.CardsInPlay = []string{"smithy", "village", "smithy"}
	if !RemoveOneFromPlay(p, "smithy") {
		t.Fatal("expected removal")
	}
	if !reflect.DeepEqual(p.CardsInPlay, []string{"village", "smithy"}) {
		t.Fatalf("first copy only: got %v", p.CardsInPlay)
	}
	if RemoveOneFromPlay(p, "gold") {
		t.Fatal("absent removal should fail")
	}
	if RemoveOneFromPlay(nil, "smithy") {
		t.Fatal("nil player removal should fail")
	}
	p.DurationMat = []string{"archive", "caravan", "archive"}
	RemoveDurationEntry(p, "archive")
	if !reflect.DeepEqual(p.DurationMat, []string{"caravan", "archive"}) {
		t.Fatalf("duration first copy: got %v", p.DurationMat)
	}
	RemoveDurationEntry(p, "missing") // no-op, must not panic
	RemoveDurationEntry(nil, "archive")
	if !reflect.DeepEqual(p.DurationMat, []string{"caravan", "archive"}) {
		t.Fatalf("duration no-op changed mat: %v", p.DurationMat)
	}
}

func TestPopSetAside(t *testing.T) {
	p := commonTestPlayer("p", nil)
	p.SetAside = []string{"copper", "smithy", "village"}
	id, ok := PopSetAside(p, func(s string) bool { return MustCard(s).HasType(CardTypeAction) })
	if !ok || id != "smithy" {
		t.Fatalf("pred pop: got %q,%v want smithy,true", id, ok)
	}
	if !reflect.DeepEqual(p.SetAside, []string{"copper", "village"}) {
		t.Fatalf("setaside after pred pop: %v", p.SetAside)
	}
	id, ok = PopSetAside(p, nil) // nil pred: first card
	if !ok || id != "copper" {
		t.Fatalf("nil pred pop: got %q,%v want copper,true", id, ok)
	}
	if _, ok = PopSetAside(p, func(s string) bool { return s == "gold" }); ok {
		t.Fatal("no-match pop should fail")
	}
	if _, ok = PopSetAside(nil, nil); ok {
		t.Fatal("nil player pop should fail")
	}
}

func TestSortedHandAndSupplyIDs(t *testing.T) {
	p := commonTestPlayer("p", nil)
	p.Hand = map[string]int{"smithy": 2, "copper": 0, "estate": 1, "village": 1}
	if got := SortedHandIDs(p); !reflect.DeepEqual(got, []string{"estate", "smithy", "village"}) {
		t.Fatalf("sorted hand (zero counts excluded): got %v", got)
	}
	if got := SortedHandIDs(nil); got != nil {
		t.Fatalf("nil hand: got %v, want nil", got)
	}
	k := commonTestKingdom(map[string]int{"gold": 0, "copper": 3, "estate": 1})
	if got := SortedSupplyIDs(k); !reflect.DeepEqual(got, []string{"copper", "estate", "gold"}) {
		t.Fatalf("sorted supply (empty piles included): got %v", got)
	}
	if got := SortedSupplyIDs(nil); got != nil {
		t.Fatalf("nil kingdom supply: got %v, want nil", got)
	}
}

func TestTopdeckGainedCard(t *testing.T) {
	mk := func() *Player { return commonTestPlayer("p", nil) }

	// Most recent discard copy wins over hand.
	p := mk()
	p.Discard = []string{"silver", "gold", "silver"}
	p.Hand["silver"] = 1
	p.Deck = []string{"copper"}
	if !TopdeckGainedCard(p, "silver") || !reflect.DeepEqual(p.Deck, []string{"silver", "copper"}) ||
		!reflect.DeepEqual(p.Discard, []string{"silver", "gold"}) || p.Hand["silver"] != 1 {
		t.Fatalf("discard path: deck=%v discard=%v hand=%v", p.Deck, p.Discard, p.Hand)
	}
	// Hand path.
	p = mk()
	p.Hand["gold"] = 1
	p.Deck = []string{"copper"}
	if !TopdeckGainedCard(p, "gold") || p.Deck[0] != "gold" || p.Hand["gold"] != 0 {
		t.Fatalf("hand path: deck=%v hand=%v", p.Deck, p.Hand)
	}
	// Already on top: true, nothing moves.
	p = mk()
	p.Deck = []string{"silver", "copper"}
	if !TopdeckGainedCard(p, "silver") || !reflect.DeepEqual(p.Deck, []string{"silver", "copper"}) {
		t.Fatalf("already-top path: deck=%v", p.Deck)
	}
	// Exile and SetAside paths.
	p = mk()
	p.Exile = []string{"gold"}
	if !TopdeckGainedCard(p, "gold") || len(p.Exile) != 0 || p.Deck[0] != "gold" {
		t.Fatalf("exile path: exile=%v deck=%v", p.Exile, p.Deck)
	}
	p = mk()
	p.SetAside = []string{"gold"}
	if !TopdeckGainedCard(p, "gold") || len(p.SetAside) != 0 || p.Deck[0] != "gold" {
		t.Fatalf("setaside path: setaside=%v deck=%v", p.SetAside, p.Deck)
	}
	// Nowhere to be found / nil safety.
	p = mk()
	p.Deck = []string{"copper"}
	if TopdeckGainedCard(p, "gold") || TopdeckGainedCard(nil, "gold") || TopdeckGainedCard(p, "") {
		t.Fatal("missing card should return false")
	}
}

func TestPlayCardFromHandFree(t *testing.T) {
	opp := commonTestPlayer("x", nil)
	k := commonTestKingdom(map[string]int{"smithy": 10})

	// Free play with 0 Actions: smithy draws 3, Actions untouched.
	p := commonTestPlayer("p", nil)
	p.Actions = 0
	p.Hand["smithy"] = 1
	p.Cards["smithy"] = 1
	p.Deck = []string{"copper", "copper", "copper"}
	if !PlayCardFromHandFree(p, opp, k, "smithy") {
		t.Fatal("expected free smithy play")
	}
	if p.Actions != 0 || p.Hand["smithy"] != 0 || p.Hand["copper"] != 3 || countID(p.CardsInPlay, "smithy") != 1 {
		t.Fatalf("after free smithy: actions=%d hand=%v inPlay=%v", p.Actions, p.Hand, p.CardsInPlay)
	}
	// Hand-- happens BEFORE PlayAction: Shanty Town draws 2 only when
	// no Action remains in hand; playing the lone Shanty Town must draw.
	p = commonTestPlayer("p2", nil)
	p.Hand["shanty_town"] = 1
	p.Deck = []string{"copper", "copper"}
	if !PlayCardFromHandFree(p, opp, k, "shanty_town") {
		t.Fatal("expected free shanty town play")
	}
	if p.Hand["copper"] != 2 {
		t.Fatalf("hand-before-effect ordering: hand=%v (want 2 drawn coppers)", p.Hand)
	}
	// CardsInPlay append happens BEFORE PlayAction: Conspirator pays
	// out at >=2 Actions in play; with one Village already in play,
	// appending Conspirator first reaches the threshold.
	p = commonTestPlayer("p3", nil)
	p.Hand["conspirator"] = 1
	p.CardsInPlay = []string{"village"}
	p.Deck = []string{"copper"}
	beforeActions := p.Actions
	if !PlayCardFromHandFree(p, opp, k, "conspirator") {
		t.Fatal("expected free conspirator play")
	}
	if p.Hand["copper"] != 1 || p.Actions != beforeActions+1 {
		t.Fatalf("inPlay-before-effect ordering: hand=%v actions=%d", p.Hand, p.Actions)
	}
	// Rejections mutate nothing: not in hand, Treasure, Victory, unknown, nil.
	p = commonTestPlayer("p4", nil)
	p.Actions = 1
	p.Hand["silver"] = 1
	p.Hand["estate"] = 1
	for _, id := range []string{"smithy", "silver", "estate", "bogus_card_xyz"} {
		if PlayCardFromHandFree(p, opp, k, id) {
			t.Fatalf("should reject %q", id)
		}
	}
	if PlayCardFromHandFree(nil, opp, k, "smithy") {
		t.Fatal("nil owner should reject")
	}
	if len(p.CardsInPlay) != 0 || p.Hand["silver"] != 1 || p.Actions != 1 {
		t.Fatalf("rejections mutated state: inPlay=%v hand=%v actions=%d", p.CardsInPlay, p.Hand, p.Actions)
	}
}

func TestPlayCardFromDiscardFree(t *testing.T) {
	opp := commonTestPlayer("x", nil)
	k := commonTestKingdom(map[string]int{"smithy": 10})

	// Action from discard: most recent copy is taken.
	p := commonTestPlayer("p", nil)
	p.Discard = []string{"smithy", "copper", "smithy"}
	p.Deck = []string{"copper", "copper", "copper"}
	if !PlayCardFromDiscardFree(p, opp, k, "smithy") {
		t.Fatal("expected free discard smithy")
	}
	if !reflect.DeepEqual(p.Discard, []string{"smithy", "copper"}) || countID(p.CardsInPlay, "smithy") != 1 || p.Hand["copper"] != 3 {
		t.Fatalf("discard action: discard=%v inPlay=%v hand=%v", p.Discard, p.CardsInPlay, p.Hand)
	}
	// Treasure from discard: Silver's +$2 fires.
	p = commonTestPlayer("p2", nil)
	p.Discard = []string{"silver"}
	if !PlayCardFromDiscardFree(p, opp, k, "silver") {
		t.Fatal("expected free discard silver")
	}
	if p.Coins != 2 || len(p.Discard) != 0 || countID(p.CardsInPlay, "silver") != 1 {
		t.Fatalf("discard treasure: coins=%d discard=%v inPlay=%v", p.Coins, p.Discard, p.CardsInPlay)
	}
	// Rejections: Victory in discard, card only in hand, unknown, nil.
	p = commonTestPlayer("p3", nil)
	p.Discard = []string{"estate"}
	p.Hand["smithy"] = 1
	if PlayCardFromDiscardFree(p, opp, k, "estate") || PlayCardFromDiscardFree(p, opp, k, "smithy") ||
		PlayCardFromDiscardFree(p, opp, k, "bogus_card_xyz") || PlayCardFromDiscardFree(nil, opp, k, "estate") {
		t.Fatal("discard free should reject these")
	}
	if !reflect.DeepEqual(p.Discard, []string{"estate"}) || p.Hand["smithy"] != 1 || len(p.CardsInPlay) != 0 {
		t.Fatalf("rejections mutated: discard=%v hand=%v inPlay=%v", p.Discard, p.Hand, p.CardsInPlay)
	}
}

func TestJunkPredicates(t *testing.T) {
	rankCases := map[string]int{
		"curse": 0, "survivors": 0, // Ruins
		"estate": 1, "duchy": 1, "hovel": 1, // Victory / Shelter
		"copper": 2, "smithy": 2, "silver": 2,
		"bogus_card_xyz": 2, // unknown: safe 2, old DA code panicked
	}
	for id, want := range rankCases {
		if got := JunkRank(id); got != want {
			t.Errorf("JunkRank(%q) = %d, want %d", id, got, want)
		}
	}
	junkCases := map[string]bool{
		"curse": true, "copper": true, "estate": true,
		"duchy":     true, // Victory any cost (darkagesIsJunk; Chapel said no)
		"province":  true, // Victory any cost
		"gardens":   true, // Victory $4
		"survivors": true, "hovel": true,
		"pawn": true, "chapel": true, "moat": true, "hamlet": true, // Cost <=$2
		"smithy": false, "village": false, "silver": false, "gold": false, "market": false, "feast": false,
		"bogus_card_xyz": false, "": false,
	}
	for id, want := range junkCases {
		if got := IsJunkTrash(id); got != want {
			t.Errorf("IsJunkTrash(%q) = %v, want %v", id, got, want)
		}
	}
	// JunkRank<=1 and IsJunkTrash deliberately differ (copper, pawn).
	if JunkRank("copper") <= 1 || !IsJunkTrash("copper") {
		t.Fatal("expected copper rank 2 but junkTrash true")
	}

	p := commonTestPlayer("p", nil)
	p.Hand = map[string]int{"curse": 1, "copper": 2, "duchy": 1, "pawn": 1, "smithy": 2, "gold": 1, "estate": 0}
	if got := JunkCountInHand(p); got != 5 {
		t.Fatalf("JunkCountInHand = %d, want 5", got)
	}
	if JunkCountInHand(nil) != 0 || JunkCountInHand(commonTestPlayer("e", nil)) != 0 {
		t.Fatal("junk count nil/empty should be 0")
	}
}

func TestDiscardJunkUpTo(t *testing.T) {
	opp := commonTestPlayer("x", nil)
	k := commonTestKingdom(map[string]int{})
	p := commonTestPlayer("p", nil)
	// A discard priority favouring Gold must NOT be consulted: junk
	// first, alphabetical within junk (copper, curse, estate).
	p.Priorities.DiscardPriority = []CardCondition{commonAlways("gold")}
	p.Hand = map[string]int{"gold": 1, "copper": 1, "curse": 1, "estate": 1, "smithy": 1}
	if n := DiscardJunkUpTo(p, opp, k, 2); n != 2 {
		t.Fatalf("discarded %d, want 2", n)
	}
	if !reflect.DeepEqual(p.Discard, []string{"copper", "curse"}) {
		t.Fatalf("junk discards: got %v, want [copper curse]", p.Discard)
	}
	// Up-to semantics: stops at the last junk card.
	if n := DiscardJunkUpTo(p, opp, k, 10); n != 1 {
		t.Fatalf("second call discarded %d, want 1 (estate)", n)
	}
	if p.Hand["gold"] != 1 || p.Hand["smithy"] != 1 {
		t.Fatalf("non-junk should remain: hand=%v", p.Hand)
	}
	if DiscardJunkUpTo(p, opp, k, 0) != 0 || DiscardJunkUpTo(nil, opp, k, 3) != 0 ||
		DiscardJunkUpTo(commonTestPlayer("e", nil), opp, k, 3) != 0 {
		t.Fatal("zero/nil/empty discards should be 0")
	}
}

func TestWeakestInHand(t *testing.T) {
	mk := func(hand map[string]int) *Player {
		p := commonTestPlayer("p", nil)
		p.Hand = hand
		return p
	}
	cases := []struct {
		hand map[string]int
		want string
	}{
		{nil, ""},
		{map[string]int{}, ""},
		{map[string]int{"gold": 1}, "gold"}, // weakest need not be junk
		{map[string]int{"curse": 1, "estate": 2, "copper": 3}, "curse"}, // -1000 bonus
		{map[string]int{"estate": 1, "copper": 1}, "estate"},            // victory -100 beats copper -50
		{map[string]int{"copper": 1, "pawn": 1}, "copper"},              // copper -50 beats $2 action
		{map[string]int{"village": 1, "smithy": 1}, "village"},          // $3 before $4
		{map[string]int{"village": 1, "silver": 1}, "silver"},           // $3 tie: alphabetical
		{map[string]int{"bogus_card_xyz": 2, "gold": 1}, "gold"},        // unknown skipped
		{map[string]int{"bogus_card_xyz": 2}, ""},                       // all unknown
		{map[string]int{"duchy": 1, "copper": 1}, "copper"},             // -50 tie: alphabetical
	}
	for i, tc := range cases {
		if got := WeakestInHand(mk(tc.hand)); got != tc.want {
			t.Errorf("case %d %v: got %q, want %q", i, tc.hand, got, tc.want)
		}
	}
	if got := WeakestInHand(nil); got != "" {
		t.Fatalf("nil player weakest: got %q, want empty", got)
	}
}

// TestCommonDeviationsFromOldVariants pins known semantic differences
// between the canonical common.go helpers and the still-present old
// prefixed helpers. Each subtest documents a deviation that sweep
// agents must be aware of (see docs/common-mechanics.md).
func TestCommonDeviationsFromOldVariants(t *testing.T) {
	opp := commonTestPlayer("x", nil)

	// darkagesIsJunk misses Copper and cheap non-Victory cards;
	// IsJunkTrash (the union) includes them. JunkRank is verbatim DA.
	if darkagesIsJunk("copper") || !IsJunkTrash("copper") {
		t.Fatal("copper: DA IsJunk false, canonical true (expected)")
	}
	if darkagesIsJunk("pawn") || !IsJunkTrash("pawn") {
		t.Fatal("pawn: DA IsJunk false, canonical true (expected)")
	}
	if JunkRank("pawn") != darkagesJunkRank("pawn") {
		t.Fatal("JunkRank should stay verbatim darkagesJunkRank for known cards")
	}

	// nocturneGainUpToID does not skip Potion cards; the canonical
	// picker does (University $2+Potion vs Copper $0, max $5).
	{
		k := commonTestKingdom(map[string]int{"university": 10, "copper": 10})
		if got := nocturneGainUpToID(k, 5, false, ""); got != "university" {
			t.Fatalf("old nocturne fallback: got %q, want university", got)
		}
		noPri := NewPlayer("np", nil, rand.New(rand.NewSource(1)))
		if got := ChooseGainUpToCost(noPri, opp, k, 5, GainOptions{}); got != "copper" {
			t.Fatalf("canonical potion skip: got %q, want copper", got)
		}
	}

	// empiresGainUpTo has no BuyPriority phase (highest cost wins);
	// the canonical picker is priority-first.
	{
		k := commonTestKingdom(map[string]int{"silver": 10, "gold": 10})
		owner := commonTestPlayer("o", []CardCondition{commonAlways("silver")})
		if got := ChooseGainUpToCost(owner, opp, k, 6, GainOptions{}); got != "silver" {
			t.Fatalf("canonical priority: got %q, want silver", got)
		}
		owner2 := commonTestPlayer("o2", nil)
		k2 := commonTestKingdom(map[string]int{"silver": 10, "gold": 10})
		if !empiresGainUpTo(owner2, k2, 6, nil) || owner2.Cards["gold"] != 1 {
			t.Fatal("old empiresGainUpTo should gain gold (no priority phase)")
		}
	}

	// plunderChooseGainUpToCost is priority-only (no fallback);
	// the canonical picker falls back.
	{
		k := commonTestKingdom(map[string]int{"gold": 10})
		owner := commonTestPlayer("o", nil)
		if got := plunderChooseGainUpToCost(owner, opp, k, 6); got != "" {
			t.Fatalf("old plunder priority-only: got %q, want empty", got)
		}
		if got := ChooseGainUpToCost(owner, opp, k, 6, GainOptions{}); got != "gold" {
			t.Fatalf("canonical fallback: got %q, want gold", got)
		}
	}

	// risingsunGainUpTo is priority-only; canonical falls back.
	{
		k := commonTestKingdom(map[string]int{"silver": 10})
		owner := commonTestPlayer("o", nil)
		if risingsunGainUpTo(owner, opp, k, 3) {
			t.Fatal("old risingsunGainUpTo should not gain without a priority hit")
		}
		if got := ChooseGainUpToCost(owner, opp, k, 3, GainOptions{}); got != "silver" {
			t.Fatalf("canonical risingsun-family fallback: got %q, want silver", got)
		}
	}

	// guildsExactCostAction ignores priority Conditions and
	// potion/debt; darkagesGainActionExact is alphabetical-only.
	// Canonical ChooseGainExactCost is priority-first (honouring
	// Conditions) with potion/debt skipped.
	{
		k := commonTestKingdom(map[string]int{"university": 10, "chapel": 10, "feast": 10, "smithy": 10})
		owner := commonTestPlayer("o", []CardCondition{commonAlways("university")})
		if got := guildsExactCostAction(owner, k, 2); got != "university" {
			t.Fatalf("old guilds exact (potion allowed): got %q, want university", got)
		}
		if got := ChooseGainExactCost(owner, opp, k, 2, true); got != "chapel" {
			t.Fatalf("canonical exact (potion skipped): got %q, want chapel", got)
		}
		// False-condition priority: guilds still takes smithy via its
		// priority scan; canonical falls back alphabetically (feast).
		owner2 := commonTestPlayer("o2", []CardCondition{commonNever("smithy")})
		if got := guildsExactCostAction(owner2, k, 4); got != "smithy" {
			t.Fatalf("old guilds exact (condition ignored): got %q, want smithy", got)
		}
		if got := ChooseGainExactCost(owner2, opp, k, 4, true); got != "feast" {
			t.Fatalf("canonical exact fallback: got %q, want feast", got)
		}
		owner3 := commonTestPlayer("o3", []CardCondition{commonAlways("smithy")})
		k3 := commonTestKingdom(map[string]int{"smithy": 10, "feast": 10})
		if !darkagesGainActionExact(owner3, k3, 4) || owner3.Cards["feast"] != 1 {
			t.Fatal("old darkages exact should gain feast (alphabetical, no priority phase)")
		}
		if got := ChooseGainExactCost(owner3, opp, k3, 4, true); got != "smithy" {
			t.Fatalf("canonical exact priority: got %q, want smithy", got)
		}
	}
}
