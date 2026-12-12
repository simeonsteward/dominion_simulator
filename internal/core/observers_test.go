package core

import (
	"math/rand"
	"testing"
)

// Tests for the Wave-3 mechanics (see docs/mechanics-hooks.md): cleanup
// live-remainder fix + reset timing, observer watch hooks, turn-start /
// end-of-buy / shuffle landscape steps, favor spending, pile counters,
// the set-aside zone, and extra/skip/no-buy turns. Hook fields on
// existing registered cards are swapped and restored via t.Cleanup,
// mirroring hooks_test.go; the zz_test_* landscape fixtures from
// landscapes_test.go are reused for project/prophecy steps.

func obsWithWatchGain(t *testing.T, cardID string, fn func(owner, other *Player, kingdom *Kingdom, gainedID string)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.WatchGainEffect
	c.WatchGainEffect = fn
	t.Cleanup(func() { c.WatchGainEffect = orig })
}

func obsWithWatchTrash(t *testing.T, cardID string, fn func(owner, other *Player, kingdom *Kingdom, trashedID string)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.WatchTrashEffect
	c.WatchTrashEffect = fn
	t.Cleanup(func() { c.WatchTrashEffect = orig })
}

func obsWithWatchBuy(t *testing.T, cardID string, fn func(owner, other *Player, kingdom *Kingdom, boughtID string)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.WatchBuyEffect
	c.WatchBuyEffect = fn
	t.Cleanup(func() { c.WatchBuyEffect = orig })
}

func obsWithTurnStart(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.TurnStartEffect
	c.TurnStartEffect = fn
	t.Cleanup(func() { c.TurnStartEffect = orig })
}

func obsWithEndOfBuy(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.EndOfBuyEffect
	c.EndOfBuyEffect = fn
	t.Cleanup(func() { c.EndOfBuyEffect = orig })
}

func obsWithFavor(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.FavorEffect
	c.FavorEffect = fn
	t.Cleanup(func() { c.FavorEffect = orig })
}

func obsWithOnShuffle(t *testing.T, cardID string, fn func(owner, opponent *Player, kingdom *Kingdom)) {
	t.Helper()
	c := MustCard(cardID)
	orig := c.OnShuffleEffect
	c.OnShuffleEffect = fn
	t.Cleanup(func() { c.OnShuffleEffect = orig })
}

func obsDeckOf(id string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = id
	}
	return out
}

// Cleanup honours CleanupEffect removal: a copy its CleanupEffect moves
// out of CardsInPlay (onto the deck, or to the trash) must NOT also land
// in the discard pile. This is the Scheme/Island/Mining Village fix.
func TestWave3CleanupHonoursCleanupEffectRemoval(t *testing.T) {
	// Topdeck-to-deck case (copy put at the bottom of a deep deck so the
	// cleanup Draw(5) does not reach it).
	withCleanupHook(t, "copper", func(owner *Player, _ *Player, _ *Kingdom) {
		for i := len(owner.CardsInPlay) - 1; i >= 0; i-- {
			if owner.CardsInPlay[i] == "copper" {
				owner.CardsInPlay = append(owner.CardsInPlay[:i], owner.CardsInPlay[i+1:]...)
				owner.Deck = append(owner.Deck, "copper")
				break
			}
		}
	})
	p, _, _ := newTestPlayers()
	p.CardsInPlay = []string{"copper"}
	p.Cards["copper"] = 1
	p.Deck = obsDeckOf("silver", 10)
	p.BoughtThisTurn = []string{"silver"}
	p.GainedThisTurn = []string{"copper"}
	p.Cleanup()
	if countID(p.Discard, "copper") != 0 {
		t.Fatalf("discard copper=%d, want 0 (CleanupEffect removed it from play)", countID(p.Discard, "copper"))
	}
	if countID(p.Deck, "copper") != 1 {
		t.Fatalf("deck copper=%d, want 1 (moved by CleanupEffect)", countID(p.Deck, "copper"))
	}
	if len(p.CardsInPlay) != 0 || p.Cards["copper"] != 1 {
		t.Fatalf("post-cleanup state: inPlay=%v Cards[copper]=%d, want []/1", p.CardsInPlay, p.Cards["copper"])
	}
	if len(p.GainedThisTurn) != 0 || len(p.BoughtThisTurn) != 0 {
		t.Fatal("tracking must be reset by Cleanup (after CleanupEffects)")
	}

	// Trash-self case (Mining Village pattern): copy trashed by its own
	// CleanupEffect goes to the trash, not the discard. (The copper hook
	// above is restored only at test cleanup, but this part plays only a
	// silver, so it never fires.)
	p2, _, _ := newTestPlayers()
	withCleanupHook(t, "silver", func(owner *Player, _ *Player, kingdom *Kingdom) {
		for i := len(owner.CardsInPlay) - 1; i >= 0; i-- {
			if owner.CardsInPlay[i] == "silver" {
				owner.CardsInPlay = append(owner.CardsInPlay[:i], owner.CardsInPlay[i+1:]...)
				break
			}
		}
		owner.Cards["silver"]--
		if kingdom != nil {
			kingdom.AddTrash("silver", 1)
		}
	})
	// Drive it through the internal cleanup with a real kingdom so the
	// trash bookkeeping above has somewhere to go.
	p2.CardsInPlay = []string{"silver"}
	p2.Cards["silver"] = 1
	p2.Deck = obsDeckOf("copper", 10)
	kk := NewKingdom(2)
	p2.cleanup(nil, kk)
	if countID(p2.Discard, "silver") != 0 {
		t.Fatalf("discard silver=%d, want 0 (trashed by CleanupEffect)", countID(p2.Discard, "silver"))
	}
	if kk.Trash["silver"] != 1 || p2.Cards["silver"] != 0 {
		t.Fatalf("trash path wrong: Trash=%d Cards[silver]=%d, want 1/0", kk.Trash["silver"], p2.Cards["silver"])
	}
}

