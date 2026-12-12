package core

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestColonyScoresTen(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Cards["colony"] = 1
	require.Equal(t, p.VP(), 10)
}

func TestMonumentAddsVPTokens(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("monument").PlayAction(p, o, k)
	require.Equal(t, p.VPTokens, 1)
	require.Equal(t, p.Coins, 2)
	require.Equal(t, p.VP(), 1)
}

func TestWatchtowerWatchGainTopdecksGainedCard(t *testing.T) {
	// Wave-3 watcher: WatchGainEffect (in Hand) replaces the old
	// self-OnGainEffect, which fired only when Watchtower itself was
	// gained. Heuristic: always topdeck (trash option not taken).
	if MustCard("watchtower").OnGainEffect != nil {
		t.Fatal("watchtower must not keep the self OnGainEffect")
	}
	if MustCard("watchtower").WatchGainEffect == nil {
		t.Fatal("watchtower must have a WatchGainEffect")
	}
	// Gain to discard with Watchtower in hand -> gained card on deck top.
	p, _, k := newTestPlayers()
	p.Hand["watchtower"] = 1
	p.Cards["watchtower"] = 1
	p.Deck = []string{"estate"}
	if !p.Gain(k, "copper", 1) {
		t.Fatal("expected to gain copper")
	}
	if len(p.Deck) == 0 || p.Deck[0] != "copper" {
		t.Fatalf("expected copper on top of deck after watch, deck=%v", p.Deck)
	}
	if countID(p.Discard, "copper") != 0 || p.Cards["copper"] != 1 {
		t.Fatalf("copper should have moved discard->deck, discard=%v cards=%v", p.Discard, p.Cards)
	}
	// Gained to hand already: left alone.
	p2, _, k2 := newTestPlayers()
	p2.Hand["watchtower"] = 1
	p2.Cards["watchtower"] = 1
	p2.Deck = []string{"estate"}
	if !p2.GainToHand(k2, "silver", 1) {
		t.Fatal("expected to gain silver to hand")
	}
	if p2.Hand["silver"] != 1 || countID(p2.Deck, "silver") != 0 || countID(p2.Discard, "silver") != 0 {
		t.Fatalf("silver gained to hand must stay there, hand=%v deck=%v discard=%v", p2.Hand, p2.Deck, p2.Discard)
	}
	// Gained to topdeck already: left alone.
	p3, _, k3 := newTestPlayers()
	p3.Hand["watchtower"] = 1
	p3.Cards["watchtower"] = 1
	if !p3.GainToTopDeck(k3, "gold", 1) {
		t.Fatal("expected to gain gold to topdeck")
	}
	if len(p3.Deck) == 0 || p3.Deck[0] != "gold" || countID(p3.Discard, "gold") != 0 {
		t.Fatalf("gold gained to topdeck must stay there, deck=%v discard=%v", p3.Deck, p3.Discard)
	}
	// Another player's gain must not trigger the watcher's Watchtower
	// (guard owner == other): a stale Silver in the watcher's discard
	// stays put and the watcher's deck is untouched.
	actor, watcher, k4 := newTestPlayers()
	watcher.Hand["watchtower"] = 1
	watcher.Cards["watchtower"] = 1
	watcher.Discard = []string{"silver"}
	watcher.Deck = []string{"copper"}
	actor.Priorities = &PlayerPriorities{Name: "actor", BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}}}
	actor.Coins = 3
	actor.Buys = 1
	actor.PurchasePhase(watcher, k4)
	if actor.Cards["silver"] != 1 || countID(actor.Discard, "silver") != 1 {
		t.Fatalf("actor should have gained silver to discard, cards=%v discard=%v", actor.Cards, actor.Discard)
	}
	if len(watcher.Deck) != 1 || watcher.Deck[0] != "copper" || countID(watcher.Discard, "silver") != 1 {
		t.Fatalf("watcher must be unaffected by opponent gain, deck=%v discard=%v", watcher.Deck, watcher.Discard)
	}
}

func TestWatchtowerChoicePolicyTrashMode(t *testing.T) {
	// Override: ModePriority "trash" trashes the just-gained copy
	// instead of topdecking it (the default mode, covered by
	// TestWatchtowerWatchGainTopdecksGainedCard).
	p, _, k := newTestPlayers()
	p.Priorities.ModePriority = []ModeChoice{
		{CardCondition: CardCondition{CardID: "watchtower", Condition: always()}, Mode: "trash"},
	}
	p.Hand["watchtower"] = 1
	p.Cards["watchtower"] = 1
	p.Deck = []string{"estate"}
	if !p.Gain(k, "copper", 1) {
		t.Fatal("expected to gain copper")
	}
	if countID(p.Discard, "copper") != 0 || len(p.Deck) != 1 || p.Deck[0] != "estate" {
		t.Fatalf("watchtower trash mode must not topdeck the copper, discard=%v deck=%v", p.Discard, p.Deck)
	}
	if p.Cards["copper"] != 0 || k.Trash["copper"] != 1 {
		t.Fatalf("watchtower trash mode must trash the copper (ownership drops), cards=%v trash=%v", p.Cards, k.Trash)
	}
}

