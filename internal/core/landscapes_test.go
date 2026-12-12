package core

import (
	"slices"
	"testing"
)

// Tests for the landscapes engine (see landscapes.go, PurchasePhase in
// player.go, and supply.go). Fixture landscape cards are registered
// here with unique zz_test_* IDs; their Event/Project/Landmark/Way/
// Prophecy types mean the auto-supply loop skips them, so they never
// get supply piles (asserted in TestLandscapeNoSupplyPiles). Shared
// effect counters are reset at the start of each test that reads them.

var (
	zzTestEventCalls    int
	zzTestEventTwoCalls int
	zzTestProjectCalls  int
	zzTestProphecyCalls int
	zzTestWayCalls      int
	zzTestWayActionID   string
	zzTestWayOwner      *Player
	zzTestWayOpponent   *Player
	zzTestWayKingdom    *Kingdom
)

func init() {
	RegisterCard(&Card{
		ID:    "zz_test_event",
		Name:  "ZZ Test Event",
		Cost:  2,
		Types: cardTypes(CardTypeEvent),
		EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
			zzTestEventCalls++
		},
	})
	RegisterCard(&Card{
		ID:    "zz_test_event_two",
		Name:  "ZZ Test Event Two",
		Cost:  1,
		Types: cardTypes(CardTypeEvent),
		EventEffect: func(owner, opponent *Player, kingdom *Kingdom) {
			zzTestEventTwoCalls++
		},
	})
	RegisterCard(&Card{
		ID:    "zz_test_project",
		Name:  "ZZ Test Project",
		Cost:  3,
		Types: cardTypes(CardTypeProject),
		ProjectEffect: func(owner, opponent *Player, kingdom *Kingdom) {
			zzTestProjectCalls++
		},
	})
	RegisterCard(&Card{
		ID:    "zz_test_landmark",
		Name:  "ZZ Test Landmark",
		Cost:  0,
		Types: cardTypes(CardTypeLandmark),
		LandmarkScore: func(owner, opponent *Player, kingdom *Kingdom) int {
			return 3
		},
	})
	RegisterCard(&Card{
		ID:    "zz_test_landmark_two",
		Name:  "ZZ Test Landmark Two",
		Cost:  0,
		Types: cardTypes(CardTypeLandmark),
		LandmarkScore: func(owner, opponent *Player, kingdom *Kingdom) int {
			return 4
		},
	})
	RegisterCard(&Card{
		ID:      "zz_test_prophecy",
		Name:    "ZZ Test Prophecy",
		Cost:    0,
		Types:   cardTypes(CardTypeProphecy),
		SunCost: 2,
		ProphecyEffect: func(owner, opponent *Player, kingdom *Kingdom) {
			zzTestProphecyCalls++
		},
	})
	RegisterCard(&Card{
		ID:    "zz_test_way",
		Name:  "ZZ Test Way",
		Cost:  0,
		Types: cardTypes(CardTypeWay),
		WayEffect: func(owner, opponent *Player, kingdom *Kingdom, actionID string) {
			zzTestWayCalls++
			zzTestWayActionID = actionID
			zzTestWayOwner = owner
			zzTestWayOpponent = opponent
			zzTestWayKingdom = kingdom
		},
	})
}

func zzResetLandscapeCounters() {
	zzTestEventCalls = 0
	zzTestEventTwoCalls = 0
	zzTestProjectCalls = 0
	zzTestProphecyCalls = 0
	zzTestWayCalls = 0
	zzTestWayActionID = ""
	zzTestWayOwner = nil
	zzTestWayOpponent = nil
	zzTestWayKingdom = nil
}

func zzLandscapeAlways() CompiledCondition {
	return func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
}

var zzLandscapeFixtureIDs = []string{
	"zz_test_event",
	"zz_test_event_two",
	"zz_test_project",
	"zz_test_landmark",
	"zz_test_landmark_two",
	"zz_test_prophecy",
	"zz_test_way",
}

