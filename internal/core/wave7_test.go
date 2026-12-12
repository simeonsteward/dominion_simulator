package core

import (
	"math/rand"
	"strings"
	"testing"
)

// Tests for the Wave-7 mechanics (see docs/mechanics-hooks.md "Wave 7"):
// the trait watcher zone in fireWatch, the five new trait-step fields
// (TurnStartHand / CleanupHand / Shuffle / PostDraw / Play), the
// Deluded/Envious buy-phase returns, and Inherited setup replacement.
// Trait-step fields are swapped onto the already-registered Plunder
// trait cards (fawning, shy, friendly, fated, tireless, inspiring,
// inherited) and restored via t.Cleanup, mirroring wave6_test.go.

func wave7SwapWatchGain(t *testing.T, cardID string, fn func(owner, other *Player, kingdom *Kingdom, gainedID string)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.WatchGainEffect
	c.WatchGainEffect = fn
	t.Cleanup(func() { c.WatchGainEffect = orig })
}

func wave7SwapWatchTrash(t *testing.T, cardID string, fn func(owner, other *Player, kingdom *Kingdom, trashedID string)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.WatchTrashEffect
	c.WatchTrashEffect = fn
	t.Cleanup(func() { c.WatchTrashEffect = orig })
}

func wave7SwapTraitTurnStartHand(t *testing.T, traitID string, fn func(owner, opponent *Player, kingdom *Kingdom, cardID string)) {
	t.Helper()
	c := MustCard(traitID)
	orig := c.TraitTurnStartHandEffect
	c.TraitTurnStartHandEffect = fn
	t.Cleanup(func() { c.TraitTurnStartHandEffect = orig })
}

func wave7SwapTraitCleanupHand(t *testing.T, traitID string, fn func(owner, opponent *Player, kingdom *Kingdom, cardID string)) {
	t.Helper()
	c := MustCard(traitID)
	orig := c.TraitCleanupHandEffect
	c.TraitCleanupHandEffect = fn
	t.Cleanup(func() { c.TraitCleanupHandEffect = orig })
}

func wave7SwapTraitShuffle(t *testing.T, traitID string, fn func(owner, opponent *Player, kingdom *Kingdom, cardID string)) {
	t.Helper()
	c := MustCard(traitID)
	orig := c.TraitShuffleEffect
	c.TraitShuffleEffect = fn
	t.Cleanup(func() { c.TraitShuffleEffect = orig })
}

func wave7SwapTraitPostDraw(t *testing.T, traitID string, fn func(owner, opponent *Player, kingdom *Kingdom, cardID string)) {
	t.Helper()
	c := MustCard(traitID)
	orig := c.TraitPostDrawEffect
	c.TraitPostDrawEffect = fn
	t.Cleanup(func() { c.TraitPostDrawEffect = orig })
}

func wave7SwapTraitPlay(t *testing.T, traitID string, fn func(owner, opponent *Player, kingdom *Kingdom, cardID string)) {
	t.Helper()
	c := MustCard(traitID)
	orig := c.TraitPlayEffect
	c.TraitPlayEffect = fn
	t.Cleanup(func() { c.TraitPlayEffect = orig })
}

func wave7SwapReserve(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom, trigger string)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.ReserveEffect
	c.ReserveEffect = fn
	t.Cleanup(func() { c.ReserveEffect = orig })
}

func wave7SwapDuration(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.DurationEffect
	c.DurationEffect = fn
	t.Cleanup(func() { c.DurationEffect = orig })
}

func wave7RequireTrait(t *testing.T, id string) {
	t.Helper()
	if !IsCard(id) {
		t.Skipf("trait card %q not registered", id)
	}
}

func wave7IndexOf(list []string, want string) int {
	for i, s := range list {
		if s == want {
			return i
		}
	}
	return -1
}

