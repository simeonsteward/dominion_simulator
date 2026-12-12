package core

import "testing"

func TestSchemeCleanupTopdecksLastAction(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper"}
	p.Cards["scheme"] = 1
	p.Cards["village"] = 1
	p.Cards["smithy"] = 1
	p.CardsInPlay = []string{"village", "scheme", "smithy"}
	MustCard("scheme").CleanupEffect(p, o, k)
	// Heuristic: most recently played non-Scheme Action (last in play).
	if len(p.Deck) == 0 || p.Deck[0] != "smithy" {
		t.Fatalf("expected smithy on top of deck, deck=%v", p.Deck)
	}
	for _, id := range p.CardsInPlay {
		if id == "smithy" {
			t.Fatal("smithy should have been removed from play")
		}
	}
	if p.Cards["smithy"] != 1 || p.Cards["scheme"] != 1 {
		t.Fatalf("ownership (Cards) must be unchanged, cards=%v", p.Cards)
	}
}

func TestSchemeChoicePolicyDeny(t *testing.T) {
	// Deny: a MayPriority entry whose condition is false refuses the
	// optional topdeck, leaving the Action in play (cleanup then
	// discards it normally) and the deck untouched.
	p, o, k := newTestPlayers()
	p.Priorities.MayPriority = []CardCondition{{CardID: "scheme", Condition: neverCond()}}
	p.Deck = []string{"copper"}
	p.Cards["scheme"] = 1
	p.Cards["village"] = 1
	p.Cards["smithy"] = 1
	p.CardsInPlay = []string{"village", "scheme", "smithy"}
	MustCard("scheme").CleanupEffect(p, o, k)
	if len(p.Deck) != 1 || p.Deck[0] != "copper" {
		t.Fatalf("denied scheme must not topdeck anything, deck=%v", p.Deck)
	}
	if len(p.CardsInPlay) != 3 || p.CardsInPlay[2] != "smithy" {
		t.Fatalf("denied scheme must leave cards in play, inPlay=%v", p.CardsInPlay)
	}
	if p.Cards["smithy"] != 1 || p.Cards["scheme"] != 1 {
		t.Fatalf("ownership (Cards) must be unchanged, cards=%v", p.Cards)
	}
}

func TestCacheOnGainGainsTwoCoppers(t *testing.T) {
	p, _, k := newTestPlayers()
	if !p.Gain(k, "cache", 1) {
		t.Fatal("expected to gain cache")
	}
	if p.Cards["cache"] != 1 {
		t.Fatalf("expected 1 cache owned, got %d", p.Cards["cache"])
	}
	if p.Cards["copper"] != 2 {
		t.Fatalf("expected 2 coppers gained on cache gain, got %d", p.Cards["copper"])
	}
}

func TestIllGottenGainsOnGainCurseNotBlockedByMoat(t *testing.T) {
	p, o, k := newTestPlayers()
	o.Hand["moat"] = 1
	// Use the buy path (gainInternal passes the real opponent to
	// OnGainEffect; standalone Gain passes nil by engine contract).
	if !p.gainInternal(k, "ill_gotten_gains", 1, o) {
		t.Fatal("expected to gain ill_gotten_gains")
	}
	// IGG is a Treasure, not an Attack: Moat does not block the Curse.
	if o.Cards["curse"] != 1 {
		t.Fatalf("expected opponent to gain a curse despite moat, got %d", o.Cards["curse"])
	}
	// On-play: $1 plus a Copper gained to hand (heuristic always-take).
	p.Coins = 0
	MustCard("ill_gotten_gains").PlayTreasureFull(p, o, k, 1)
	if p.Coins != 1 || p.Hand["copper"] != 1 {
		t.Fatalf("expected +$1 and copper in hand on play, coins=%d hand=%v", p.Coins, p.Hand)
	}
}

func TestMandarinOnGainTopdecksTreasuresInPlay(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"copper", "village", "silver"}
	p.Cards["copper"] = 1
	p.Cards["silver"] = 1
	MustCard("mandarin").OnGainEffect(p, o, k)
	if len(p.CardsInPlay) != 1 || p.CardsInPlay[0] != "village" {
		t.Fatalf("only non-treasures should remain in play, got %v", p.CardsInPlay)
	}
	if len(p.Deck) < 2 {
		t.Fatalf("treasures in play should be on top of deck, deck=%v", p.Deck)
	}
	top := map[string]bool{p.Deck[0]: true, p.Deck[1]: true}
	if !top["copper"] || !top["silver"] {
		t.Fatalf("expected copper+silver on deck top, deck=%v", p.Deck)
	}
	if p.Cards["copper"] != 1 || p.Cards["silver"] != 1 {
		t.Fatalf("ownership (Cards) must be unchanged, cards=%v", p.Cards)
	}
}