func TestVaultChoicePolicyDefaultDiscardsDownToThree(t *testing.T) {
	// Default (no AmountPriority): after drawing 2 (5 Copper + 2
	// Silver = 7 cards), discard down to 3 for $1 each, as before.
	p, o, k := newTestPlayers()
	p.Hand["copper"] = 5
	p.Cards["copper"] = 5
	p.Deck = []string{"silver", "silver"}
	MustCard("vault").PlayAction(p, o, k)
	if p.Coins != 4 {
		t.Fatalf("default vault: expected $4 for 4 discards, got %d", p.Coins)
	}
	if totalInHand(p) != 3 || countID(p.Discard, "copper") != 4 {
		t.Fatalf("default vault must discard down to 3, hand=%v discard=%v", p.Hand, p.Discard)
	}
}

func TestVaultChoicePolicyAmountOverrideDiscardsExactlyOne(t *testing.T) {
	// Override: AmountPriority amount=1 discards exactly 1 card for
	// $1 even though the default would discard down to 3.
	p, o, k := newTestPlayers()
	p.Priorities.AmountPriority = []AmountChoice{
		{CardCondition: CardCondition{CardID: "vault", Condition: always()}, Amount: 1},
	}
	p.Hand["copper"] = 5
	p.Cards["copper"] = 5
	p.Deck = []string{"silver", "silver"}
	MustCard("vault").PlayAction(p, o, k)
	if p.Coins != 1 {
		t.Fatalf("vault amount override: expected $1 for 1 discard, got %d", p.Coins)
	}
	if totalInHand(p) != 6 || len(p.Discard) != 1 {
		t.Fatalf("vault amount override must discard exactly 1, hand=%v discard=%v", p.Hand, p.Discard)
	}
}

func TestCityEmptyPileBonuses(t *testing.T) {
	// emptyPileCount rewire pin: exactly two piles empty -> City draws
	// its base card plus the >=1 bonus card, and gains the buy+coin
	// bonuses for the >=1 and >=2 thresholds.
	p, o, k := newTestPlayers()
	k.Supply["silver"].Count = 0
	k.Supply["gold"].Count = 0
	p.Hand["city"] = 1
	p.Cards["city"] = 1
	p.Deck = []string{"copper", "copper", "copper"}
	MustCard("city").PlayAction(p, o, k)
	if p.Hand["copper"] != 2 || p.Actions != 2 || p.Buys != 1 || p.Coins != 1 {
		t.Fatalf("city with 2 empty piles: hand=%v actions=%d buys=%d coins=%d", p.Hand, p.Actions, p.Buys, p.Coins)
	}
}

func TestKingsCourtSkipsItselfWithTwoCopiesInHand(t *testing.T) {
	// Self-target guard: King's Court must target Smithy (played 3x),
	// never another King's Court copy.
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{
		Name:               "p",
		ActionPlayPriority: []CardCondition{{CardID: "kings_court", Condition: always()}, {CardID: "smithy", Condition: always()}},
	}
	p.Hand["kings_court"] = 2
	p.Hand["smithy"] = 1
	p.Cards["kings_court"] = 2
	p.Cards["smithy"] = 1
	p.Deck = obsDeckOf("copper", 12)
	p.Actions = 1
	if !p.PlayActionFromHand("kings_court", o, k) {
		t.Fatal("expected king's court to play")
	}
	if p.Hand["smithy"] != 0 || countID(p.CardsInPlay, "smithy") != 1 {
		t.Fatalf("smithy should be in play exactly once, hand=%v inPlay=%v", p.Hand, p.CardsInPlay)
	}
	if p.Hand["copper"] != 9 {
		t.Fatalf("smithy three times should draw 9 coppers, hand=%v", p.Hand)
	}
	if p.Hand["kings_court"] != 1 || countID(p.CardsInPlay, "kings_court") != 1 {
		t.Fatalf("spare king's court must stay in hand: hand=%v inPlay=%v", p.Hand, p.CardsInPlay)
	}
}

func TestBishopOpponentMayDeny(t *testing.T) {
	// Deny: opponent MayPriority "bishop" with a false condition
	// refuses their optional trash; only the owner's mandatory trash
	// happens (+$1, +1VP, +VP per $2 of the Copper = +0).
	p, o, k := newTestPlayers()
	o.Priorities.MayPriority = []CardCondition{{CardID: "bishop", Condition: neverCond()}}
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1
	o.Hand["copper"] = 2
	o.Cards["copper"] = 2
	MustCard("bishop").PlayAction(p, o, k)
	if p.Coins != 1 || p.VPTokens != 1 || p.Hand["copper"] != 0 || p.Cards["copper"] != 0 {
		t.Fatalf("owner bishop part wrong: coins=%d vp=%d hand=%v cards=%v", p.Coins, p.VPTokens, p.Hand, p.Cards)
	}
	if o.Hand["copper"] != 2 || o.Cards["copper"] != 2 || o.Coins != 0 || o.VPTokens != 0 || k.Trash["copper"] != 1 {
		t.Fatalf("denied bishop must leave opponent untouched: hand=%v cards=%v coins=%d vp=%d trash=%v", o.Hand, o.Cards, o.Coins, o.VPTokens, k.Trash)
	}
}

