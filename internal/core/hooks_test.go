package core

import (
	"math/rand"
	"testing"
)

// Tests for the Phase-2 mechanics foundation (see docs/mechanics-hooks.md).
// Hook fields on existing registered cards are temporarily swapped and
// restored via t.Cleanup, so the global registry is never polluted with
// test-only cards.

func neverCond() CompiledCondition {
	return func(_ *Player, _ *Player, _ *Kingdom) bool { return false }
}

func hookPlayer(name string, prio *PlayerPriorities) *Player {
	return NewPlayer(name, prio, rand.New(rand.NewSource(1)))
}

func withOnGainHook(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.OnGainEffect
	c.OnGainEffect = fn
	t.Cleanup(func() { c.OnGainEffect = orig })
}

func withOnTrashHook(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.OnTrashEffect
	c.OnTrashEffect = fn
	t.Cleanup(func() { c.OnTrashEffect = orig })
}

func withOnBuyHook(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom, boughtID string)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.OnBuyEffect
	c.OnBuyEffect = fn
	t.Cleanup(func() { c.OnBuyEffect = orig })
}

func withOnDiscardHook(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.OnDiscardEffect
	c.OnDiscardEffect = fn
	t.Cleanup(func() { c.OnDiscardEffect = orig })
}

func withCleanupHook(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.CleanupEffect
	c.CleanupEffect = fn
	t.Cleanup(func() { c.CleanupEffect = orig })
}

func withDurationHook(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.DurationEffect
	c.DurationEffect = fn
	t.Cleanup(func() { c.DurationEffect = orig })
}

func withReserveHook(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom, trigger string)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.ReserveEffect
	c.ReserveEffect = fn
	t.Cleanup(func() { c.ReserveEffect = orig })
}

func withPlayActionHook(t *testing.T, cardID string, fn ActionEffect) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.PlayAction
	c.PlayAction = fn
	t.Cleanup(func() { c.PlayAction = orig })
}

func countID(list []string, id string) int {
	n := 0
	for _, x := range list {
		if x == id {
			n++
		}
	}
	return n
}

// PlayTreasureFull is preferred over PlayTreasure; direct
// PlayTreasureFromHand passes nil opponent/kingdom, PlayTreasures threads
// the real ones.
func TestPlayTreasureFullPreferred(t *testing.T) {
	p, o, k := newTestPlayers()
	card := MustCard("copper")
	origFull, origLegacy := card.PlayTreasureFull, card.PlayTreasure
	fullCalls, legacyCalls, fullQty := 0, 0, 0
	var fullOpp *Player
	var fullKingdom *Kingdom
	card.PlayTreasureFull = func(_ *Player, opponent *Player, kingdom *Kingdom, quantity int) {
		fullCalls++
		fullQty = quantity
		fullOpp = opponent
		fullKingdom = kingdom
	}
	card.PlayTreasure = func(_ *Player, _ int) { legacyCalls++ }
	t.Cleanup(func() { card.PlayTreasureFull, card.PlayTreasure = origFull, origLegacy })

	p.Hand["copper"] = 2
	if !p.PlayTreasureFromHand("copper", 2) {
		t.Fatal("expected to play 2 coppers")
	}
	if fullCalls != 1 || fullQty != 2 {
		t.Fatalf("PlayTreasureFull calls=%d qty=%d, want 1/2", fullCalls, fullQty)
	}
	if legacyCalls != 0 {
		t.Fatalf("legacy PlayTreasure called %d times, want 0", legacyCalls)
	}
	if fullOpp != nil || fullKingdom != nil {
		t.Fatal("direct PlayTreasureFromHand should pass nil opponent/kingdom")
	}

	// Via PlayTreasures the real opponent/kingdom are threaded through.
	p.Hand["copper"] = 1
	p.PlayTreasures(o, k)
	if fullCalls != 2 || fullQty != 1 {
		t.Fatalf("after PlayTreasures calls=%d qty=%d, want 2/1", fullCalls, fullQty)
	}
	if fullOpp != o || fullKingdom != k {
		t.Fatal("PlayTreasures should thread opponent/kingdom into PlayTreasureFull")
	}
}