func TestFoolsGoldFirstWorthOneLaterWorthFour(t *testing.T) {
	p, _, _ := newTestPlayers()
	// First Fool's Gold played this turn: $1. PlayTreasure runs before
	// the move to CardsInPlay, so append manually between plays.
	MustCard("fools_gold").PlayTreasure(p, 1)
	if p.Coins != 1 {
		t.Fatalf("first fool's gold should be worth 1, coins=%d", p.Coins)
	}
	p.CardsInPlay = append(p.CardsInPlay, "fools_gold")
	MustCard("fools_gold").PlayTreasure(p, 1)
	if p.Coins != 5 {
		t.Fatalf("second fool's gold should add 4 (total 5), coins=%d", p.Coins)
	}
	// No OnTrashEffect by design: the real Gold gain is the
	// other-player-gains-Province reaction, not a when-trashed effect.
	if MustCard("fools_gold").OnTrashEffect != nil {
		t.Fatal("fool's gold must not have an on-trash gold effect (wiki mismatch)")
	}
	// Wave 3: that reaction is a WatchGainEffect instead.
	if MustCard("fools_gold").WatchGainEffect == nil {
		t.Fatal("fool's gold must have a WatchGainEffect (province reaction)")
	}
}

func TestFoolsGoldWatchGainProvinceTrashesAndGainsGold(t *testing.T) {
	// Control: actor gains a SILVER (not a Province) -> the opponent's
	// Fool's Gold watcher must not fire.
	silverActor, silverWatcher, ks := newTestPlayers()
	silverWatcher.Hand["fools_gold"] = 1
	silverWatcher.Cards["fools_gold"] = 1
	silverActor.Priorities = &PlayerPriorities{
		Name:        "actor",
		BuyPriority: []CardCondition{{CardID: "silver", Condition: always()}},
	}
	silverActor.Coins = 3
	silverActor.Buys = 1
	silverActor.PurchasePhase(silverWatcher, ks)
	if silverWatcher.Hand["fools_gold"] != 1 || silverWatcher.Cards["gold"] != 0 || ks.Trash["fools_gold"] != 0 {
		t.Fatalf("silver gain must not trigger fool's gold: hand=%v cards=%v trash=%v", silverWatcher.Hand, silverWatcher.Cards, ks.Trash)
	}

	// Trigger: actor buys a Province -> opponent's Fool's Gold in
	// hand is trashed and a Gold is gained onto the watcher's deck.
	actor, watcher, k := newTestPlayers()
	watcher.Hand["fools_gold"] = 1
	watcher.Cards["fools_gold"] = 1
	watcher.Deck = []string{"estate"}
	actor.Priorities = &PlayerPriorities{
		Name:        "actor",
		BuyPriority: []CardCondition{{CardID: "province", Condition: always()}},
	}
	actor.Coins = 8
	actor.Buys = 1
	actor.PurchasePhase(watcher, k)
	if actor.Cards["province"] != 1 {
		t.Fatalf("actor should have bought province, cards=%v", actor.Cards)
	}
	if watcher.Hand["fools_gold"] != 0 || watcher.Cards["fools_gold"] != 0 || k.Trash["fools_gold"] != 1 {
		t.Fatalf("fool's gold should be trashed from hand: hand=%v cards=%v trash=%v", watcher.Hand, watcher.Cards, k.Trash)
	}
	if watcher.Cards["gold"] != 1 || len(watcher.Deck) == 0 || watcher.Deck[0] != "gold" {
		t.Fatalf("watcher should gain gold onto deck, cards=%v deck=%v", watcher.Cards, watcher.Deck)
	}

	// Self-gain control: the watcher gaining a Province themselves
	// does NOT trigger their own Fool's Gold (other != owner required).
	self, opp, k2 := newTestPlayers()
	self.Hand["fools_gold"] = 1
	self.Cards["fools_gold"] = 1
	self.Priorities = &PlayerPriorities{
		Name:        "self",
		BuyPriority: []CardCondition{{CardID: "province", Condition: always()}},
	}
	self.Coins = 8
	self.Buys = 1
	self.PurchasePhase(opp, k2)
	if self.Cards["province"] != 1 {
		t.Fatalf("self should have bought province, cards=%v", self.Cards)
	}
	if self.Hand["fools_gold"] != 1 || self.Cards["gold"] != 0 || k2.Trash["fools_gold"] != 0 {
		t.Fatalf("own province gain must not trash fool's gold: hand=%v cards=%v trash=%v", self.Hand, self.Cards, k2.Trash)
	}
}