// Trait watcher zone: a trait card assigned in Kingdom.Traits fires
// its Watch* fields like a shared landscape (owner == other == actor,
// once per watcher per event), enabling Fawning's WatchGain route.
func TestWave7TraitWatcherZone(t *testing.T) {
	wave7RequireTrait(t, "fawning")
	type obs struct {
		owner, other *Player
		id           string
	}
	var seen []obs
	wave7SwapWatchGain(t, "fawning", func(owner, other *Player, _ *Kingdom, gainedID string) {
		seen = append(seen, obs{owner, other, gainedID})
	})
	var trashed []obs
	wave7SwapWatchTrash(t, "fawning", func(owner, other *Player, _ *Kingdom, trashedID string) {
		trashed = append(trashed, obs{owner, other, trashedID})
	})

	p, o, k := newTestPlayers()
	k.Traits["smithy"] = "fawning"
	k.Traits["village"] = "fawning" // same trait on two piles: still one watcher

	// One Gain call of 2 copies is one watch event (dedup).
	if !p.Gain(k, "province", 2) {
		t.Fatal("gain province failed")
	}
	if len(seen) != 1 || seen[0].owner != p || seen[0].other != p || seen[0].id != "province" {
		t.Fatalf("seen=%+v, want one (p,p,province)", seen)
	}

	// Opponent gains with a real opponent: shared-landscape semantics,
	// owner == other == actor (the opponent), not the other player.
	seen = nil
	if !o.gainInternal(k, "province", 1, p) {
		t.Fatal("opponent gain failed")
	}
	if len(seen) != 1 || seen[0].owner != o || seen[0].other != o || seen[0].id != "province" {
		t.Fatalf("seen=%+v, want one (o,o,province)", seen)
	}

	// WatchTrash on the trait card fires through the same zone.
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1
	if !p.trashCardFromHand(k, "copper", 1, o) {
		t.Fatal("trash failed")
	}
	if len(trashed) != 1 || trashed[0].owner != p || trashed[0].other != p || trashed[0].id != "copper" {
		t.Fatalf("trashed=%+v, want one (p,p,copper)", trashed)
	}

	// Untraited kingdom: the trait watcher never fires.
	_, _, k2 := newTestPlayers()
	p2 := hookPlayer("p2", testPriorities())
	seen = nil
	if !p2.Gain(k2, "province", 1) {
		t.Fatal("untraited gain failed")
	}
	if len(seen) != 0 {
		t.Fatalf("untraited kingdom fired trait watcher: %+v", seen)
	}
}

// TraitTurnStartHandEffect: once per traited copy in hand at Turn
// start, after DurationEffects, before CallReserve("turn_start").
func TestWave7TraitTurnStartHandPerCopy(t *testing.T) {
	wave7RequireTrait(t, "shy")
	var order []string
	wave7SwapTraitTurnStartHand(t, "shy", func(_, _ *Player, _ *Kingdom, cardID string) {
		order = append(order, "trait:"+cardID)
	})
	wave7SwapDuration(t, "guide", func(_, _ *Player, _ *Kingdom) {
		order = append(order, "duration")
	})
	wave7SwapReserve(t, "guide", func(_, _ *Player, _ *Kingdom, trigger string) {
		order = append(order, "reserve:"+trigger)
	})

	_, o, k := newTestPlayers()
	k.Traits["smithy"] = "shy"
	p := hookPlayer("p", &PlayerPriorities{Name: "p"})
	p.Hand["smithy"] = 2
	p.Cards["smithy"] = 2
	p.Hand["village"] = 1 // untraited: never fires
	p.Cards["village"] = 1
	p.DurationMat = []string{"guide"}
	p.TavernMat = []string{"guide"}
	p.Deck = obsDeckOf("copper", 10)

	p.Turn(o, k)

	if got := wave7IndexOf(order, "trait:smithy"); got < 0 {
		t.Fatalf("order=%v, want trait:smithy firings", order)
	}
	traitCount := 0
	for _, s := range order {
		if s == "trait:smithy" {
			traitCount++
		}
	}
	if traitCount != 2 {
		t.Fatalf("TraitTurnStartHand firings=%d (%v), want 2 (per copy)", traitCount, order)
	}
	if !(wave7IndexOf(order, "duration") < wave7IndexOf(order, "trait:smithy")) {
		t.Fatalf("order=%v, want DurationEffects before trait turn-start-hand", order)
	}
	if !(wave7IndexOf(order, "trait:smithy") < wave7IndexOf(order, "reserve:turn_start")) {
		t.Fatalf("order=%v, want trait turn-start-hand before CallReserve(turn_start)", order)
	}
}