func TestLandscapeNoSupplyPiles(t *testing.T) {
	k := NewKingdom(2)
	for _, id := range zzLandscapeFixtureIDs {
		if !IsCard(id) {
			t.Fatalf("expected fixture card %q to be registered", id)
		}
		if _, present := k.Supply[id]; present {
			t.Fatalf("landscape %q must not get a supply pile", id)
		}
	}
	if k.ActivatedProphecies == nil || len(k.ActivatedProphecies) != 0 {
		t.Fatalf("ActivatedProphecies = %v, want empty non-nil", k.ActivatedProphecies)
	}
	if k.Landscapes == nil || len(k.Landscapes) != 0 {
		t.Fatalf("Landscapes = %v, want empty non-nil", k.Landscapes)
	}
}

func TestAddLandscapeDedup(t *testing.T) {
	_, _, k := newTestPlayers()
	k.AddLandscape("zz_test_event")
	k.AddLandscape("zz_test_project")
	k.AddLandscape("zz_test_event")   // duplicate: ignored
	k.AddLandscape("zz_no_such_card") // unknown: ignored

	want := []string{"zz_test_event", "zz_test_project"}
	if !slices.Equal(k.Landscapes, want) {
		t.Fatalf("Landscapes = %v, want %v", k.Landscapes, want)
	}
	if !k.IsLandscape("zz_test_event") || !k.IsLandscape("zz_test_project") {
		t.Fatal("IsLandscape should find added landscapes")
	}
	if k.IsLandscape("zz_test_landmark") || k.IsLandscape("zz_no_such_card") {
		t.Fatal("IsLandscape should be false for non-landscapes")
	}

	// Nil kingdom is safe.
	var nilKingdom *Kingdom
	nilKingdom.AddLandscape("zz_test_event")
	if nilKingdom.IsLandscape("zz_test_event") {
		t.Fatal("nil kingdom must have no landscapes")
	}
}

func TestPurchasePhaseBuysEvent(t *testing.T) {
	zzResetLandscapeCounters()
	p, o, k := newTestPlayers()
	k.AddLandscape("zz_test_event")
	// Isolate landscape buys from the base card-buy priorities.
	p.Priorities.BuyPriority = nil
	p.Priorities.EventBuyPriority = []CardCondition{{CardID: "zz_test_event", Condition: zzLandscapeAlways()}}
	p.Coins = 5
	p.Buys = 2
	p.CostReduction = 2 // must NOT reduce the raw event cost (2)

	p.PurchasePhase(o, k)

	if zzTestEventCalls != 1 {
		t.Fatalf("EventEffect calls = %d, want 1", zzTestEventCalls)
	}
	if p.Coins != 3 {
		t.Fatalf("Coins = %d, want 3 (5 - raw cost 2, CostReduction ignored)", p.Coins)
	}
	// Second buy of the same event in the same phase is blocked, so the
	// extra Buy is unspent.
	if p.Buys != 1 {
		t.Fatalf("Buys = %d, want 1 (same event blocked a second time this phase)", p.Buys)
	}
	if slices.Contains(p.GainedThisTurn, "zz_test_event") {
		t.Fatal("event must not be recorded in GainedThisTurn")
	}
	if slices.Contains(p.BoughtThisTurn, "zz_test_event") {
		t.Fatal("event must not be recorded in BoughtThisTurn")
	}
	if p.Cards["zz_test_event"] != 0 {
		t.Fatal("event must not be gained into Cards")
	}

	// The per-phase bought set resets: next phase may buy it again.
	p.PurchasePhase(o, k)
	if zzTestEventCalls != 2 {
		t.Fatalf("EventEffect calls after second phase = %d, want 2", zzTestEventCalls)
	}
	if p.Coins != 1 || p.Buys != 0 {
		t.Fatalf("after second phase Coins=%d Buys=%d, want 1/0", p.Coins, p.Buys)
	}
}