// Reset timing: inside a real Turn, CleanupEffects still see this turn's
// BoughtThisTurn/GainedThisTurn; afterwards they are cleared.
func TestWave3BoughtVisibleInCleanupEffect(t *testing.T) {
	_, o, k := newTestPlayers()
	prio := &PlayerPriorities{
		Name:                 "p",
		BuyPriority:          []CardCondition{{CardID: "silver", Condition: always()}},
		TreasurePlayPriority: []CardCondition{{CardID: "copper", Condition: always()}},
	}
	p := hookPlayer("p", prio)
	calls := 0
	sawSilver := 0
	withCleanupHook(t, "copper", func(owner *Player, _ *Player, _ *Kingdom) {
		calls++
		for _, id := range owner.BoughtThisTurn {
			if id == "silver" {
				sawSilver++
			}
		}
	})
	p.Hand["copper"] = 3
	p.Cards["copper"] = 3
	p.Buys = 1
	p.Deck = obsDeckOf("copper", 5)
	p.Turn(o, k)
	if calls != 3 {
		t.Fatalf("CleanupEffect calls=%d, want 3 (three played coppers)", calls)
	}
	if sawSilver != 3 {
		t.Fatalf("CleanupEffect saw silver in BoughtThisTurn %d/3 times, want 3/3 (reset must come after)", sawSilver)
	}
	if len(p.BoughtThisTurn) != 0 || len(p.GainedThisTurn) != 0 {
		t.Fatalf("post-turn tracking Bought=%v Gained=%v, want both empty", p.BoughtThisTurn, p.GainedThisTurn)
	}
}

// Fresh-player interplay: Initialize gains then Cleans up, leaving empty
// tracking (and a drawn hand).
func TestWave3InitializeTrackingCleared(t *testing.T) {
	k := NewKingdom(2)
	p := NewPlayer("fresh", testPriorities(), rand.New(rand.NewSource(1)))
	if err := p.Initialize(k); err != nil {
		t.Fatal(err)
	}
	if len(p.GainedThisTurn) != 0 || len(p.BoughtThisTurn) != 0 {
		t.Fatalf("fresh player tracking Gained=%v Bought=%v, want empty", p.GainedThisTurn, p.BoughtThisTurn)
	}
	if totalInHand(p) != 5 {
		t.Fatalf("fresh player hand size=%d, want 5", totalInHand(p))
	}
}