// TraitCleanupHandEffect: fires before the hand discard (after
// CleanupEffects + tracking reset); a copy the effect moves to the
// deck top survives cleanup and is drawn.
func TestWave7TraitCleanupHandBeforeDiscard(t *testing.T) {
	wave7RequireTrait(t, "friendly")
	firings := 0
	discardLenAtFire := -1
	wave7SwapTraitCleanupHand(t, "friendly", func(owner, _ *Player, _ *Kingdom, cardID string) {
		firings++
		discardLenAtFire = len(owner.Discard)
		if owner.Hand[cardID] > 0 {
			owner.Hand[cardID]--
			owner.Deck = append([]string{cardID}, owner.Deck...)
		}
	})

	_, o, k := newTestPlayers()
	k.Traits["smithy"] = "friendly"
	p := hookPlayer("p", testPriorities())
	p.Deck = obsDeckOf("copper", 10)
	p.Hand["smithy"] = 2
	p.Cards["smithy"] = 2
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1

	p.cleanup(o, k)

	if firings != 2 {
		t.Fatalf("TraitCleanupHand firings=%d, want 2 (per copy)", firings)
	}
	if discardLenAtFire != 0 {
		t.Fatalf("discard len at fire=%d, want 0 (hand not yet discarded)", discardLenAtFire)
	}
	// Both smithies were topdecked before the discard, then drawn.
	if p.Hand["smithy"] != 2 || totalInHand(p) != 5 {
		t.Fatalf("hand=%v total=%d, want 2 smithy in a 5-card hand", p.Hand, totalInHand(p))
	}
	if countID(p.Discard, "smithy") != 0 {
		t.Fatalf("discard=%v, want no smithy (moved copies survive)", p.Discard)
	}
}

// TraitShuffleEffect: once per distinct traited pile ID in the deck
// after the shuffle (sorted), opponent nil, kingdom = lastKingdom.
func TestWave7TraitShuffleDistinct(t *testing.T) {
	wave7RequireTrait(t, "fated")
	var fired []string
	var oppNil bool
	wave7SwapTraitShuffle(t, "fated", func(owner, opponent *Player, _ *Kingdom, cardID string) {
		fired = append(fired, cardID)
		oppNil = opponent == nil
		// Fated-style: move one copy to the top of the deck.
		for i, id := range owner.Deck {
			if id == cardID {
				owner.Deck = append(owner.Deck[:i], owner.Deck[i+1:]...)
				owner.Deck = append([]string{cardID}, owner.Deck...)
				break
			}
		}
	})

	_, _, k := newTestPlayers()
	k.Traits["smithy"] = "fated"
	k.Traits["village"] = "fated"
	p := hookPlayer("p", testPriorities())
	p.lastKingdom = k
	p.Deck = []string{"copper"}
	p.Discard = []string{"smithy", "copper", "smithy", "village"}
	p.shuffle()

	if len(fired) != 2 || fired[0] != "smithy" || fired[1] != "village" {
		t.Fatalf("shuffle firings=%v, want [smithy village] (distinct, sorted)", fired)
	}
	if !oppNil {
		t.Fatal("TraitShuffleEffect opponent must be nil (shuffle has none)")
	}
	if len(p.Deck) != 5 || p.Deck[0] != "village" || p.Deck[1] != "smithy" {
		t.Fatalf("deck=%v, want village/smithy moved to top in firing order", p.Deck)
	}

	// Nil lastKingdom (shuffle outside Turn-driven play): nothing fires.
	fired = nil
	p2 := hookPlayer("p2", testPriorities())
	p2.Discard = []string{"smithy"}
	p2.shuffle()
	if len(fired) != 0 {
		t.Fatalf("nil-kingdom shuffle firings=%v, want none", fired)
	}
}