// OnGainEffect fires once per copy from every Gain* path, with nil
// opponent for standalone helpers and the kingdom available.
func TestOnGainFiresPerCopy(t *testing.T) {
	p, _, k := newTestPlayers()
	calls, nilOpp, kingdomOK := 0, 0, 0
	withOnGainHook(t, "copper", func(_ *Player, opponent *Player, kingdom *Kingdom) {
		calls++
		if opponent == nil {
			nilOpp++
		}
		if kingdom == k {
			kingdomOK++
		}
	})
	if !p.Gain(k, "copper", 2) {
		t.Fatal("Gain failed")
	}
	if calls != 2 {
		t.Fatalf("Gain: calls=%d, want 2", calls)
	}
	if !p.GainToHand(k, "copper", 1) || !p.GainToTopDeck(k, "copper", 1) || !p.GainToExile(k, "copper", 1) {
		t.Fatal("a Gain* path failed")
	}
	if calls != 5 {
		t.Fatalf("after all Gain* paths calls=%d, want 5", calls)
	}
	if nilOpp != 5 {
		t.Fatalf("standalone Gain* should pass nil opponent, saw nil %d/5 times", nilOpp)
	}
	if kingdomOK != 5 {
		t.Fatalf("kingdom should be passed through, saw it %d/5 times", kingdomOK)
	}
	if p.Cards["copper"] != 5 {
		t.Fatalf("Cards[copper]=%d, want 5", p.Cards["copper"])
	}
}

// Re-entrancy: an OnGainEffect that gains again must not recurse.
func TestOnGainReentrancyGuard(t *testing.T) {
	p, _, k := newTestPlayers()
	calls := 0
	withOnGainHook(t, "copper", func(owner *Player, _ *Player, kingdom *Kingdom) {
		calls++
		_ = owner.Gain(kingdom, "copper", 1)
	})
	if !p.Gain(k, "copper", 1) {
		t.Fatal("Gain failed")
	}
	if calls != 1 {
		t.Fatalf("hook calls=%d, want 1 (nested gain hook suppressed)", calls)
	}
	if p.Cards["copper"] != 2 {
		t.Fatalf("Cards[copper]=%d, want 2 (outer + nested gain both land)", p.Cards["copper"])
	}
	if k.hookDepth != 0 {
		t.Fatalf("hookDepth=%d after gain, want 0", k.hookDepth)
	}
}

// OnBuyEffect fires in PurchasePhase after gain+overpay, with the real
// opponent; gains made inside OnBuy do not fire OnGain (guard).
func TestOnBuyFiresInPurchasePhase(t *testing.T) {
	_, o, k := newTestPlayers()
	prio := &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}
	p := hookPlayer("p", prio)
	calls := 0
	var gotBought string
	var gotOpp *Player
	withOnBuyHook(t, "silver", func(_ *Player, opponent *Player, _ *Kingdom, boughtID string) {
		calls++
		gotBought = boughtID
		gotOpp = opponent
	})
	p.Coins = 10
	p.Buys = 1
	p.PurchasePhase(o, k)
	if calls != 1 || gotBought != "silver" {
		t.Fatalf("OnBuy calls=%d bought=%q, want 1/silver", calls, gotBought)
	}
	if gotOpp != o {
		t.Fatal("OnBuyEffect should receive the real opponent")
	}
	if p.Cards["silver"] != 1 || countID(p.BoughtThisTurn, "silver") != 1 {
		t.Fatal("buy did not land (Cards/BoughtThisTurn)")
	}

	// Guard cross-check: a gain inside OnBuy must not fire OnGain.
	gainCalls := 0
	withOnGainHook(t, "copper", func(_ *Player, _ *Player, _ *Kingdom) { gainCalls++ })
	withOnBuyHook(t, "silver", func(owner *Player, _ *Player, kingdom *Kingdom, _ string) {
		_ = owner.Gain(kingdom, "copper", 1)
	})
	p2 := hookPlayer("p2", prio)
	p2.Coins = 10
	p2.Buys = 1
	p2.PurchasePhase(o, k)
	if p2.Cards["copper"] != 1 {
		t.Fatalf("nested gain inside OnBuy: Cards[copper]=%d, want 1", p2.Cards["copper"])
	}
	if gainCalls != 0 {
		t.Fatalf("OnGain fired %d times inside OnBuy, want 0 (guarded)", gainCalls)
	}
}