func TestPurchasePhaseBuysMultipleEvents(t *testing.T) {
	zzResetLandscapeCounters()
	p, o, k := newTestPlayers()
	k.AddLandscape("zz_test_event")
	k.AddLandscape("zz_test_event_two")
	p.Priorities.BuyPriority = nil
	p.Priorities.EventBuyPriority = []CardCondition{
		{CardID: "zz_test_event", Condition: zzLandscapeAlways()},
		{CardID: "zz_test_event_two", Condition: zzLandscapeAlways()},
	}
	p.Coins = 5
	p.Buys = 2

	p.PurchasePhase(o, k)

	if zzTestEventCalls != 1 || zzTestEventTwoCalls != 1 {
		t.Fatalf("event calls = %d/%d, want 1/1", zzTestEventCalls, zzTestEventTwoCalls)
	}
	if p.Coins != 2 || p.Buys != 0 {
		t.Fatalf("Coins=%d Buys=%d, want 2/0 (5 - 2 - 1)", p.Coins, p.Buys)
	}
}

func TestPurchasePhaseBuysProjectOwnedOnce(t *testing.T) {
	zzResetLandscapeCounters()
	p, o, k := newTestPlayers()
	k.AddLandscape("zz_test_project")
	p.Priorities.BuyPriority = nil
	p.Priorities.ProjectBuyPriority = []CardCondition{{CardID: "zz_test_project", Condition: zzLandscapeAlways()}}
	p.Coins = 10
	p.Buys = 2

	if p.HasProject("zz_test_project") {
		t.Fatal("project must not be owned before buying")
	}

	p.PurchasePhase(o, k)

	if zzTestProjectCalls != 1 {
		t.Fatalf("ProjectEffect calls = %d, want 1", zzTestProjectCalls)
	}
	if !p.HasProject("zz_test_project") {
		t.Fatal("project must be owned after buying")
	}
	if !slices.Equal(p.Projects, []string{"zz_test_project"}) {
		t.Fatalf("Projects = %v, want [zz_test_project]", p.Projects)
	}
	if p.Coins != 7 || p.Buys != 1 {
		t.Fatalf("Coins=%d Buys=%d, want 7/1 (10 - cost 3, one buy spent; repeat blocked)", p.Coins, p.Buys)
	}
	if slices.Contains(p.GainedThisTurn, "zz_test_project") || slices.Contains(p.BoughtThisTurn, "zz_test_project") {
		t.Fatal("project must not be recorded in GainedThisTurn/BoughtThisTurn")
	}

	// Already owned: a later PurchasePhase must not buy it again.
	p.PurchasePhase(o, k)
	if zzTestProjectCalls != 1 {
		t.Fatalf("ProjectEffect calls after second phase = %d, want 1", zzTestProjectCalls)
	}
	if p.Coins != 7 || p.Buys != 1 || len(p.Projects) != 1 {
		t.Fatalf("repeat project buy changed state: Coins=%d Buys=%d Projects=%v", p.Coins, p.Buys, p.Projects)
	}
}

func TestPurchasePhaseLandscapeNotInGameNotBought(t *testing.T) {
	zzResetLandscapeCounters()
	p, o, k := newTestPlayers()
	// Deliberately do NOT AddLandscape either fixture.
	p.Priorities.BuyPriority = nil
	p.Priorities.EventBuyPriority = []CardCondition{{CardID: "zz_test_event", Condition: zzLandscapeAlways()}}
	p.Priorities.ProjectBuyPriority = []CardCondition{{CardID: "zz_test_project", Condition: zzLandscapeAlways()}}
	p.Coins = 10
	p.Buys = 2

	p.PurchasePhase(o, k)

	if zzTestEventCalls != 0 || zzTestProjectCalls != 0 {
		t.Fatalf("effects fired for landscapes not in game: event=%d project=%d", zzTestEventCalls, zzTestProjectCalls)
	}
	if p.Coins != 10 || p.Buys != 2 {
		t.Fatalf("Coins=%d Buys=%d, want 10/2 (nothing bought)", p.Coins, p.Buys)
	}
	if len(p.Projects) != 0 {
		t.Fatalf("Projects = %v, want empty", p.Projects)
	}
}