// WatchGain fires for an in-play watcher, after the gained card's own
// OnGainEffect; standalone gains pass other == owner for self-watches.
func TestWave3WatchGainInPlayWatcher(t *testing.T) {
	p, _, k := newTestPlayers()
	var order []string
	var gotOwner, gotOther *Player
	var gotID string
	obsWithWatchGain(t, "smithy", func(owner, other *Player, _ *Kingdom, gainedID string) {
		order = append(order, "watch")
		gotOwner, gotOther, gotID = owner, other, gainedID
	})
	withOnGainHook(t, "copper", func(_ *Player, _ *Player, _ *Kingdom) {
		order = append(order, "ongain")
	})
	p.CardsInPlay = []string{"smithy"}
	if !p.Gain(k, "copper", 1) {
		t.Fatal("Gain failed")
	}
	if len(order) != 2 || order[0] != "ongain" || order[1] != "watch" {
		t.Fatalf("order=%v, want [ongain watch] (watch fires after OnGain)", order)
	}
	if gotOwner != p || gotOther != p || gotID != "copper" {
		t.Fatalf("watch owner=%p other=%p id=%q, want self copper", gotOwner, gotOther, gotID)
	}
}

// WatchGain fires for the OPPONENT's hand watcher during a buy
// (Fool's Gold pattern): actor gains, opponent's in-hand watcher fires
// with owner=opponent, other=actor.
func TestWave3WatchGainOpponentHandWatcher(t *testing.T) {
	p, o, k := newTestPlayers()
	calls := 0
	var gotOwner, gotOther *Player
	var gotID string
	obsWithWatchGain(t, "smithy", func(owner, other *Player, _ *Kingdom, gainedID string) {
		calls++
		gotOwner, gotOther, gotID = owner, other, gainedID
	})
	o.Hand["smithy"] = 1
	o.Cards["smithy"] = 1
	p.Priorities = &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}
	p.Coins = 3
	p.Buys = 1
	p.PurchasePhase(o, k)
	if calls != 1 || gotOwner != o || gotOther != p || gotID != "silver" {
		t.Fatalf("calls=%d ownerIsOpp=%v otherIsActor=%v id=%q, want 1/true/true/silver",
			calls, gotOwner == o, gotOther == p, gotID)
	}
}

// WatchBuy fires for an opponent's DurationMat watcher (Swamp Hag
// pattern) after OnBuyEffect.
func TestWave3WatchBuyOpponentDurationMatWatcher(t *testing.T) {
	p, o, k := newTestPlayers()
	calls := 0
	var gotOwner, gotOther *Player
	var gotID string
	obsWithWatchBuy(t, "village", func(owner, other *Player, _ *Kingdom, boughtID string) {
		calls++
		gotOwner, gotOther, gotID = owner, other, boughtID
	})
	o.DurationMat = []string{"village"}
	p.Priorities = &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}
	p.Coins = 3
	p.Buys = 1
	p.PurchasePhase(o, k)
	if calls != 1 || gotOwner != o || gotOther != p || gotID != "silver" {
		t.Fatalf("calls=%d ownerIsOpp=%v otherIsActor=%v id=%q, want 1/true/true/silver",
			calls, gotOwner == o, gotOther == p, gotID)
	}
}

// WatchTrash fires once per unique watched ID per watcher per event even
// when the watcher holds it in several zones / many copies; it also
// fires for the opponent's watcher when the trash path knows both.
func TestWave3WatchTrashAndDedup(t *testing.T) {
	p, o, k := newTestPlayers()
	var owners []*Player
	obsWithWatchTrash(t, "smithy", func(owner, other *Player, _ *Kingdom, trashedID string) {
		owners = append(owners, owner)
		if trashedID != "copper" {
			t.Fatalf("trashedID=%q, want copper", trashedID)
		}
		if other != p {
			t.Fatalf("other=%p, want actor p", other)
		}
	})
	p.CardsInPlay = []string{"smithy", "smithy"}
	p.DurationMat = []string{"smithy"}
	p.Hand["smithy"] = 1
	p.Hand["copper"] = 1
	p.Cards["smithy"] = 3
	p.Cards["copper"] = 1
	if !p.TrashCardFromHand(k, "copper", 1) {
		t.Fatal("trash failed")
	}
	// Standalone trash: only p is scanned; smithy sits in 3 zones with
	// 4 copies in total but fires exactly once.
	if len(owners) != 1 || owners[0] != p {
		t.Fatalf("owners=%v, want [p] exactly once (dedup per ID per watcher)", owners)
	}

	// With both players known, the opponent's smithy fires too.
	owners = nil
	o.CardsInPlay = []string{"smithy"}
	o.Cards["smithy"] = 1
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1
	p.TrashUpToNCardsInHand(o, k, 1)
	if len(owners) != 2 {
		t.Fatalf("owners=%v, want 2 firings (actor + opponent watchers)", owners)
	}
	seenP, seenO := false, false
	for _, owner := range owners {
		seenP = seenP || owner == p
		seenO = seenO || owner == o
	}
	if !seenP || !seenO {
		t.Fatal("both actor and opponent watchers should fire")
	}
}