// OnTrashEffect fires once per copy trashed via TrashCardFromHand, and not
// on a failed trash.
func TestOnTrashFiresPerCopy(t *testing.T) {
	p, _, k := newTestPlayers()
	calls, nilOpp := 0, 0
	withOnTrashHook(t, "copper", func(_ *Player, opponent *Player, _ *Kingdom) {
		calls++
		if opponent == nil {
			nilOpp++
		}
	})
	p.Hand["copper"] = 3
	p.Cards["copper"] = 3
	if p.TrashCardFromHand(k, "copper", 5) {
		t.Fatal("trash of 5 from hand of 3 should fail")
	}
	if calls != 0 {
		t.Fatalf("failed trash fired hook %d times, want 0", calls)
	}
	if !p.TrashCardFromHand(k, "copper", 2) {
		t.Fatal("trash failed")
	}
	if calls != 2 || nilOpp != 2 {
		t.Fatalf("calls=%d nilOpp=%d, want 2/2", calls, nilOpp)
	}
	if k.Trash["copper"] != 2 || p.Hand["copper"] != 1 || p.Cards["copper"] != 1 {
		t.Fatal("trash state wrong (Trash/Hand/Cards)")
	}
}

// OnDiscardEffect fires per copy from DiscardCardFromHand and DiscardHand,
// with nil opponent/kingdom (those helpers have neither).
func TestOnDiscardFiresPerCopy(t *testing.T) {
	p, _, _ := newTestPlayers()
	calls, nilBoth := 0, 0
	withOnDiscardHook(t, "copper", func(_ *Player, opponent *Player, kingdom *Kingdom) {
		calls++
		if opponent == nil && kingdom == nil {
			nilBoth++
		}
	})
	p.Hand["copper"] = 2
	p.Hand["silver"] = 1
	if !p.DiscardCardFromHand("copper", 2) {
		t.Fatal("discard failed")
	}
	if calls != 2 {
		t.Fatalf("DiscardCardFromHand: calls=%d, want 2", calls)
	}
	p.Hand["copper"] = 1
	p.DiscardHand()
	if calls != 3 {
		t.Fatalf("DiscardHand: calls=%d, want 3", calls)
	}
	if nilBoth != 3 {
		t.Fatalf("discard hooks should get nil opponent/kingdom, saw nil/nil %d/3", nilBoth)
	}
	if totalInHand(p) != 0 {
		t.Fatal("hand should be empty after DiscardHand")
	}
}

// CleanupEffect fires once per discarded in-play copy; copies counted in
// DurationMat are retained in play, skip the effect, and keep Cards counts.
func TestCleanupEffectAndDurationMatRetention(t *testing.T) {
	calls, nilCtx := 0, 0
	withCleanupHook(t, "copper", func(_ *Player, opponent *Player, kingdom *Kingdom) {
		calls++
		if opponent == nil && kingdom == nil {
			nilCtx++
		}
	})

	// Part A: no DurationMat — every in-play copy fires and is discarded.
	p, _, _ := newTestPlayers()
	p.CardsInPlay = []string{"copper", "copper", "silver"}
	p.Cards["copper"] = 2
	p.Cards["silver"] = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper"}
	p.Cleanup()
	if calls != 2 {
		t.Fatalf("CleanupEffect calls=%d, want 2", calls)
	}
	if nilCtx != 2 {
		t.Fatalf("direct Cleanup() should pass nil opponent/kingdom, saw %d/2", nilCtx)
	}
	if len(p.CardsInPlay) != 0 || countID(p.Discard, "copper") != 2 || countID(p.Discard, "silver") != 1 {
		t.Fatalf("post-cleanup state wrong: inPlay=%v discard=%v", p.CardsInPlay, p.Discard)
	}
	if p.Cards["copper"] != 2 {
		t.Fatalf("Cards[copper]=%d, want 2 (discard keeps ownership)", p.Cards["copper"])
	}

	// Part B: DurationMat has 1 copper, in play has 2 — one retained (no
	// effect), one fires and is discarded.
	p2, _, _ := newTestPlayers()
	p2.DurationMat = []string{"copper"}
	p2.CardsInPlay = []string{"copper", "copper"}
	p2.Cards["copper"] = 2
	p2.Deck = []string{"copper", "copper", "copper", "copper", "copper"}
	p2.Cleanup()
	if calls != 3 {
		t.Fatalf("CleanupEffect calls=%d, want 3 (only the non-retained copy fires)", calls)
	}
	if len(p2.CardsInPlay) != 1 || p2.CardsInPlay[0] != "copper" {
		t.Fatalf("retained in play=%v, want [copper]", p2.CardsInPlay)
	}
	if countID(p2.Discard, "copper") != 1 {
		t.Fatalf("discard copper=%d, want 1", countID(p2.Discard, "copper"))
	}
	if p2.Cards["copper"] != 2 {
		t.Fatalf("Cards[copper]=%d, want 2 (retained copy still owned)", p2.Cards["copper"])
	}
	if len(p2.DurationMat) != 1 {
		t.Fatal("Cleanup must not consume DurationMat entries")
	}
}