// TraitPostDrawEffect: fires after the cleanup draw, once per traited
// copy discarded from play; the Tireless-style effect topdecks the
// discarded copy. DurationMat-retained copies are excluded.
func TestWave7TraitPostDrawAfterDraw(t *testing.T) {
	wave7RequireTrait(t, "tireless")
	firings := 0
	handAtFire := -1
	wave7SwapTraitPostDraw(t, "tireless", func(owner, _ *Player, _ *Kingdom, cardID string) {
		firings++
		handAtFire = totalInHand(owner)
		for i := len(owner.Discard) - 1; i >= 0; i-- {
			if owner.Discard[i] == cardID {
				owner.Discard = append(owner.Discard[:i], owner.Discard[i+1:]...)
				owner.Deck = append([]string{cardID}, owner.Deck...)
				break
			}
		}
	})

	_, o, k := newTestPlayers()
	k.Traits["smithy"] = "tireless"
	p := hookPlayer("p", testPriorities())
	p.Deck = obsDeckOf("copper", 10)
	p.CardsInPlay = []string{"smithy", "copper"}
	p.Cards["smithy"] = 1
	p.Cards["copper"] = 1

	p.cleanup(o, k)

	if firings != 1 {
		t.Fatalf("TraitPostDraw firings=%d, want 1", firings)
	}
	if handAtFire != 5 {
		t.Fatalf("hand size at TraitPostDraw=%d, want 5 (fires after the draw)", handAtFire)
	}
	if len(p.Deck) == 0 || p.Deck[0] != "smithy" {
		t.Fatalf("deck=%v, want tireless smithy topdecked after draw", p.Deck)
	}
	if countID(p.Discard, "smithy") != 0 || countID(p.Discard, "copper") != 1 {
		t.Fatalf("discard=%v, want copper only (smithy topdecked)", p.Discard)
	}

	// Retained by DurationMat: never discarded from play, no firing.
	firings = 0
	p2 := hookPlayer("p2", testPriorities())
	p2.Deck = obsDeckOf("copper", 10)
	p2.CardsInPlay = []string{"smithy"}
	p2.DurationMat = []string{"smithy"}
	p2.Cards["smithy"] = 1
	p2.cleanup(o, k)
	if firings != 0 {
		t.Fatalf("retained-copy TraitPostDraw firings=%d, want 0", firings)
	}
	if countID(p2.CardsInPlay, "smithy") != 1 {
		t.Fatalf("retained copy should stay in play: %v", p2.CardsInPlay)
	}
}

// TraitPlayEffect: once per play of the traited card only, ordered
// fireWatchPlay -> trait play -> CallReserve("after_action").
func TestWave7TraitPlayOrder(t *testing.T) {
	wave7RequireTrait(t, "inspiring")
	var order []string
	wave7SwapTraitPlay(t, "inspiring", func(_, _ *Player, _ *Kingdom, cardID string) {
		order = append(order, "trait:"+cardID)
	})
	c := MustCard("smithy")
	origWatch := c.WatchPlayEffect
	c.WatchPlayEffect = func(_, _, _ *Player, _ *Kingdom, playedID string) {
		order = append(order, "watch:"+playedID)
	}
	t.Cleanup(func() { c.WatchPlayEffect = origWatch })
	wave7SwapReserve(t, "guide", func(_, _ *Player, _ *Kingdom, trigger string) {
		order = append(order, "reserve:"+trigger)
	})

	_, o, k := newTestPlayers()
	k.Traits["smithy"] = "inspiring"
	p := hookPlayer("p", &PlayerPriorities{
		Name:               "p",
		ActionPlayPriority: []CardCondition{{CardID: "smithy", Condition: always()}, {CardID: "village", Condition: always()}},
	})
	p.Hand["smithy"] = 1
	p.Cards["smithy"] = 1
	p.Hand["village"] = 1
	p.Cards["village"] = 1
	p.Actions = 2
	p.TavernMat = []string{"guide"}
	p.Deck = obsDeckOf("copper", 10)

	if !p.PlayActionFromHand("smithy", o, k) {
		t.Fatal("smithy play failed")
	}
	if !p.PlayActionFromHand("village", o, k) {
		t.Fatal("village play failed")
	}

	wi, ti, ri := wave7IndexOf(order, "watch:smithy"), wave7IndexOf(order, "trait:smithy"), wave7IndexOf(order, "reserve:after_action")
	if !(wi >= 0 && wi < ti && ti < ri) {
		t.Fatalf("order=%v, want watch < trait < reserve(after_action)", order)
	}
	traitCount := 0
	for _, s := range order {
		if strings.HasPrefix(s, "trait:") {
			traitCount++
		}
	}
	if traitCount != 1 {
		t.Fatalf("TraitPlay firings=%d (%v), want 1 (traited plays only)", traitCount, order)
	}
}