// hookDepth: a gain made inside a WatchGain hook still lands, but its
// nested watch (and OnGain) firings are suppressed.
func TestWave3WatchHookDepthSuppressesNested(t *testing.T) {
	p, _, k := newTestPlayers()
	calls := 0
	obsWithWatchGain(t, "smithy", func(owner *Player, _ *Player, kingdom *Kingdom, _ string) {
		calls++
		_ = owner.Gain(kingdom, "copper", 1)
	})
	p.CardsInPlay = []string{"smithy"}
	if !p.Gain(k, "copper", 1) {
		t.Fatal("outer gain failed")
	}
	if calls != 1 {
		t.Fatalf("watch calls=%d, want 1 (nested watch suppressed)", calls)
	}
	if p.Cards["copper"] != 2 {
		t.Fatalf("Cards[copper]=%d, want 2 (nested gain still lands)", p.Cards["copper"])
	}
	if k.hookDepth != 0 {
		t.Fatalf("hookDepth=%d after dispatch, want 0", k.hookDepth)
	}
}

// TurnStartEffect: owned projects fire after DurationEffects; activated
// prophecies fire for the turn player (and only once activated).
func TestWave3TurnStartProjectAndProphecy(t *testing.T) {
	if !IsCard("zz_test_project") || !IsCard("zz_test_prophecy") {
		t.Skip("zz_test_* landscape fixtures unavailable")
	}
	// Project part, with Duration ordering.
	_, o, k := newTestPlayers()
	var order []string
	projCalls := 0
	var projOwner *Player
	obsWithTurnStart(t, "zz_test_project", func(owner, _ *Player, _ *Kingdom) {
		order = append(order, "project")
		projCalls++
		projOwner = owner
	})
	withDurationHook(t, "copper", func(_ *Player, _ *Player, _ *Kingdom) {
		order = append(order, "duration")
	})
	p := hookPlayer("p", testPriorities())
	p.Projects = []string{"zz_test_project"}
	p.DurationMat = []string{"copper"}
	p.CardsInPlay = []string{"copper"}
	p.Cards["copper"] = 1
	p.Deck = obsDeckOf("copper", 10)
	p.Turn(o, k)
	if projCalls != 1 || projOwner != p {
		t.Fatalf("project TurnStart calls=%d ownerIsP=%v, want 1/true", projCalls, projOwner == p)
	}
	if len(order) != 2 || order[0] != "duration" || order[1] != "project" {
		t.Fatalf("order=%v, want [duration project]", order)
	}

	// Prophecy part: not-activated does not fire; activated fires with
	// the turn player as owner.
	propCalls := 0
	var propOwner *Player
	obsWithTurnStart(t, "zz_test_prophecy", func(owner, _ *Player, _ *Kingdom) {
		propCalls++
		propOwner = owner
	})
	_, o2, k2 := newTestPlayers()
	k2.AddLandscape("zz_test_prophecy")
	p2 := hookPlayer("p2", testPriorities())
	p2.Deck = obsDeckOf("copper", 10)
	p2.Turn(o2, k2)
	if propCalls != 0 {
		t.Fatalf("unactivated prophecy TurnStart calls=%d, want 0", propCalls)
	}
	k2.ActivatedProphecies = append(k2.ActivatedProphecies, "zz_test_prophecy")
	p3 := hookPlayer("p3", testPriorities())
	p3.Deck = obsDeckOf("copper", 10)
	p3.Turn(o2, k2)
	if propCalls != 1 || propOwner != p3 {
		t.Fatalf("activated prophecy calls=%d ownerIsTurnPlayer=%v, want 1/true", propCalls, propOwner == p3)
	}
}