// DurationEffect fires at Turn start (after Villagers, before actions),
// and a DurationMat copy survives the whole Turn's Cleanup.
func TestDurationEffectAtTurnStart(t *testing.T) {
	_, o, k := newTestPlayers()
	prio := &PlayerPriorities{
		Name:                 "p",
		BuyPriority:          []CardCondition{{CardID: "silver", Condition: always()}},
		ActionPlayPriority:   []CardCondition{{CardID: "smithy", Condition: always()}},
		TreasurePlayPriority: []CardCondition{{CardID: "copper", Condition: always()}},
	}
	p := hookPlayer("p", prio)
	calls := 0
	seenActions, seenVillagers := -1, -1
	oppOK := false
	withDurationHook(t, "copper", func(owner *Player, opponent *Player, _ *Kingdom) {
		calls++
		seenActions = owner.Actions
		seenVillagers = owner.Villagers
		oppOK = opponent == o
	})
	p.DurationMat = []string{"copper"}
	p.CardsInPlay = []string{"copper"}
	p.Cards["copper"] = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	p.Actions = 0
	p.Villagers = 3
	p.Turn(o, k)
	if calls != 1 {
		t.Fatalf("DurationEffect calls=%d, want 1", calls)
	}
	if seenVillagers != 0 || seenActions != 3 {
		t.Fatalf("at DurationEffect: Villagers=%d Actions=%d, want 0/3 (Villagers applied first)", seenVillagers, seenActions)
	}
	if !oppOK {
		t.Fatal("DurationEffect should receive the real opponent in Turn")
	}
	if len(p.CardsInPlay) != 1 || p.CardsInPlay[0] != "copper" {
		t.Fatalf("after Turn cleanup inPlay=%v, want retained [copper]", p.CardsInPlay)
	}
	if p.Cards["copper"] != 1 {
		t.Fatalf("Cards[copper]=%d, want 1", p.Cards["copper"])
	}
}

// NightPhase / PlayNightFromHand play Night cards without consuming
// Actions, via NightPlayPriority or the ActionPlayPriority fallback.
func TestNightPhasePlaysNightCard(t *testing.T) {
	if !IsCard("guardian") || !MustCard("guardian").HasType(CardTypeNight) {
		t.Skip("no registered Night card (guardian) in this build")
	}
	_, o, k := newTestPlayers()

	// Direct play: no Action consumption, effect runs.
	p := hookPlayer("p", &PlayerPriorities{Name: "p"})
	p.Hand["guardian"] = 1
	p.Actions = 0
	if !p.PlayNightFromHand("guardian", o, k) {
		t.Fatal("PlayNightFromHand(guardian) failed")
	}
	if p.Actions != 0 {
		t.Fatalf("Actions=%d, want 0 (Night consumes no Action)", p.Actions)
	}
	if p.Hand["guardian"] != 0 || countID(p.CardsInPlay, "guardian") != 1 {
		t.Fatal("guardian should have moved hand -> in play")
	}
	if p.NextTurnCoins != 1 {
		t.Fatalf("guardian effect did not run: NextTurnCoins=%d, want 1", p.NextTurnCoins)
	}
	// Non-Night cards are rejected.
	p.Hand["smithy"] = 1
	if p.PlayNightFromHand("smithy", o, k) {
		t.Fatal("PlayNightFromHand(smithy) should be false (not Night)")
	}
	if p.Hand["smithy"] != 1 {
		t.Fatal("rejected night play must not touch hand")
	}

	// Via NightPlayPriority.
	p2 := hookPlayer("p2", &PlayerPriorities{
		Name:              "p2",
		NightPlayPriority: []CardCondition{{CardID: "guardian", Condition: always()}},
	})
	p2.Hand["guardian"] = 1
	p2.Actions = 0
	p2.NightPhase(o, k)
	if countID(p2.CardsInPlay, "guardian") != 1 || p2.Actions != 0 {
		t.Fatalf("NightPhase (explicit priority) failed: inPlay=%v Actions=%d", p2.CardsInPlay, p2.Actions)
	}

	// Compat fallback: NightPlayPriority empty, Night card listed as an
	// action; a non-Night action in the same list is not night-played.
	p3 := hookPlayer("p3", &PlayerPriorities{
		Name:               "p3",
		ActionPlayPriority: []CardCondition{{CardID: "smithy", Condition: always()}, {CardID: "guardian", Condition: always()}},
	})
	p3.Hand["guardian"] = 1
	p3.Hand["smithy"] = 1
	p3.Actions = 0
	p3.NightPhase(o, k)
	if countID(p3.CardsInPlay, "guardian") != 1 {
		t.Fatal("NightPhase fallback should play the Night card")
	}
	if p3.Hand["smithy"] != 1 {
		t.Fatal("NightPhase fallback must not play non-Night actions")
	}
}