// hookDepth guard for the new trait steps: entry at hookDepth > 0
// skips the batch; a firing batch does not leak hookDepth.
func TestWave7TraitStepHookDepthGuard(t *testing.T) {
	wave7RequireTrait(t, "inspiring")
	calls := 0
	wave7SwapTraitPlay(t, "inspiring", func(_, _ *Player, _ *Kingdom, _ string) { calls++ })

	p, o, k := newTestPlayers()
	k.Traits["smithy"] = "inspiring"

	k.hookDepth = 1
	fireTraitPlayEffect(p, o, k, "smithy")
	if calls != 0 {
		t.Fatalf("calls=%d at hookDepth=1, want 0 (skipped)", calls)
	}
	k.hookDepth = 0
	fireTraitPlayEffect(p, o, k, "smithy")
	if calls != 1 {
		t.Fatalf("calls=%d at hookDepth=0, want 1", calls)
	}
	if k.hookDepth != 0 {
		t.Fatalf("hookDepth=%d after trait play batch, want 0 (no increment leak)", k.hookDepth)
	}

	// Nil kingdom: nothing, no panic.
	fireTraitPlayEffect(p, o, nil, "smithy")
	p.fireTraitTurnStartHandEffects(o, nil)
	fireTraitPostDrawEffects(p, o, nil, []string{"smithy"})
	if calls != 1 {
		t.Fatalf("calls=%d after nil-kingdom steps, want 1", calls)
	}
}

// Deluded: returned at PurchasePhase entry and blocks Action buys for
// that one phase only (treasures still buyable; gains unaffected).
func TestWave7DeludedBlocksActionBuysOnePhase(t *testing.T) {
	_, o, k := newTestPlayers()
	p := hookPlayer("p", &PlayerPriorities{
		Name: "p",
		BuyPriority: []CardCondition{
			{CardID: "smithy", Condition: always()}, // Action: blocked while Deluded
			{CardID: "silver", Condition: always()}, // Treasure: still buyable
		},
	})
	p.Deluded = true
	p.Coins = 10
	p.Buys = 1
	p.PurchasePhase(o, k)
	if p.Deluded {
		t.Fatal("Deluded must be returned at PurchasePhase entry")
	}
	if p.Cards["smithy"] != 0 || p.Cards["silver"] != 1 {
		t.Fatalf("cards=%v, want silver only while Deluded", p.Cards)
	}

	// Next phase: Deluded gone, Action buys work again.
	p.Coins = 10
	p.Buys = 1
	p.PurchasePhase(o, k)
	if p.Cards["smithy"] != 1 {
		t.Fatalf("cards=%v, want smithy buyable the phase after Deluded", p.Cards)
	}

	// Debt-blocked exit: Deluded is still returned at entry.
	p2 := hookPlayer("p2", &PlayerPriorities{
		Name:        "p2",
		BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}},
	})
	p2.Deluded = true
	p2.Debt = 5
	p2.PurchasePhase(o, k)
	if p2.Deluded {
		t.Fatal("Deluded must clear even on the debt-blocked exit")
	}
	if p2.Cards["silver"] != 0 {
		t.Fatalf("debt-blocked player bought silver: %v", p2.Cards)
	}
}