// EndOfBuy: owned projects' EndOfBuyEffect fires at PurchasePhase end,
// followed by CallReserve("end_of_buy") for TavernMat reserve cards.
func TestWave3EndOfBuyProjectAndReserve(t *testing.T) {
	if !IsCard("zz_test_project") {
		t.Skip("zz_test_project fixture unavailable")
	}
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{Name: "p"}
	p.Projects = []string{"zz_test_project"}
	calls := 0
	var gotOwner *Player
	obsWithEndOfBuy(t, "zz_test_project", func(owner, _ *Player, _ *Kingdom) {
		calls++
		gotOwner = owner
	})
	var triggers []string
	hasGuide := IsCard("guide")
	if hasGuide {
		p.TavernMat = []string{"guide"}
		withReserveHook(t, "guide", func(_ *Player, _ *Player, _ *Kingdom, trigger string) {
			triggers = append(triggers, trigger)
		})
	}
	p.PurchasePhase(o, k)
	if calls != 1 || gotOwner != p {
		t.Fatalf("EndOfBuy calls=%d ownerIsP=%v, want 1/true", calls, gotOwner == p)
	}
	if hasGuide && (len(triggers) != 1 || triggers[0] != "end_of_buy") {
		t.Fatalf("reserve triggers=%v, want [end_of_buy]", triggers)
	}
	// Exactly once per PurchasePhase call.
	p.PurchasePhase(o, k)
	if calls != 2 {
		t.Fatalf("EndOfBuy calls after 2 phases=%d, want 2", calls)
	}
}

// OnShuffleEffect: owned projects fire after shuffle+partition, with
// opponent nil and kingdom = lastKingdom (nil outside Turn play).
func TestWave3OnShuffleProject(t *testing.T) {
	if !IsCard("zz_test_project") {
		t.Skip("zz_test_project fixture unavailable")
	}
	p, _, k := newTestPlayers()
	calls := 0
	var gotKingdom *Kingdom
	var gotOpponent *Player
	gotOpponentSet := false
	obsWithOnShuffle(t, "zz_test_project", func(_ *Player, opponent *Player, kingdom *Kingdom) {
		calls++
		gotKingdom = kingdom
		gotOpponent = opponent
		gotOpponentSet = true
	})
	p.Projects = []string{"zz_test_project"}
	p.lastKingdom = k
	p.Deck = []string{"copper"}
	p.Discard = []string{"silver", "estate"}
	p.shuffle()
	if calls != 1 || gotKingdom != k || !gotOpponentSet || gotOpponent != nil {
		t.Fatalf("OnShuffle calls=%d kingdomIsLast=%v oppNil=%v, want 1/true/true", calls, gotKingdom == k, gotOpponentSet && gotOpponent == nil)
	}
	if len(p.Deck) != 3 || len(p.Discard) != 0 {
		t.Fatalf("post-shuffle deck=%v discard=%v, want merged", p.Deck, p.Discard)
	}
	// No Turn association: kingdom is nil.
	p2, _, _ := newTestPlayers()
	p2.Projects = []string{"zz_test_project"}
	p2.lastKingdom = nil
	p2.Deck = []string{"copper"}
	p2.shuffle()
	if gotKingdom != nil {
		t.Fatalf("OnShuffle kingdom=%v without lastKingdom, want nil", gotKingdom)
	}
}