// CallReserve fires with "turn_start" and "after_action"; effects may
// remove themselves from TavernMat.
func TestCallReserveTriggers(t *testing.T) {
	if !IsCard("guide") || !MustCard("guide").HasType(CardTypeReserve) {
		t.Skip("no registered Reserve card (guide) in this build")
	}
	_, o, k := newTestPlayers()
	var triggers []string
	oppOK := true
	withReserveHook(t, "guide", func(_ *Player, opponent *Player, _ *Kingdom, trigger string) {
		triggers = append(triggers, trigger)
		if opponent != o {
			oppOK = false
		}
	})

	p := hookPlayer("p", testPriorities())
	p.TavernMat = []string{"guide"}
	p.CallReserve("turn_start", o, k)
	if len(triggers) != 1 || triggers[0] != "turn_start" {
		t.Fatalf("direct CallReserve triggers=%v, want [turn_start]", triggers)
	}

	// Playing any action triggers "after_action".
	p.Hand["smithy"] = 1
	p.Actions = 1
	p.Deck = []string{"copper", "copper", "copper"}
	if !p.PlayActionFromHand("smithy", o, k) {
		t.Fatal("PlayActionFromHand(smithy) failed")
	}
	if len(triggers) != 2 || triggers[1] != "after_action" {
		t.Fatalf("after action triggers=%v, want second=after_action", triggers)
	}
	if !oppOK {
		t.Fatal("ReserveEffect should receive the real opponent")
	}

	// Turn start triggers "turn_start"; Wave 3 adds the end-of-buy
	// reserve trigger ("end_of_buy") at PurchasePhase end, so a full
	// Turn now records both (see docs/mechanics-hooks.md).
	triggers = nil
	p2 := hookPlayer("p2", &PlayerPriorities{
		Name:                 "p2",
		BuyPriority:          []CardCondition{{CardID: "silver", Condition: always()}},
		ActionPlayPriority:   []CardCondition{{CardID: "smithy", Condition: always()}},
		TreasurePlayPriority: []CardCondition{{CardID: "copper", Condition: always()}},
	})
	p2.TavernMat = []string{"guide"}
	p2.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	p2.Turn(o, k)
	if len(triggers) != 2 || triggers[0] != "turn_start" || triggers[1] != "end_of_buy" {
		t.Fatalf("Turn triggers=%v, want [turn_start end_of_buy]", triggers)
	}
}

func TestCallReserveEffectMayRemoveItself(t *testing.T) {
	if !IsCard("guide") {
		t.Skip("no registered Reserve card (guide) in this build")
	}
	_, o, k := newTestPlayers()
	calls := 0
	withReserveHook(t, "guide", func(owner *Player, _ *Player, _ *Kingdom, _ string) {
		calls++
		kept := owner.TavernMat[:0]
		for _, id := range owner.TavernMat {
			if id != "guide" {
				kept = append(kept, id)
			}
		}
		owner.TavernMat = kept
	})
	p := hookPlayer("p", testPriorities())
	p.TavernMat = []string{"guide"}
	p.CallReserve("turn_start", o, k)
	p.CallReserve("turn_start", o, k)
	if calls != 1 {
		t.Fatalf("calls=%d, want 1 (effect removed itself after first call)", calls)
	}
	if len(p.TavernMat) != 0 {
		t.Fatalf("TavernMat=%v, want empty", p.TavernMat)
	}
}