// Envious: Silver/Gold plays this turn (PlayTreasures, which precedes
// PurchasePhase) are discounted; the flag clears at end of buy phase.
func TestWave7EnviousClearsAtEndOfBuyPhase(t *testing.T) {
	_, o, k := newTestPlayers()
	p := hookPlayer("p", &PlayerPriorities{
		Name:                 "p",
		TreasurePlayPriority: []CardCondition{{CardID: "silver", Condition: always()}},
		BuyPriority:          []CardCondition{{CardID: "silver", Condition: always()}},
	})
	p.Envious = true
	p.Hand["silver"] = 2
	p.Cards["silver"] = 2
	p.PlayTreasures(o, k)
	if p.Coins != 2 {
		t.Fatalf("Coins=%d after 2 envious silvers, want 2 ($4-$2)", p.Coins)
	}
	if !p.Envious {
		t.Fatal("Envious must persist until endOfBuyPhase")
	}

	p.Buys = 1
	p.PurchasePhase(o, k) // buys nothing affordable ($2 < $3); end-of-buy still runs
	if p.Envious {
		t.Fatal("Envious must clear at endOfBuyPhase")
	}

	// Undiscounted from now on.
	p.Coins = 0
	p.Hand["silver"] = 1
	p.PlayTreasures(o, k)
	if p.Coins != 2 {
		t.Fatalf("Coins=%d after returned Envious, want full $2 from one silver", p.Coins)
	}
}

// Inherited setup: setupStartingDecks replaces one starting Estate
// per player with the inherited-traited pile card (supply-1 each),
// via Gain (to discard) with hook/track effects suppressed.
func TestWave7InheritedSetupReplacement(t *testing.T) {
	wave7RequireTrait(t, "inherited")
	k := NewKingdom(2)
	k.RestrictToKingdom([]string{"smithy"}, nil)
	k.Traits["smithy"] = "inherited"
	smithyBefore := k.PileCount("smithy")
	estateBefore := k.PileCount("estate")
	if smithyBefore != 10 {
		t.Fatalf("smithy pile=%d before setup, want 10", smithyBefore)
	}

	p1 := NewPlayer("p1", testPriorities(), rand.New(rand.NewSource(1)))
	p2 := NewPlayer("p2", testPriorities(), rand.New(rand.NewSource(2)))
	if err := setupStartingDecks(k, 42, p1, p2); err != nil {
		t.Fatalf("setupStartingDecks: %v", err)
	}

	for i, p := range []*Player{p1, p2} {
		if p.Cards["estate"] != 2 {
			t.Errorf("player %d Estates=%d, want 2 (one replaced)", i+1, p.Cards["estate"])
		}
		if p.Cards["smithy"] != 1 {
			t.Errorf("player %d smithy=%d, want 1 inherited copy", i+1, p.Cards["smithy"])
		}
		if p.Cards["copper"] != 7 {
			t.Errorf("player %d copper=%d, want 7", i+1, p.Cards["copper"])
		}
		total := 0
		for _, n := range p.Cards {
			total += n
		}
		if total != 10 {
			t.Errorf("player %d total cards=%d, want 10", i+1, total)
		}
		// Zones agree with ownership: 2 estates remain somewhere,
		// the inherited smithy sits in the discard pile.
		estateZones := countID(p.Discard, "estate") + countID(p.Deck, "estate") + p.Hand["estate"]
		if estateZones != 2 {
			t.Errorf("player %d estate zones=%d, want 2", i+1, estateZones)
		}
		if countID(p.Discard, "smithy") != 1 {
			t.Errorf("player %d discard=%v, want inherited smithy in discard", i+1, p.Discard)
		}
		if len(p.GainedThisTurn) != 0 {
			t.Errorf("player %d GainedThisTurn=%v, want empty (setup replacement is not a gain)", i+1, p.GainedThisTurn)
		}
	}
	if got := k.PileCount("smithy"); got != smithyBefore-2 {
		t.Fatalf("smithy pile=%d after setup, want %d (one per player)", got, smithyBefore-2)
	}
	if got := k.PileCount("estate"); got != estateBefore {
		t.Fatalf("estate pile=%d, want unchanged %d (replaced Estates go to the box)", got, estateBefore)
	}
	if k.EmptyPilesTo != 3 || k.GameState == GameOver {
		t.Fatalf("setup must not count toward game end: EmptyPilesTo=%d state=%v", k.EmptyPilesTo, k.GameState)
	}
}