// FavorEffect: with SpendFavors, PurchasePhase spends exactly 1 favor
// per ally landscape (once per phase) and calls it; without the flag,
// or with no favors, nothing is spent.
func TestWave3FavorSpending(t *testing.T) {
	if !IsCard("architects_guild") {
		t.Fatal("architects_guild ally landscape not registered")
	}
	p, o, k := newTestPlayers()
	k.AddLandscape("architects_guild")
	calls := 0
	var gotOwner, gotOpponent *Player
	obsWithFavor(t, "architects_guild", func(owner, opponent *Player, _ *Kingdom) {
		calls++
		gotOwner, gotOpponent = owner, opponent
	})
	p.Priorities = &PlayerPriorities{Name: "p", SpendFavors: true}
	p.Favors = 2
	p.PurchasePhase(o, k)
	if calls != 1 || p.Favors != 1 || gotOwner != p || gotOpponent != o {
		t.Fatalf("calls=%d Favors=%d ownerIsP=%v oppIsO=%v, want 1/1/true/true", calls, p.Favors, gotOwner == p, gotOpponent == o)
	}
	// Flag off: no spend.
	p.Priorities.SpendFavors = false
	p.PurchasePhase(o, k)
	if calls != 1 || p.Favors != 1 {
		t.Fatalf("flag-off calls=%d Favors=%d, want 1/1", calls, p.Favors)
	}
	// No favors left: no call even with the flag on.
	p.Priorities.SpendFavors = true
	p.Favors = 0
	p.PurchasePhase(o, k)
	if calls != 1 || p.Favors != 0 {
		t.Fatalf("no-favors calls=%d Favors=%d, want 1/0", calls, p.Favors)
	}
}

// Pile counters: add/read roundtrip, missing piles and nil kingdom.
func TestWave3PileCounters(t *testing.T) {
	_, _, k := newTestPlayers()
	if got := k.PileCounter("silver"); got != 0 {
		t.Fatalf("initial PileCounter=%d, want 0", got)
	}
	if !k.AddPileCounter("silver", 3) {
		t.Fatal("AddPileCounter on existing pile should be true")
	}
	if got := k.PileCounter("silver"); got != 3 {
		t.Fatalf("PileCounter=%d, want 3", got)
	}
	if !k.AddPileCounter("silver", -1) || k.PileCounter("silver") != 2 {
		t.Fatalf("after -1 PileCounter=%d, want 2", k.PileCounter("silver"))
	}
	if k.PileCounter("silver") != 2 || k.Supply["silver"].Count != 40 {
		t.Fatalf("counter must not touch Count: counter=%d count=%d, want 2/40", k.PileCounter("silver"), k.Supply["silver"].Count)
	}
	if k.AddPileCounter("zz_no_such_pile", 1) || k.PileCounter("zz_no_such_pile") != 0 {
		t.Fatal("missing pile: Add should be false and read 0")
	}
	// Landscapes have no piles.
	if IsCard("zz_test_project") && k.AddPileCounter("zz_test_project", 1) {
		t.Fatal("landscape must not accept a pile counter")
	}
	var nilKingdom *Kingdom
	if nilKingdom.AddPileCounter("silver", 1) || nilKingdom.PileCounter("silver") != 0 {
		t.Fatal("nil kingdom: Add should be false and read 0")
	}
}

// SetAside roundtrip: Hand -> SetAside -> Hand, Cards unchanged.
func TestWave3SetAsideRoundtrip(t *testing.T) {
	p := hookPlayer("p", testPriorities())
	p.Hand["copper"] = 2
	p.Hand["estate"] = 1
	p.Cards["copper"] = 2
	p.Cards["estate"] = 1
	if !p.SetAsideFromHand("copper") {
		t.Fatal("SetAsideFromHand(copper) failed")
	}
	if p.Hand["copper"] != 1 || len(p.SetAside) != 1 || p.SetAside[0] != "copper" || p.Cards["copper"] != 2 {
		t.Fatalf("after set-aside Hand=%v SetAside=%v Cards[copper]=%d, want hand copper 1, [copper], 2", p.Hand, p.SetAside, p.Cards["copper"])
	}
	if p.SetAsideFromHand("gold") {
		t.Fatal("SetAsideFromHand(gold) should be false (not in hand)")
	}
	if !p.TakeFromSetAside("copper") {
		t.Fatal("TakeFromSetAside(copper) failed")
	}
	if p.Hand["copper"] != 2 || len(p.SetAside) != 0 || p.Cards["copper"] != 2 {
		t.Fatalf("after take Hand=%v SetAside=%v Cards[copper]=%d, want 2/[]/2", p.Hand, p.SetAside, p.Cards["copper"])
	}
	if p.TakeFromSetAside("copper") {
		t.Fatal("second TakeFromSetAside should be false")
	}
}