// Shuffle stable-partitions Shadow cards to the bottom of the deck.
func TestShufflePartitionsShadowToBottom(t *testing.T) {
	if !IsCard("alley") || !MustCard("alley").HasType(CardTypeShadow) {
		t.Skip("no registered Shadow card (alley) in this build")
	}
	p, _, _ := newTestPlayers()
	p.Deck = []string{"copper"}
	p.Discard = []string{"alley", "silver", "alley", "gold"}
	p.shuffle()
	if len(p.Deck) != 5 {
		t.Fatalf("deck len=%d, want 5 (%v)", len(p.Deck), p.Deck)
	}
	if p.Deck[3] != "alley" || p.Deck[4] != "alley" {
		t.Fatalf("shadow cards should be at the bottom, deck=%v", p.Deck)
	}
	top := map[string]int{}
	for _, id := range p.Deck[:3] {
		top[id]++
	}
	if top["copper"] != 1 || top["silver"] != 1 || top["gold"] != 1 {
		t.Fatalf("non-shadow cards should be on top, deck=%v", p.Deck)
	}
	if len(p.Discard) != 0 {
		t.Fatal("discard should be merged into deck")
	}
}

// ActionPhase plays a top-of-deck Shadow Action when a matching
// ActionPlayPriority condition is true; false/no-entry conditions do not.
func TestActionPhasePlaysShadowFromDeck(t *testing.T) {
	if !IsCard("alley") || !MustCard("alley").HasType(CardTypeShadow) || !MustCard("alley").HasType(CardTypeAction) {
		t.Skip("no registered Shadow Action (alley) in this build")
	}
	_, o, k := newTestPlayers()
	played := 0
	withPlayActionHook(t, "alley", func(_ *Player, _ *Player, _ *Kingdom) { played++ })

	// Condition true -> played from deck top, Action consumed.
	p := hookPlayer("p", &PlayerPriorities{
		Name:               "p",
		ActionPlayPriority: []CardCondition{{CardID: "alley", Condition: always()}},
	})
	p.Actions = 1
	p.Deck = []string{"alley", "copper", "copper", "copper", "copper"}
	p.ActionPhase(o, k)
	if played != 1 {
		t.Fatalf("alley PlayAction calls=%d, want 1", played)
	}
	if countID(p.CardsInPlay, "alley") != 1 || len(p.Deck) != 4 || p.Deck[0] != "copper" {
		t.Fatalf("shadow play state wrong: inPlay=%v deck=%v", p.CardsInPlay, p.Deck)
	}
	if p.Actions != 0 {
		t.Fatalf("Actions=%d, want 0", p.Actions)
	}

	// Condition false -> not played.
	p2 := hookPlayer("p2", &PlayerPriorities{
		Name:               "p2",
		ActionPlayPriority: []CardCondition{{CardID: "alley", Condition: neverCond()}},
	})
	p2.Actions = 1
	p2.Deck = []string{"alley", "copper"}
	p2.ActionPhase(o, k)
	if played != 1 || len(p2.Deck) != 2 || p2.Deck[0] != "alley" || len(p2.CardsInPlay) != 0 {
		t.Fatal("shadow card with false condition must not be played")
	}

	// No matching priority entry -> not played.
	p3 := hookPlayer("p3", &PlayerPriorities{Name: "p3"})
	p3.Actions = 1
	p3.Deck = []string{"alley", "copper"}
	p3.ActionPhase(o, k)
	if played != 1 || len(p3.Deck) != 2 || p3.Deck[0] != "alley" {
		t.Fatal("shadow card without a priority entry must not be played")
	}
}

func TestAttackBlocked(t *testing.T) {
	mk := func() *Player { return hookPlayer("d", testPriorities()) }

	if AttackBlocked(nil) {
		t.Fatal("nil defender must not be blocked")
	}
	if AttackBlocked(mk()) {
		t.Fatal("empty defender must not be blocked")
	}
	d := mk()
	d.Hand["moat"] = 1
	if !AttackBlocked(d) {
		t.Fatal("moat in hand should block")
	}
	d = mk()
	d.CardsInPlay = []string{"lighthouse"}
	if !AttackBlocked(d) {
		t.Fatal("lighthouse in play should block")
	}
	d = mk()
	d.DurationMat = []string{"guardian"}
	if !AttackBlocked(d) {
		t.Fatal("guardian on DurationMat should block")
	}
	d = mk()
	d.CardsInPlay = []string{"champion"}
	if !AttackBlocked(d) {
		t.Fatal("champion in play should block")
	}
	// Heuristic scope: blockers in the wrong zone do not block.
	d = mk()
	d.Hand["lighthouse"] = 1
	if AttackBlocked(d) {
		t.Fatal("lighthouse only in hand should not block")
	}
	d = mk()
	d.CardsInPlay = []string{"moat"}
	if AttackBlocked(d) {
		t.Fatal("moat in play (not hand) should not block")
	}
}