func TestPurchasePhaseDebtBlocksLandscapes(t *testing.T) {
	zzResetLandscapeCounters()
	p, o, k := newTestPlayers()
	k.AddLandscape("zz_test_event")
	p.Priorities.BuyPriority = nil
	p.Priorities.EventBuyPriority = []CardCondition{{CardID: "zz_test_event", Condition: zzLandscapeAlways()}}
	p.Coins = 3
	p.Debt = 10
	p.Buys = 1

	p.PurchasePhase(o, k)

	// 3 coins pay 3 debt, Debt (7) remains: the existing phase-start
	// early return blocks events/projects too.
	if zzTestEventCalls != 0 {
		t.Fatalf("EventEffect calls = %d, want 0 while in debt", zzTestEventCalls)
	}
	if p.Coins != 0 || p.Debt != 7 || p.Buys != 1 {
		t.Fatalf("Coins=%d Debt=%d Buys=%d, want 0/7/1", p.Coins, p.Debt, p.Buys)
	}
}

func TestLandmarkVPAndVPWithKingdom(t *testing.T) {
	p, o, k := newTestPlayers()
	k.AddLandscape("zz_test_landmark")     // 3 VP
	k.AddLandscape("zz_test_landmark_two") // 4 VP
	k.AddLandscape("zz_test_event")        // nil LandmarkScore: 0
	// Unknown IDs can only appear via direct slice manipulation; they
	// must be skipped, not panic.
	k.Landscapes = append(k.Landscapes, "zz_no_such_landscape")

	p.VPTokens = 5

	if got := p.LandmarkVP(o, k); got != 7 {
		t.Fatalf("LandmarkVP = %d, want 7", got)
	}
	if got := p.VP(); got != 5 {
		t.Fatalf("VP = %d, want 5", got)
	}
	if got := p.VPWithKingdom(o, k); got != 12 {
		t.Fatalf("VPWithKingdom = %d, want 12", got)
	}
	// No landscapes / nil kingdom: VPWithKingdom is identical to VP.
	_, _, emptyK := newTestPlayers()
	if got := p.VPWithKingdom(o, emptyK); got != 5 {
		t.Fatalf("VPWithKingdom (no landscapes) = %d, want 5", got)
	}
	if got := p.LandmarkVP(o, nil); got != 0 {
		t.Fatalf("LandmarkVP (nil kingdom) = %d, want 0", got)
	}
	if got := p.VPWithKingdom(o, nil); got != 5 {
		t.Fatalf("VPWithKingdom (nil kingdom) = %d, want 5", got)
	}
}

func TestAdvanceSunActivatesProphecyOnce(t *testing.T) {
	zzResetLandscapeCounters()
	p, o, k := newTestPlayers()
	k.AddLandscape("zz_test_prophecy") // SunCost 2
	k.AddLandscape("zz_test_event")    // non-prophecy: ignored by AdvanceSun

	p.AdvanceSun(o, k, 1)
	if p.SunTokens != 1 {
		t.Fatalf("SunTokens = %d, want 1", p.SunTokens)
	}
	if zzTestProphecyCalls != 0 {
		t.Fatalf("ProphecyEffect calls below threshold = %d, want 0", zzTestProphecyCalls)
	}
	if len(k.ActivatedProphecies) != 0 {
		t.Fatalf("ActivatedProphecies = %v, want empty below threshold", k.ActivatedProphecies)
	}

	p.AdvanceSun(o, k, 1) // reaches SunCost 2
	if p.SunTokens != 2 {
		t.Fatalf("SunTokens = %d, want 2", p.SunTokens)
	}
	if zzTestProphecyCalls != 1 {
		t.Fatalf("ProphecyEffect calls at threshold = %d, want 1", zzTestProphecyCalls)
	}
	if !slices.Equal(k.ActivatedProphecies, []string{"zz_test_prophecy"}) {
		t.Fatalf("ActivatedProphecies = %v, want [zz_test_prophecy]", k.ActivatedProphecies)
	}

	// Tokens are not spent/reset, and the prophecy never refires.
	p.AdvanceSun(o, k, 5)
	if p.SunTokens != 7 {
		t.Fatalf("SunTokens = %d, want 7 (not spent or reset)", p.SunTokens)
	}
	if zzTestProphecyCalls != 1 {
		t.Fatalf("ProphecyEffect calls after extra AdvanceSun = %d, want 1", zzTestProphecyCalls)
	}
	if len(k.ActivatedProphecies) != 1 {
		t.Fatalf("ActivatedProphecies = %v, want length 1", k.ActivatedProphecies)
	}

	// Nil kingdom just accumulates tokens.
	p2, _, _ := newTestPlayers()
	p2.AdvanceSun(nil, nil, 3)
	if p2.SunTokens != 3 {
		t.Fatalf("SunTokens with nil kingdom = %d, want 3", p2.SunTokens)
	}
}