// NoBuy: PurchasePhase still pays debt/converts coffers but buys
// nothing; PendingNoBuy is consumed by consumeExtraTurn (RunGame's
// extra-turn step) into NoBuyThisTurn for the extra turn, and cleanup
// clears NoBuyThisTurn at that turn's end.
func TestWave3NoBuyAndPendingContract(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{Name: "p", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}
	p.Coins = 3
	p.Debt = 2
	p.Coffers = 2
	p.Buys = 1
	p.NoBuyThisTurn = true
	p.PurchasePhase(o, k)
	if p.Cards["silver"] != 0 {
		t.Fatal("NoBuyThisTurn must block the silver buy")
	}
	// Debt paid (3-2=1), coffers converted (+2 => 3), nothing bought.
	if p.Coins != 3 || p.Debt != 0 || p.Coffers != 0 || p.Buys != 1 {
		t.Fatalf("Coins=%d Debt=%d Coffers=%d Buys=%d, want 3/0/0/1", p.Coins, p.Debt, p.Coffers, p.Buys)
	}

	// PendingNoBuy contract (Mission pattern): granter sets both fields
	// during the current turn; RunGame consumes them when the extra
	// turn starts; cleanup of the extra turn clears NoBuyThisTurn.
	p2 := hookPlayer("p2", &PlayerPriorities{Name: "p2", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}})
	p2.PendingNoBuy = true
	p2.ExtraTurns = 1
	p2.Cleanup() // end of the granting turn: must NOT eat PendingNoBuy
	if !p2.PendingNoBuy || p2.ExtraTurns != 1 || p2.NoBuyThisTurn {
		t.Fatalf("after granting-turn cleanup Pending=%v Extra=%d NoBuy=%v, want true/1/false",
			p2.PendingNoBuy, p2.ExtraTurns, p2.NoBuyThisTurn)
	}
	if !consumeExtraTurn(p2) {
		t.Fatal("consumeExtraTurn should take the queued extra turn")
	}
	if p2.ExtraTurns != 0 || !p2.NoBuyThisTurn || p2.PendingNoBuy {
		t.Fatalf("after consume Extra=%d NoBuy=%v Pending=%v, want 0/true/false", p2.ExtraTurns, p2.NoBuyThisTurn, p2.PendingNoBuy)
	}
	if consumeExtraTurn(p2) {
		t.Fatal("second consumeExtraTurn should be false (none queued)")
	}
	p2.Coins = 10
	p2.Buys = 1
	p2.PurchasePhase(o, k)
	if p2.Cards["silver"] != 0 {
		t.Fatal("extra turn with NoBuyThisTurn must not buy")
	}
	p2.Deck = obsDeckOf("copper", 5)
	p2.Cleanup() // end of the extra turn clears the flag
	if p2.NoBuyThisTurn {
		t.Fatal("cleanup must clear NoBuyThisTurn at turn end")
	}
}

// RunGame smoke: the turn-queue rework still completes a full game
// (extra/skip fields untouched here; the deterministic game test in
// game_test.go covers repeatability).
func TestWave3RunGameSmoke(t *testing.T) {
	action := []CardCondition{{CardID: "smithy", Condition: always()}}
	treasure := []CardCondition{{CardID: "gold", Condition: always()}, {CardID: "silver", Condition: always()}, {CardID: "copper", Condition: always()}}
	trash := []CardCondition{{CardID: "estate", Condition: always()}, {CardID: "copper", Condition: always()}}
	p1 := &PlayerPriorities{Name: "p1", BuyPriority: []CardCondition{{CardID: "gold", Condition: always()}, {CardID: "province", Condition: always()}}, ActionPlayPriority: action, TreasurePlayPriority: treasure, TrashPriority: trash}
	p2 := &PlayerPriorities{Name: "p2", BuyPriority: []CardCondition{{CardID: "province", Condition: always()}, {CardID: "silver", Condition: always()}}, ActionPlayPriority: action, TreasurePlayPriority: treasure, TrashPriority: trash}
	result, err := RunGame(7, true, p1, p2)
	if err != nil {
		t.Fatal(err)
	}
	if result != GameResultWin && result != GameResultTie && result != GameResultLoss {
		t.Fatalf("unexpected RunGame result %d", result)
	}
}