func TestDrawBoonAndHex(t *testing.T) {
	origBoons, origHexes := BoonDeckIDs, HexDeckIDs
	defer func() { BoonDeckIDs, HexDeckIDs = origBoons, origHexes }()

	p, _, _ := newTestPlayers()
	BoonDeckIDs = []string{"test_boon_a", "test_boon_b"}
	HexDeckIDs = []string{"test_hex_a"}
	k := NewKingdom(2)

	seen := map[string]bool{}
	for i := 0; i < 2; i++ {
		id, ok := DrawBoon(p, k)
		if !ok || (id != "test_boon_a" && id != "test_boon_b") {
			t.Fatalf("DrawBoon #%d = %q,%v", i, id, ok)
		}
		if seen[id] {
			t.Fatalf("DrawBoon returned %q twice (must pop)", id)
		}
		seen[id] = true
	}
	if id, ok := DrawBoon(p, k); ok {
		t.Fatalf("DrawBoon on exhausted deck = %q,true, want false", id)
	}
	if id, ok := DrawHex(p, k); !ok || id != "test_hex_a" {
		t.Fatalf("DrawHex = %q,%v, want test_hex_a,true", id, ok)
	}
	if id, ok := DrawHex(p, k); ok {
		t.Fatalf("DrawHex on exhausted deck = %q,true, want false", id)
	}
	if _, ok := DrawBoon(p, nil); ok {
		t.Fatal("DrawBoon with nil kingdom should be false")
	}

	// No registered IDs -> false.
	BoonDeckIDs, HexDeckIDs = nil, nil
	k2 := NewKingdom(2)
	if _, ok := DrawBoon(p, k2); ok {
		t.Fatal("DrawBoon with no registered boons should be false")
	}
	if _, ok := DrawHex(p, k2); ok {
		t.Fatal("DrawHex with no registered hexes should be false")
	}
}

// OverpayCap caps the overpayment; a negative value (-1, the NewPlayer
// default) keeps the legacy spend-everything behaviour, and 0 means
// overpay nothing.
func TestOverpayCap(t *testing.T) {
	_, o, k := newTestPlayers()
	card := MustCard("silver")
	orig := card.OverpayEffect
	got := -1
	card.OverpayEffect = func(_ *Player, _ *Player, _ *Kingdom, overpaid int) { got = overpaid }
	t.Cleanup(func() { card.OverpayEffect = orig })

	prio := &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}

	capped := hookPlayer("capped", prio)
	capped.Coins = 10
	capped.Buys = 1
	capped.OverpayCap = 3
	capped.PurchasePhase(o, k)
	if got != 3 {
		t.Fatalf("capped overpaid=%d, want 3", got)
	}
	if capped.Coins != 4 {
		t.Fatalf("capped Coins=%d, want 4 (10 - 3 cost - 3 overpay)", capped.Coins)
	}

	got = -1
	uncapped := hookPlayer("uncapped", prio)
	uncapped.Coins = 10
	uncapped.Buys = 1
	uncapped.OverpayCap = -1
	uncapped.PurchasePhase(o, k)
	if got != 7 {
		t.Fatalf("uncapped overpaid=%d, want 7 (all leftover)", got)
	}
	if uncapped.Coins != 0 {
		t.Fatalf("uncapped Coins=%d, want 0", uncapped.Coins)
	}

	// Cap 0: OverpayEffect is still called, with 0, and no coins are
	// spent on overpaying (the "never overpay" choice).
	got = -1
	never := hookPlayer("never", prio)
	never.Coins = 10
	never.Buys = 1
	never.OverpayCap = 0
	never.PurchasePhase(o, k)
	if got != 0 {
		t.Fatalf("cap-0 overpaid=%d, want 0", got)
	}
	if never.Coins != 7 {
		t.Fatalf("cap-0 Coins=%d, want 7 (10 - 3 cost - 0 overpay)", never.Coins)
	}
}