func TestBishopOpponentDefaultAllowsTrash(t *testing.T) {
	// Default (no MayPriority): opponent trashes their pick (Silver
	// only in hand, the fallback weakest pick) and gains per the
	// Phase 6B formula: +$1 per $1 of printed Cost (3) and +1 VP.
	p, o, k := newTestPlayers()
	p.Hand["copper"] = 1
	p.Cards["copper"] = 1
	o.Hand["silver"] = 1
	o.Cards["silver"] = 1
	MustCard("bishop").PlayAction(p, o, k)
	if o.Hand["silver"] != 0 || o.Cards["silver"] != 0 || k.Trash["silver"] != 1 {
		t.Fatalf("opponent silver must be trashed: hand=%v cards=%v trash=%v", o.Hand, o.Cards, k.Trash)
	}
	if o.Coins != 3 || o.VPTokens != 1 {
		t.Fatalf("opponent bishop reward must be $3/+1VP: coins=%d vp=%d", o.Coins, o.VPTokens)
	}
	// Bishop is NOT an Attack (printed types: Action only): a Moat in
	// the opponent's hand does NOT block the opponent part. Their
	// weakest pick (Moat $2 vs Silver $3 fallback) is trashed and they
	// gain +$2/+1VP per the formula.
	p2, o2, k2 := newTestPlayers()
	p2.Hand["copper"] = 1
	p2.Cards["copper"] = 1
	o2.Hand["moat"] = 1
	o2.Hand["silver"] = 1
	o2.Cards["moat"] = 1
	o2.Cards["silver"] = 1
	MustCard("bishop").PlayAction(p2, o2, k2)
	if o2.Hand["moat"] != 0 || o2.Cards["moat"] != 0 || k2.Trash["moat"] != 1 || o2.Hand["silver"] != 1 || o2.Coins != 2 || o2.VPTokens != 1 {
		t.Fatalf("bishop (not an attack) must affect moat-holding opponent: hand=%v cards=%v coins=%d vp=%d trash=%v", o2.Hand, o2.Cards, o2.Coins, o2.VPTokens, k2.Trash)
	}
}

func TestVaultOpponentMayDeny(t *testing.T) {
	// Deny: opponent MayPriority "vault" false -> the opponent
	// discards nothing and draws nothing, while the owner's own
	// default Vault (discard down to 3 for $4) is unchanged.
	p, o, k := newTestPlayers()
	o.Priorities.MayPriority = []CardCondition{{CardID: "vault", Condition: neverCond()}}
	p.Hand["copper"] = 5
	p.Cards["copper"] = 5
	p.Deck = []string{"silver", "silver"}
	o.Hand["copper"] = 3
	o.Cards["copper"] = 3
	o.Deck = []string{"estate"}
	MustCard("vault").PlayAction(p, o, k)
	if p.Coins != 4 {
		t.Fatalf("owner vault default changed: coins=%d hand=%v", p.Coins, p.Hand)
	}
	if totalInHand(o) != 3 || o.Hand["copper"] != 3 || len(o.Discard) != 0 || len(o.Deck) != 1 || o.Deck[0] != "estate" {
		t.Fatalf("denied vault must leave opponent untouched: hand=%v discard=%v deck=%v", o.Hand, o.Discard, o.Deck)
	}
	// Default counterpart: with no MayPriority the opponent discards
	// 2 Coppers and draws the Estate (not vacuous with the deny).
	p2, o2, k2 := newTestPlayers()
	p2.Hand["copper"] = 5
	p2.Cards["copper"] = 5
	p2.Deck = []string{"silver", "silver"}
	o2.Hand["copper"] = 3
	o2.Cards["copper"] = 3
	o2.Deck = []string{"estate"}
	MustCard("vault").PlayAction(p2, o2, k2)
	if totalInHand(o2) != 2 || o2.Hand["copper"] != 1 || o2.Hand["estate"] != 1 || countID(o2.Discard, "copper") != 2 {
		t.Fatalf("default vault opponent must discard 2 and draw 1: hand=%v discard=%v deck=%v", o2.Hand, o2.Discard, o2.Deck)
	}
}

func TestWorkersVillageBonuses(t *testing.T) {
	p, o, k := newTestPlayers()
	MustCard("workers_village").PlayAction(p, o, k)
	require.Equal(t, p.Actions, 2)
	require.Equal(t, p.Buys, 1)
}