func TestSchemeFullTurnTopdecksActionExactlyOnce(t *testing.T) {
	// Full Turn (not a direct CleanupEffect call): Scheme plays, then
	// Smithy plays. Wave-3 cleanup must honour Scheme's CleanupEffect
	// removal from the live CardsInPlay: Smithy is topdecked, NOT also
	// discarded. Cleanup's Draw(5) then draws it first, so after the
	// Turn it is in Hand exactly once (Deck=0, Discard=0) — had the old
	// snapshot double-discard remained, it would sit in Discard and
	// the hand would be all Coppers.
	p, o, k := newTestPlayers()
	p.Priorities = &PlayerPriorities{
		Name:                 "p",
		ActionPlayPriority:   []CardCondition{{CardID: "scheme", Condition: always()}, {CardID: "smithy", Condition: always()}},
		TreasurePlayPriority: []CardCondition{{CardID: "copper", Condition: always()}},
	}
	p.Hand["scheme"] = 1
	p.Hand["smithy"] = 1
	p.Cards["scheme"] = 1
	p.Cards["smithy"] = 1
	p.Deck = obsDeckOf("copper", 15)
	p.Actions = 1
	p.Turn(o, k)
	if countID(p.Discard, "smithy") != 0 {
		t.Fatalf("smithy must not be in discard after full turn, discard=%v", p.Discard)
	}
	if p.Hand["smithy"] != 1 {
		t.Fatalf("smithy should be drawn first from the topdecked position, hand=%v", p.Hand)
	}
	total := p.Hand["smithy"] + countID(p.Deck, "smithy") + countID(p.Discard, "smithy")
	if total != 1 {
		t.Fatalf("smithy must exist exactly once across zones, got %d (hand=%v deck=%v discard=%v)", total, p.Hand, p.Deck, p.Discard)
	}
	if countID(p.Discard, "scheme") != 1 {
		t.Fatalf("scheme itself should be discarded exactly once, discard=%v", p.Discard)
	}
}

func TestTraderWatchGainExchangeToDiscard(t *testing.T) {
	// Printed Trader reaction: exchange the gained card for ONE
	// Silver, returning the gained card to its pile. Owner gains a
	// Gold to discard -> Gold is returned to its pile (supply back to
	// its pre-gain count, Cards--, NOT trashed), one Silver gained.
	// Trader itself stays in hand.
	p, _, k := newTestPlayers()
	p.Hand["trader"] = 1
	p.Cards["trader"] = 1
	silverBefore := k.Supply["silver"].Count
	goldBefore := k.Supply["gold"].Count
	if !p.Gain(k, "gold", 1) {
		t.Fatal("expected to gain gold")
	}
	if p.Cards["gold"] != 0 || countID(p.Discard, "gold") != 0 || k.Trash["gold"] != 0 {
		t.Fatalf("gold must be returned (not trashed): cards=%v discard=%v trash=%v", p.Cards, p.Discard, k.Trash)
	}
	if p.Cards["silver"] != 1 || countID(p.Discard, "silver") != 1 {
		t.Fatalf("expected exactly 1 silver gained, cards=%v discard=%v", p.Cards, p.Discard)
	}
	if k.Supply["silver"].Count != silverBefore-1 {
		t.Fatalf("silver supply must drop by 1: before=%d now=%d", silverBefore, k.Supply["silver"].Count)
	}
	if k.Supply["gold"].Count != goldBefore {
		t.Fatalf("gold supply must be restored by the return: before=%d now=%d", goldBefore, k.Supply["gold"].Count)
	}
	if p.Hand["trader"] != 1 || p.Cards["trader"] != 1 {
		t.Fatalf("trader must stay in hand, hand=%v cards=%v", p.Hand, p.Cards)
	}
}