func TestPlayViaWay(t *testing.T) {
	zzResetLandscapeCounters()
	p, o, k := newTestPlayers()
	k.AddLandscape("zz_test_way")

	if !PlayViaWay(p, o, k, "zz_test_way", "village") {
		t.Fatal("PlayViaWay should return true for a Way with WayEffect")
	}
	if zzTestWayCalls != 1 {
		t.Fatalf("WayEffect calls = %d, want 1", zzTestWayCalls)
	}
	if zzTestWayActionID != "village" {
		t.Fatalf("WayEffect actionID = %q, want %q", zzTestWayActionID, "village")
	}
	if zzTestWayOwner != p || zzTestWayOpponent != o || zzTestWayKingdom != k {
		t.Fatal("WayEffect received wrong owner/opponent/kingdom")
	}
	// PlayViaWay does not consume an Action itself.
	if p.Actions != 0 {
		t.Fatalf("Actions = %d, want 0 (caller manages Actions)", p.Actions)
	}

	// Registered card without WayEffect, and unknown ID: no call.
	if PlayViaWay(p, o, k, "zz_test_event", "village") {
		t.Fatal("PlayViaWay should return false when the card has no WayEffect")
	}
	if PlayViaWay(p, o, k, "zz_no_such_way", "village") {
		t.Fatal("PlayViaWay should return false for an unknown way ID")
	}
	if zzTestWayCalls != 1 {
		t.Fatalf("WayEffect calls = %d, want still 1", zzTestWayCalls)
	}
}

func TestLandscapeIDsOfType(t *testing.T) {
	_, _, k := newTestPlayers()
	k.AddLandscape("zz_test_event")
	k.AddLandscape("zz_test_project")
	k.AddLandscape("zz_test_landmark")
	k.AddLandscape("zz_test_prophecy")
	k.AddLandscape("zz_test_event_two")
	k.Landscapes = append(k.Landscapes, "zz_no_such_landscape")

	if got, want := k.LandscapeIDsOfType(CardTypeEvent), []string{"zz_test_event", "zz_test_event_two"}; !slices.Equal(got, want) {
		t.Fatalf("LandscapeIDsOfType(Event) = %v, want %v", got, want)
	}
	if got, want := k.LandscapeIDsOfType(CardTypeProject), []string{"zz_test_project"}; !slices.Equal(got, want) {
		t.Fatalf("LandscapeIDsOfType(Project) = %v, want %v", got, want)
	}
	if got := k.LandscapeIDsOfType(CardTypeWay); len(got) != 0 {
		t.Fatalf("LandscapeIDsOfType(Way) = %v, want empty", got)
	}

	var nilKingdom *Kingdom
	if got := nilKingdom.LandscapeIDsOfType(CardTypeEvent); len(got) != 0 {
		t.Fatalf("nil kingdom LandscapeIDsOfType = %v, want empty", got)
	}
}