func TestTraderWatchGainExchangeToHandAndDeck(t *testing.T) {
	// GainToHand: the gained copy is in Hand (Hand--, Cards--, returned
	// to its pile), then ONE Silver is gained to the discard.
	p, _, k := newTestPlayers()
	p.Hand["trader"] = 1
	p.Cards["trader"] = 1
	if !p.GainToHand(k, "gold", 1) {
		t.Fatal("expected to gain gold to hand")
	}
	if p.Hand["gold"] != 0 || p.Cards["gold"] != 0 || k.Trash["gold"] != 0 {
		t.Fatalf("gold in hand must be exchanged/returned (not trashed): hand=%v cards=%v trash=%v", p.Hand, p.Cards, k.Trash)
	}
	if p.Cards["silver"] != 1 || countID(p.Discard, "silver") != 1 || p.Hand["trader"] != 1 {
		t.Fatalf("expected 1 silver and trader retained: cards=%v discard=%v hand=%v", p.Cards, p.Discard, p.Hand)
	}
	// GainToTopDeck: the top card is popped if it matches, returned,
	// then one Silver is gained.
	p2, _, k2 := newTestPlayers()
	p2.Hand["trader"] = 1
	p2.Cards["trader"] = 1
	p2.Deck = []string{"estate"}
	if !p2.GainToTopDeck(k2, "gold", 1) {
		t.Fatal("expected to gain gold to topdeck")
	}
	if len(p2.Deck) != 1 || p2.Deck[0] != "estate" || p2.Cards["gold"] != 0 || k2.Trash["gold"] != 0 {
		t.Fatalf("gold on deck top must be popped/returned: deck=%v cards=%v trash=%v", p2.Deck, p2.Cards, k2.Trash)
	}
	if p2.Cards["silver"] != 1 || countID(p2.Discard, "silver") != 1 || p2.Hand["trader"] != 1 {
		t.Fatalf("expected 1 silver and trader retained: cards=%v discard=%v hand=%v", p2.Cards, p2.Discard, p2.Hand)
	}
}

func TestTraderNoTriggerForOpponentGain(t *testing.T) {
	// Watcher holds Trader but is not the gainer (owner != other):
	// the actor's Gold gain must not exchange anything of the
	// watcher's, including a stale Gold in the watcher's discard.
	actor, watcher, k := newTestPlayers()
	watcher.Hand["trader"] = 1
	watcher.Cards["trader"] = 1
	watcher.Cards["gold"] = 1
	watcher.Discard = []string{"gold"}
	actor.Priorities = &PlayerPriorities{
		Name:        "actor",
		BuyPriority: []CardCondition{{CardID: "gold", Condition: always()}},
	}
	actor.Coins = 6
	actor.Buys = 1
	actor.PurchasePhase(watcher, k)
	if actor.Cards["gold"] != 1 || countID(actor.Discard, "gold") != 1 {
		t.Fatalf("actor should have bought gold, cards=%v discard=%v", actor.Cards, actor.Discard)
	}
	if watcher.Cards["gold"] != 1 || countID(watcher.Discard, "gold") != 1 || watcher.Cards["silver"] != 0 || k.Trash["gold"] != 0 {
		t.Fatalf("watcher must be unaffected by opponent gain: cards=%v discard=%v trash=%v", watcher.Cards, watcher.Discard, k.Trash)
	}
	if watcher.Hand["trader"] != 1 || watcher.Cards["trader"] != 1 {
		t.Fatalf("watcher trader must be untouched, hand=%v cards=%v", watcher.Hand, watcher.Cards)
	}
}

func TestEmbassyOnGainOpponentGainsSilver(t *testing.T) {
	// Module text: "When you gain this, each other player gains a
	// Silver." Use gainInternal (real opponent threaded to
	// OnGainEffect, as on the buy path); standalone Gain passes a
	// nil opponent and is pinned as a no-op below.
	p, o, k := newTestPlayers()
	silverBefore := k.Supply["silver"].Count
	if !p.gainInternal(k, "embassy", 1, o) {
		t.Fatal("expected to gain embassy")
	}
	if p.Cards["embassy"] != 1 {
		t.Fatalf("expected 1 embassy owned, got %d", p.Cards["embassy"])
	}
	if o.Cards["silver"] != 1 || countID(o.Discard, "silver") != 1 {
		t.Fatalf("opponent must gain a silver on embassy gain: cards=%v discard=%v", o.Cards, o.Discard)
	}
	if k.Supply["silver"].Count != silverBefore-1 {
		t.Fatalf("silver supply must drop by 1: before=%d now=%d", silverBefore, k.Supply["silver"].Count)
	}
	// Nil-opponent safety: no panic, no extra gain.
	MustCard("embassy").OnGainEffect(p, nil, k)
	if o.Cards["silver"] != 1 {
		t.Fatalf("nil-opponent embassy on-gain must be a no-op, opponent silvers=%d", o.Cards["silver"])
	}
}
