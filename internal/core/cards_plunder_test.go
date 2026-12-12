package core

import "testing"

// Loot treasure printed value: Doubloons is worth $3 (wiki text "[!]3").
// Phase 3: played via PlayTreasureFull (legacy PlayTreasure is nil).
func TestPlunderDoubloonsLootValue(t *testing.T) {
	p, o, k := newTestPlayers()
	card := MustCard("doubloons")
	if card.Coin != 3 || !plunderIsLoot("doubloons") || !card.HasType(CardTypeTreasure) {
		t.Fatalf("unexpected doubloons registration: coin=%d types=%v", card.Coin, card.Types)
	}
	if card.PlayTreasure != nil || card.PlayTreasureFull == nil {
		t.Fatal("doubloons should use PlayTreasureFull with PlayTreasure nil")
	}
	p.Hand["doubloons"] = 1
	p.Cards["doubloons"] = 1
	card.PlayTreasureFull(p, o, k, 1)
	if p.Coins != 3 {
		t.Fatalf("expected +3 coins from doubloons, got %d", p.Coins)
	}
	// OnGainEffect: gaining Doubloons also gains a Gold.
	before := p.Cards["gold"]
	if !p.Gain(k, "doubloons", 1) {
		t.Fatal("expected doubloons gain to succeed")
	}
	if p.Cards["gold"] != before+1 {
		t.Fatalf("expected +1 Gold from doubloons on-gain, gold=%d (before %d)", p.Cards["gold"], before)
	}
}

// Cage (SetAside remodel): playing Cage sets aside the actual cards
// (Hand -> SetAside, no discard, no NextTurnCards) and puts a copy on
// the DurationMat. DurationEffect before any Victory gain is a no-op
// (the Cage waits in play). Gaining a Victory card triggers the
// WatchGainEffect: the Cage copy is trashed and a sentinel is queued;
// the following DurationEffect (next turn start, after draw-5)
// returns the set-aside cards to hand.
func TestPlunderCageSetAsideReturnedAfterVictoryGain(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"curse": 1, "estate": 1, "copper": 1, "silver": 1}
	p.Cards = map[string]int{"curse": 1, "estate": 1, "copper": 1, "silver": 1, "cage": 1}
	MustCard("cage").PlayTreasureFull(p, o, k, 1)
	// Simulate the engine appending the played Treasure to CardsInPlay.
	p.CardsInPlay = []string{"cage"}
	if p.NextTurnCards != 0 {
		t.Fatalf("expected no NextTurnCards stand-in, got %d", p.NextTurnCards)
	}
	if totalInHand(p) != 0 || len(p.SetAside) != 4 {
		t.Fatalf("expected 4 cards set aside, hand=%v setAside=%v", p.Hand, p.SetAside)
	}
	if len(p.DurationMat) != 1 || p.DurationMat[0] != "cage" {
		t.Fatalf("expected cage on DurationMat, got %v", p.DurationMat)
	}
	// No Victory gain yet: DurationEffect keeps waiting.
	MustCard("cage").DurationEffect(p, o, k)
	if len(p.SetAside) != 4 || len(p.DurationMat) != 1 || totalInHand(p) != 0 {
		t.Fatalf("expected cage to keep waiting, setAside=%v mat=%v hand=%v", p.SetAside, p.DurationMat, p.Hand)
	}
	// Gain a Victory card: Cage is trashed, sentinel queued, cards not yet back.
	if !p.Gain(k, "duchy", 1) {
		t.Fatal("expected duchy gain to succeed")
	}
	if k.Trash["cage"] != 1 || p.Cards["cage"] != 0 {
		t.Fatalf("expected cage trashed on Victory gain, trash=%v cards[cage]=%d", k.Trash, p.Cards["cage"])
	}
	if len(p.SetAside) != 5 || totalInHand(p) != 0 {
		t.Fatalf("expected sentinel queued, cards not yet back, setAside=%v hand=%v", p.SetAside, p.Hand)
	}
	// Next turn start: the set-aside cards join the hand, store cleared.
	MustCard("cage").DurationEffect(p, o, k)
	if totalInHand(p) != 4 || len(p.SetAside) != 0 || len(p.DurationMat) != 0 {
		t.Fatalf("expected 4 cards returned, hand=%v setAside=%v mat=%v", p.Hand, p.SetAside, p.DurationMat)
	}
	for _, id := range []string{"curse", "estate", "copper", "silver"} {
		if p.Hand[id] != 1 {
			t.Fatalf("expected %s returned to hand, hand=%v", id, p.Hand)
		}
	}
}

// Wave-5 Cage amount override: AmountPriority cage=0 sets aside
// nothing. Chosen semantics (documented in cards_plunder.go): amount
// 0 skips both the set-aside and the DurationMat append, so there is
// no pending Cage — a later Victory gain must not trash the Cage,
// queue the "cage" sentinel, or return anything. A positive override
// (amount=1) sets aside exactly 1 card and still appends the mat entry.
func TestPlunderCageAmountOverrideZeroSkipsSetAsideAndMat(t *testing.T) {
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p, o, k := newTestPlayers()
	p.Priorities.AmountPriority = []AmountChoice{
		{CardCondition: CardCondition{CardID: "cage", Condition: always}, Amount: 0},
	}
	p.Hand = map[string]int{"curse": 1, "estate": 1, "copper": 1, "silver": 1}
	p.Cards = map[string]int{"curse": 1, "estate": 1, "copper": 1, "silver": 1, "cage": 1}
	MustCard("cage").PlayTreasureFull(p, o, k, 1)
	p.CardsInPlay = []string{"cage"}
	if len(p.SetAside) != 0 || totalInHand(p) != 4 || len(p.DurationMat) != 0 {
		t.Fatalf("expected amount=0 to set aside nothing and append no mat entry, hand=%v setAside=%v mat=%v", p.Hand, p.SetAside, p.DurationMat)
	}
	// No sentinel weirdness: a Victory gain does not trigger a Cage
	// that was never armed (no trash, no sentinel, cards stay in hand).
	if !p.Gain(k, "duchy", 1) {
		t.Fatal("expected duchy gain to succeed")
	}
	if k.Trash["cage"] != 0 || p.Cards["cage"] != 1 || len(p.SetAside) != 0 || totalInHand(p) != 4 {
		t.Fatalf("expected amount=0 cage not to trigger on Victory gain, trash=%v cards[cage]=%d setAside=%v hand=%v", k.Trash, p.Cards["cage"], p.SetAside, p.Hand)
	}
	MustCard("cage").DurationEffect(p, o, k)
	if len(p.SetAside) != 0 || len(p.DurationMat) != 0 || totalInHand(p) != 4 {
		t.Fatalf("expected cage DurationEffect no-op after amount=0, setAside=%v mat=%v hand=%v", p.SetAside, p.DurationMat, p.Hand)
	}

	// Positive override: exactly 1 card set aside, one mat entry.
	p2, o2, k2 := newTestPlayers()
	p2.Priorities.AmountPriority = []AmountChoice{
		{CardCondition: CardCondition{CardID: "cage", Condition: always}, Amount: 1},
	}
	p2.Hand = map[string]int{"curse": 1, "estate": 1, "copper": 1, "silver": 1}
	p2.Cards = map[string]int{"curse": 1, "estate": 1, "copper": 1, "silver": 1, "cage": 1}
	MustCard("cage").PlayTreasureFull(p2, o2, k2, 1)
	if len(p2.SetAside) != 1 || totalInHand(p2) != 3 || len(p2.DurationMat) != 1 || p2.DurationMat[0] != "cage" {
		t.Fatalf("expected amount=1 to set aside 1 card with a mat entry, hand=%v setAside=%v mat=%v", p2.Hand, p2.SetAside, p2.DurationMat)
	}
}

// Verified Kingdom effect: Cutthroat is an Attack that makes each other
// player discard down to 3 cards in hand.
func TestPlunderCutthroatDiscardsDownToThree(t *testing.T) {
	p, o, k := newTestPlayers()
	o.Hand = map[string]int{"copper": 2, "silver": 1, "estate": 1, "gold": 1}
	o.Cards = map[string]int{"copper": 2, "silver": 1, "estate": 1, "gold": 1}
	MustCard("cutthroat").PlayAction(p, o, k)
	if totalInHand(o) != 3 {
		t.Fatalf("expected opponent hand down to 3, got %d (%v)", totalInHand(o), o.Hand)
	}
	// Loot clause (wiki-verified: next time anyone gains a Treasure
	// costing $5+, gain a Loot). The central gain path needs the real
	// opponent threaded (as PurchasePhase does) for the owner's
	// watcher zone to be scanned, so use gainInternal with p.
	if !o.gainInternal(k, "copper", 1, p) {
		t.Fatal("expected copper gain to succeed")
	}
	if plunderCountLoot(p) != 0 || len(p.DurationMat) != 1 {
		t.Fatalf("expected cheap Treasure not to trigger cutthroat, loot=%d mat=%v", plunderCountLoot(p), p.DurationMat)
	}
	if !o.gainInternal(k, "gold", 1, p) {
		t.Fatal("expected gold gain to succeed")
	}
	if plunderCountLoot(p) != 1 {
		t.Fatalf("expected 1 Loot from cutthroat trigger, loot=%d", plunderCountLoot(p))
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected cutthroat DurationMat entry consumed, got %v", p.DurationMat)
	}
	// Once only: a second $5+ Treasure gain does not re-trigger.
	if !o.gainInternal(k, "gold", 1, p) {
		t.Fatal("expected second gold gain to succeed")
	}
	if plunderCountLoot(p) != 1 {
		t.Fatalf("expected cutthroat to trigger only once, loot=%d", plunderCountLoot(p))
	}
}

// Stowaway is Action-Duration-Reaction. Phase 3: the +2 Cards at the
// start of your next turn is a DurationMat entry + DurationEffect
// (no longer NextTurnCards). Approximation (documented, remains):
// the reaction ("when anyone gains a Duration card, you may play this
// from your hand") is passive — no observer gain hook invokes it.
func TestPlunderStowawayNextTurnAndReactionApprox(t *testing.T) {
	p, o, k := newTestPlayers()
	card := MustCard("stowaway")
	if !card.HasType(CardTypeDuration) || !card.HasType(CardTypeReaction) {
		t.Fatalf("expected stowaway Duration+Reaction types, got %v", card.Types)
	}
	p.Deck = []string{"silver", "gold", "copper", "estate"}
	MustCard("stowaway").PlayAction(p, o, k)
	if p.NextTurnCards != 0 {
		t.Fatalf("expected NextTurnCards=0 (DurationMat now), got %d", p.NextTurnCards)
	}
	if len(p.DurationMat) != 1 || p.DurationMat[0] != "stowaway" {
		t.Fatalf("expected stowaway on DurationMat, got %v", p.DurationMat)
	}
	// Next-turn firing draws 2 and removes the entry.
	card.DurationEffect(p, o, k)
	if totalInHand(p) != 2 {
		t.Fatalf("expected +2 Cards from stowaway duration, hand=%v", p.Hand)
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected DurationMat entry removed after firing, got %v", p.DurationMat)
	}
}

// Maroon trashing a Jewelled Egg triggers the Egg's when-you-trash-it
// clause via its OnTrashEffect (the trash routes through
// TrashCardFromHand): gain a Loot (to discard, per wiki Loot rules).
// Maroon draws +2 Cards per type of the trashed card; Jewelled Egg
// is a Treasure only, so +2 Cards.
func TestPlunderMaroonTrashesEggGainsLoot(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"jewelled_egg": 1}
	p.Cards = map[string]int{"jewelled_egg": 1}
	p.Deck = []string{"silver", "gold", "copper", "estate"}
	MustCard("maroon").PlayAction(p, o, k)
	lootCount := 0
	for _, id := range plunderLootIDs {
		lootCount += p.Cards[id]
	}
	if lootCount != 1 {
		t.Fatalf("expected exactly 1 Loot gained from trashed jewelled_egg, got %d (cards=%v)", lootCount, p.Cards)
	}
	if totalInHand(p) != 2 {
		t.Fatalf("expected +2 Cards from maroon (Treasure = 1 type), hand=%v", p.Hand)
	}
	// The gained Loot went to the discard pile (wiki Loot rules), not set aside.
	found := false
	for _, id := range p.Discard {
		if plunderIsLoot(id) {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected gained Loot in discard pile, got %v", p.Discard)
	}
}

func plunderCountLoot(p *Player) int {
	n := 0
	for _, id := range plunderLootIDs {
		n += p.Cards[id]
	}
	return n
}

// Hammer (full treasure): worth $3 and gain a card costing up to $4.
func TestPlunderHammerFullGainsUpTo4(t *testing.T) {
	p, o, k := newTestPlayers()
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p.Priorities.BuyPriority = []CardCondition{{CardID: "silver", Condition: always}}
	silverBefore := k.Supply["silver"].Count
	MustCard("hammer").PlayTreasureFull(p, o, k, 1)
	if p.Coins != 3 {
		t.Fatalf("expected +3 coins from hammer, got %d", p.Coins)
	}
	if p.Cards["silver"] != 1 || k.Supply["silver"].Count != silverBefore-1 {
		t.Fatalf("expected hammer to gain a $3 silver (cards=%d supply=%d)", p.Cards["silver"], k.Supply["silver"].Count)
	}
}

func plunderTestKingdom(piles map[string]int) *Kingdom {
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

// MAJOR deviation lane (docs/common-mechanics.md §3): Hammer's gain pick
// was priority-only via the deleted plunderChooseGainUpToCost;
// ChooseGainUpToCost adds a highest-cost fallback when no BuyPriority
// entry hits (Loot still excluded via Accept). With no priorities at
// all, Hammer (gain up to $4) now gains the smithy instead of nothing.
func TestPlunderHammerFallbackGainsWhenNoPriorityHit(t *testing.T) {
	p, o, _ := newTestPlayers()
	p.Priorities = &PlayerPriorities{}
	k := plunderTestKingdom(map[string]int{"smithy": 10, "silver": 10, "copper": 10, "gold": 10})
	MustCard("hammer").PlayTreasureFull(p, o, k, 1)
	if p.Coins != 3 {
		t.Fatalf("expected +3 coins from hammer, got %d", p.Coins)
	}
	if p.Cards["smithy"] != 1 {
		t.Fatalf("expected fallback gain of smithy ($4), cards=%v", p.Cards)
	}
}

// MAJOR deviation lane: Enlarge's gain pick (up to trashed cost+$2) now
// falls back to the highest-cost eligible card. Trashing a Province
// allows up to $10; Hammer is Loot ($7, within bound) but the Accept
// predicate excludes Loot, so the fallback gains Gold ($6). The old
// priority-only picker would have gained nothing.
func TestPlunderEnlargeFallbackGainsWhenNoPriorityHit(t *testing.T) {
	p, o, _ := newTestPlayers()
	p.Priorities = &PlayerPriorities{}
	p.Hand = map[string]int{"province": 1}
	p.Cards = map[string]int{"province": 1}
	k := plunderTestKingdom(map[string]int{"hammer": 10, "gold": 10, "silver": 10})
	MustCard("enlarge").PlayAction(p, o, k)
	if p.Cards["province"] != 0 || k.Trash["province"] != 1 {
		t.Fatalf("expected province trashed, cards=%v trash=%v", p.Cards, k.Trash)
	}
	if p.Cards["gold"] != 1 || p.Cards["hammer"] != 0 {
		t.Fatalf("expected fallback gold with Loot excluded, cards=%v", p.Cards)
	}
	if len(p.DurationMat) != 1 || p.DurationMat[0] != "enlarge" {
		t.Fatalf("expected enlarge on DurationMat, got %v", p.DurationMat)
	}
}

// MAJOR deviation lane: Spell Scroll's gain pick (up to $6 to hand) now
// falls back to the highest-cost eligible card and plays it free. The
// old priority-only picker would have gained nothing with no
// BuyPriority hit.
func TestPlunderSpellScrollFallbackGainsAndPlays(t *testing.T) {
	p, o, _ := newTestPlayers()
	p.Priorities = &PlayerPriorities{}
	p.Hand = map[string]int{"spell_scroll": 1}
	p.Cards = map[string]int{"spell_scroll": 1}
	k := plunderTestKingdom(map[string]int{"gold": 10, "silver": 10, "copper": 10})
	MustCard("spell_scroll").PlayTreasureFull(p, o, k, 1)
	if p.Cards["spell_scroll"] != 0 || k.Trash["spell_scroll"] != 1 {
		t.Fatalf("expected spell_scroll trashed, cards=%v trash=%v", p.Cards, k.Trash)
	}
	if p.Coins != 3 || p.Cards["gold"] != 1 || p.Hand["gold"] != 0 {
		t.Fatalf("expected fallback gold gained to hand and played (+$3), coins=%d cards=%v hand=%v", p.Coins, p.Cards, p.Hand)
	}
}

// Silver Mine (full treasure): gain a Treasure costing less than $5 to hand.
func TestPlunderSilverMineGainsToHand(t *testing.T) {
	p, o, k := newTestPlayers()
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p.Priorities.BuyPriority = []CardCondition{{CardID: "silver", Condition: always}}
	MustCard("silver_mine").PlayTreasureFull(p, o, k, 1)
	if p.Hand["silver"] != 1 {
		t.Fatalf("expected silver in hand from silver_mine, hand=%v", p.Hand)
	}
}

// Sword (wiki-verified): worth $3, +1 Buy, each other player discards
// down to 4 cards in hand (unconditional — not "down to 3 with a
// Treasure in play"; the owner has a Treasure in play here anyway).
func TestPlunderSwordAttackDiscardsDownTo4(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"copper"} // a Treasure in play (prompt scenario)
	o.Hand = map[string]int{"copper": 2, "silver": 1, "estate": 1, "gold": 1}
	o.Cards = map[string]int{"copper": 2, "silver": 1, "estate": 1, "gold": 1}
	MustCard("sword").PlayTreasureFull(p, o, k, 1)
	if totalInHand(o) != 4 {
		t.Fatalf("expected opponent hand down to 4, got %d (%v)", totalInHand(o), o.Hand)
	}
	if p.Coins != 3 || p.Buys != 1 {
		t.Fatalf("expected sword +3 coins/+1 Buy, got coins=%d buys=%d", p.Coins, p.Buys)
	}
	// AttackBlocked: a Moat in the opponent's hand blocks Sword.
	p2, o2, k2 := newTestPlayers()
	o2.Hand = map[string]int{"moat": 1, "copper": 2, "silver": 1, "estate": 1}
	o2.Cards = map[string]int{"moat": 1, "copper": 2, "silver": 1, "estate": 1}
	MustCard("sword").PlayTreasureFull(p2, o2, k2, 1)
	if totalInHand(o2) != 5 {
		t.Fatalf("expected moat to block sword, opponent hand=%d (%v)", totalInHand(o2), o2.Hand)
	}
}

// Abundance (WatchGainEffect): played Treasure-Duration with no
// immediate coins and no DurationEffect grant. Gaining a non-Action
// does nothing; the first Action gain grants +1 Buy/+$3 and removes
// the DurationMat entry, and a second Action gain does not re-fire
// (once-only, even though the copy is still in CardsInPlay).
func TestPlunderAbundanceWatchGainOnceOnly(t *testing.T) {
	p, o, k := newTestPlayers()
	card := MustCard("abundance")
	if card.DurationEffect != nil {
		t.Fatal("expected abundance to have no DurationEffect grant")
	}
	card.PlayTreasureFull(p, o, k, 1)
	if p.Coins != 0 || p.Buys != 0 {
		t.Fatalf("expected no immediate abundance coins/buys, got coins=%d buys=%d", p.Coins, p.Buys)
	}
	if len(p.DurationMat) != 1 || p.DurationMat[0] != "abundance" {
		t.Fatalf("expected abundance on DurationMat, got %v", p.DurationMat)
	}
	// Simulate the engine appending the played Treasure to CardsInPlay.
	p.CardsInPlay = []string{"abundance"}
	if !p.Gain(k, "silver", 1) {
		t.Fatal("expected silver gain to succeed")
	}
	if p.Coins != 0 || p.Buys != 0 || len(p.DurationMat) != 1 {
		t.Fatalf("expected non-Action gain not to trigger abundance, coins=%d buys=%d mat=%v", p.Coins, p.Buys, p.DurationMat)
	}
	if !p.Gain(k, "village", 1) {
		t.Fatal("expected village gain to succeed")
	}
	if p.Coins != 3 || p.Buys != 1 {
		t.Fatalf("expected +$3/+1 Buy from abundance watch-gain, got coins=%d buys=%d", p.Coins, p.Buys)
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected abundance DurationMat entry removed, got %v", p.DurationMat)
	}
	if !p.Gain(k, "smithy", 1) {
		t.Fatal("expected smithy gain to succeed")
	}
	if p.Coins != 3 || p.Buys != 1 {
		t.Fatalf("expected abundance to trigger only once, coins=%d buys=%d", p.Coins, p.Buys)
	}
}

// Siren: curse attack on play, then DurationEffect draws until 8
// cards in hand at the start of next turn and expires the entry.
func TestPlunderSirenDurationEffectDrawsTo8(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"copper": 5}
	p.Cards = map[string]int{"copper": 5}
	p.Deck = []string{"silver", "gold", "estate", "duchy", "silver", "gold"}
	MustCard("siren").PlayAction(p, o, k)
	if o.Cards["curse"] != 1 {
		t.Fatalf("expected opponent to gain a curse from siren, got %d", o.Cards["curse"])
	}
	if len(p.DurationMat) != 1 || p.DurationMat[0] != "siren" {
		t.Fatalf("expected siren on DurationMat, got %v", p.DurationMat)
	}
	MustCard("siren").DurationEffect(p, o, k)
	if totalInHand(p) != 8 {
		t.Fatalf("expected hand drawn up to 8, got %d (%v)", totalInHand(p), p.Hand)
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected siren DurationMat entry removed, got %v", p.DurationMat)
	}
}

// Jewelled Egg on-trash: trashing an Egg through TrashCardFromHand
// (any effect, not just this file's) gains a Loot via OnTrashEffect.
func TestPlunderJewelledEggOnTrashGainsLoot(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Hand = map[string]int{"jewelled_egg": 1}
	p.Cards = map[string]int{"jewelled_egg": 1}
	if !p.TrashCardFromHand(k, "jewelled_egg", 1) {
		t.Fatal("expected jewelled_egg trash to succeed")
	}
	if plunderCountLoot(p) != 1 {
		t.Fatalf("expected exactly 1 Loot from trashed egg, got %d (cards=%v)", plunderCountLoot(p), p.Cards)
	}
	if k.Trash["jewelled_egg"] != 1 {
		t.Fatalf("expected egg in trash pile, got %v", k.Trash)
	}
}

// Staff (full treasure): worth $3, +1 Buy, play an Action from hand
// for free (direct PlayAction invocation, no Action consumed).
func TestPlunderStaffPlaysActionFromHand(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"staff": 1, "village": 1}
	p.Cards = map[string]int{"staff": 1, "village": 1}
	p.Deck = []string{"silver", "gold"}
	MustCard("staff").PlayTreasureFull(p, o, k, 1)
	if p.Coins != 3 || p.Buys != 1 {
		t.Fatalf("expected staff +3 coins/+1 Buy, got coins=%d buys=%d", p.Coins, p.Buys)
	}
	if p.Hand["village"] != 0 {
		t.Fatalf("expected village played from hand, hand=%v", p.Hand)
	}
	found := false
	for _, id := range p.CardsInPlay {
		if id == "village" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected village in play after staff, inPlay=%v", p.CardsInPlay)
	}
}

// Tools (full treasure): gain a copy of the highest-cost card anyone
// has in play that is in the Supply (here the opponent's Gold beats
// Tools itself).
func TestPlunderToolsGainsCardInPlay(t *testing.T) {
	p, o, k := newTestPlayers()
	o.CardsInPlay = []string{"gold"}
	if p.Cards["gold"] != 0 {
		t.Fatalf("precondition: owner gold=%d", p.Cards["gold"])
	}
	MustCard("tools").PlayTreasureFull(p, o, k, 1)
	if p.Cards["gold"] != 1 {
		t.Fatalf("expected tools to gain a gold copy, cards[gold]=%d", p.Cards["gold"])
	}
}

// Foray event: discard 3 differently-named cards to gain a Loot.
func TestPlunderForayEventDiscardsDistinctGainsLoot(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"copper": 1, "silver": 1, "estate": 1}
	p.Cards = map[string]int{"copper": 1, "silver": 1, "estate": 1}
	MustCard("foray").EventEffect(p, o, k)
	if totalInHand(p) != 0 {
		t.Fatalf("expected 3 cards discarded by foray, hand=%v", p.Hand)
	}
	if plunderCountLoot(p) != 1 {
		t.Fatalf("expected 1 Loot from foray (3 distinct names), got %d (cards=%v)", plunderCountLoot(p), p.Cards)
	}
}

// Events: buying the Looting event ($6) via PurchasePhase gains a Loot
// and is not recorded as a gained/bought card.
func TestPlunderLootingEventBuy(t *testing.T) {
	p, o, k := newTestPlayers()
	card := MustCard("looting")
	if !card.HasType(CardTypeEvent) || card.Cost != 6 || card.EventEffect == nil {
		t.Fatalf("unexpected looting registration: cost=%d types=%v", card.Cost, card.Types)
	}
	k.AddLandscape("looting")
	p.Priorities.BuyPriority = nil
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p.Priorities.EventBuyPriority = []CardCondition{{CardID: "looting", Condition: always}}
	p.Coins = 6
	p.Buys = 1
	p.PurchasePhase(o, k)
	if p.Coins != 0 || p.Buys != 0 {
		t.Fatalf("expected $6/1 Buy spent on looting, coins=%d buys=%d", p.Coins, p.Buys)
	}
	if plunderCountLoot(p) != 1 {
		t.Fatalf("expected exactly 1 Loot from looting event, got %d (cards=%v)", plunderCountLoot(p), p.Cards)
	}
	if p.Cards["looting"] != 0 {
		t.Fatal("event must not be gained into Cards")
	}
}

// Crew (DurationMat remodel): +3 Cards now; at the start of the next
// turn DurationEffect puts the retained copy on top of the deck.
func TestPlunderCrewDurationTopdecks(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"silver", "gold", "copper", "estate", "duchy"}
	p.Cards["crew"] = 1
	MustCard("crew").PlayAction(p, o, k)
	p.CardsInPlay = []string{"crew"} // simulate the engine's append after PlayAction
	if totalInHand(p) != 3 || p.NextTurnCards != 0 {
		t.Fatalf("expected +3 Cards now and no NextTurnCards, hand=%v next=%d", p.Hand, p.NextTurnCards)
	}
	if len(p.DurationMat) != 1 || p.DurationMat[0] != "crew" {
		t.Fatalf("expected crew on DurationMat, got %v", p.DurationMat)
	}
	MustCard("crew").DurationEffect(p, o, k)
	if len(p.Deck) == 0 || p.Deck[0] != "crew" {
		t.Fatalf("expected crew on top of deck, deck=%v", p.Deck)
	}
	if len(p.DurationMat) != 0 || len(p.CardsInPlay) != 0 {
		t.Fatalf("expected crew entry and in-play copy consumed, mat=%v inPlay=%v", p.DurationMat, p.CardsInPlay)
	}
}

// Cabin Boy (DurationMat remodel): next turn, trash this to gain a
// Duration card when one is available; otherwise the +$2 branch.
func TestPlunderCabinBoyDurationBranches(t *testing.T) {
	clearDurations := func(k *Kingdom) {
		for id, pile := range k.Supply {
			if pile != nil && IsCard(id) && MustCard(id).HasType(CardTypeDuration) {
				pile.Count = 0
			}
		}
	}
	// Gain branch: only Longship available as a Duration.
	p, o, k := newTestPlayers()
	clearDurations(k)
	if k.Supply["longship"] == nil {
		k.Supply["longship"] = &SupplyPile{CardID: "longship", Count: 5}
	} else {
		k.Supply["longship"].Count = 5
	}
	p.Deck = []string{"silver", "gold"}
	p.Cards["cabin_boy"] = 1
	MustCard("cabin_boy").PlayAction(p, o, k)
	p.CardsInPlay = []string{"cabin_boy"}
	if totalInHand(p) != 1 || p.Actions != 1 || p.NextTurnCoins != 0 || len(p.DurationMat) != 1 {
		t.Fatalf("expected +1 Card/+1 Action and mat entry, hand=%v actions=%d nextCoins=%d mat=%v", p.Hand, p.Actions, p.NextTurnCoins, p.DurationMat)
	}
	MustCard("cabin_boy").DurationEffect(p, o, k)
	if p.Cards["longship"] != 1 || p.Cards["cabin_boy"] != 0 || k.Trash["cabin_boy"] != 1 {
		t.Fatalf("expected cabin boy trashed for a Longship, cards=%v trash=%v", p.Cards, k.Trash)
	}
	if p.Coins != 0 || len(p.DurationMat) != 0 {
		t.Fatalf("expected no coins and mat cleared, coins=%d mat=%v", p.Coins, p.DurationMat)
	}
	// $2 branch: no Duration card available in the Supply.
	p2, o2, k2 := newTestPlayers()
	clearDurations(k2)
	p2.Cards["cabin_boy"] = 1
	MustCard("cabin_boy").PlayAction(p2, o2, k2)
	p2.CardsInPlay = []string{"cabin_boy"}
	MustCard("cabin_boy").DurationEffect(p2, o2, k2)
	if p2.Coins != 2 || p2.Cards["cabin_boy"] != 1 || k2.Trash["cabin_boy"] != 0 || len(p2.DurationMat) != 0 {
		t.Fatalf("expected +$2 branch without trashing, coins=%d cards[cabin_boy]=%d trash=%v mat=%v", p2.Coins, p2.Cards["cabin_boy"], k2.Trash, p2.DurationMat)
	}
}

// Grotto (SetAside remodel): up to 4 actual cards move Hand ->
// SetAside now (count stored as repeated DurationMat entries);
// DurationEffect discards them and draws as many.
func TestPlunderGrottoSetAsideDiscardDraw(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"curse": 1, "estate": 1, "copper": 1, "silver": 1}
	p.Cards = map[string]int{"curse": 1, "estate": 1, "copper": 1, "silver": 1}
	p.Deck = []string{"gold", "gold", "silver", "estate", "duchy"}
	MustCard("grotto").PlayAction(p, o, k)
	if totalInHand(p) != 0 || len(p.SetAside) != 4 || p.NextTurnCards != 0 {
		t.Fatalf("expected 4 set aside, hand=%v setAside=%v next=%d", p.Hand, p.SetAside, p.NextTurnCards)
	}
	if plunderCountDurationMat(p, "grotto") != 4 {
		t.Fatalf("expected 4 grotto mat entries (count storage), got %v", p.DurationMat)
	}
	MustCard("grotto").DurationEffect(p, o, k)
	if totalInHand(p) != 4 || len(p.SetAside) != 0 || plunderCountDurationMat(p, "grotto") != 0 {
		t.Fatalf("expected discard-then-draw 4, hand=%v setAside=%v mat=%v", p.Hand, p.SetAside, p.DurationMat)
	}
	for _, id := range []string{"curse", "estate", "copper", "silver"} {
		found := false
		for _, d := range p.Discard {
			if d == id {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected set-aside %s discarded on duration, discard=%v", id, p.Discard)
		}
	}
	// A Cage sentinel in the shared SetAside is skipped, not discarded.
	p2, o2, k2 := newTestPlayers()
	p2.SetAside = []string{"cage", "curse", "estate"}
	p2.Deck = []string{"gold", "gold", "silver"}
	plunderAppendDurationMat(p2, "grotto", 2)
	MustCard("grotto").DurationEffect(p2, o2, k2)
	if len(p2.SetAside) != 1 || p2.SetAside[0] != "cage" || totalInHand(p2) != 2 {
		t.Fatalf("expected cage sentinel preserved and 2 drawn, setAside=%v hand=%v discard=%v", p2.SetAside, p2.Hand, p2.Discard)
	}
}

// Wave-5 Grotto amount override: AmountPriority grotto=1 sets aside
// exactly 1 card (not the default up-to-4), stores it as a single
// DurationMat entry, and the DurationEffect discards it and draws 1.
// Amount=0 sets aside nothing, appends no mat entries, and the
// DurationEffect draws nothing.
func TestPlunderGrottoAmountOverride(t *testing.T) {
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p, o, k := newTestPlayers()
	p.Priorities.AmountPriority = []AmountChoice{
		{CardCondition: CardCondition{CardID: "grotto", Condition: always}, Amount: 1},
	}
	p.Hand = map[string]int{"curse": 1, "estate": 1, "copper": 1, "silver": 1}
	p.Cards = map[string]int{"curse": 1, "estate": 1, "copper": 1, "silver": 1}
	p.Deck = []string{"gold", "gold", "silver", "estate", "duchy"}
	MustCard("grotto").PlayAction(p, o, k)
	if p.Actions != 1 || totalInHand(p) != 3 || len(p.SetAside) != 1 || plunderCountDurationMat(p, "grotto") != 1 {
		t.Fatalf("expected amount=1 to set aside 1 card, actions=%d hand=%v setAside=%v mat=%v", p.Actions, p.Hand, p.SetAside, p.DurationMat)
	}
	MustCard("grotto").DurationEffect(p, o, k)
	if totalInHand(p) != 4 || len(p.SetAside) != 0 || plunderCountDurationMat(p, "grotto") != 0 || len(p.Discard) != 1 {
		t.Fatalf("expected discard-then-draw 1, hand=%v setAside=%v mat=%v discard=%v", p.Hand, p.SetAside, p.DurationMat, p.Discard)
	}

	// Amount=0: nothing set aside, no mat entries, DurationEffect no-op.
	p2, o2, k2 := newTestPlayers()
	p2.Priorities.AmountPriority = []AmountChoice{
		{CardCondition: CardCondition{CardID: "grotto", Condition: always}, Amount: 0},
	}
	p2.Hand = map[string]int{"curse": 1, "estate": 1, "copper": 1, "silver": 1}
	p2.Cards = map[string]int{"curse": 1, "estate": 1, "copper": 1, "silver": 1}
	p2.Deck = []string{"gold", "gold", "silver", "estate", "duchy"}
	MustCard("grotto").PlayAction(p2, o2, k2)
	if p2.Actions != 1 || totalInHand(p2) != 4 || len(p2.SetAside) != 0 || len(p2.DurationMat) != 0 {
		t.Fatalf("expected amount=0 to set aside nothing, actions=%d hand=%v setAside=%v mat=%v", p2.Actions, p2.Hand, p2.SetAside, p2.DurationMat)
	}
	MustCard("grotto").DurationEffect(p2, o2, k2)
	if totalInHand(p2) != 4 || len(p2.Discard) != 0 {
		t.Fatalf("expected amount=0 DurationEffect to draw/discard nothing, hand=%v discard=%v", p2.Hand, p2.Discard)
	}
}

// Quartermaster (persistent DurationMat remodel): no immediate gain;
// each turn DurationEffect alternates gain-a-card-to-SetAside and
// take-a-stored-card-to-hand, and the mat entry never expires.
func TestPlunderQuartermasterPersistentAlternates(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Cards["quartermaster"] = 1
	MustCard("quartermaster").PlayAction(p, o, k)
	p.CardsInPlay = []string{"quartermaster"}
	if plunderCountLoot(p) != 0 || p.Cards["silver"] != 0 || totalInHand(p) != 0 || len(p.SetAside) != 0 {
		t.Fatalf("expected no immediate quartermaster gain, cards=%v hand=%v setAside=%v", p.Cards, p.Hand, p.SetAside)
	}
	if len(p.DurationMat) != 1 || p.NextTurnCards != 0 {
		t.Fatalf("expected persistent mat entry and no NextTurnCards, mat=%v next=%d", p.DurationMat, p.NextTurnCards)
	}
	// Turn 1: gain up to $4 (BuyPriority silver) straight to SetAside.
	MustCard("quartermaster").DurationEffect(p, o, k)
	if len(p.SetAside) != 1 || p.SetAside[0] != "silver" || totalInHand(p) != 0 {
		t.Fatalf("expected silver set aside on quartermaster, setAside=%v hand=%v", p.SetAside, p.Hand)
	}
	// Turn 2: take the stored card into hand; entry persists.
	MustCard("quartermaster").DurationEffect(p, o, k)
	if p.Hand["silver"] != 1 || len(p.SetAside) != 0 || len(p.DurationMat) != 1 {
		t.Fatalf("expected stored silver taken to hand, hand=%v setAside=%v mat=%v", p.Hand, p.SetAside, p.DurationMat)
	}
	// A lone Cage sentinel in SetAside is not a stored card: the
	// gain branch runs instead of taking the sentinel.
	p.SetAside = []string{"cage"}
	MustCard("quartermaster").DurationEffect(p, o, k)
	if len(p.SetAside) != 2 || p.SetAside[0] != "cage" || p.Hand["silver"] != 1 {
		t.Fatalf("expected sentinel preserved and a new silver stored, setAside=%v hand=%v", p.SetAside, p.Hand)
	}
}

// Taskmaster (WatchGain flag): +1 Action/+$1 now; only a $5-cost gain
// while it is in play flags the next-turn repeat (DurationMat entry),
// never a gain before it was played.
func TestPlunderTaskmasterRepeatsOnFiveGain(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Cards["taskmaster"] = 1
	// A $5 gain before Taskmaster is played must not count (hand guard:
	// not in play / not on the mat yet).
	if !p.Gain(k, "duchy", 1) {
		t.Fatal("expected duchy gain to succeed")
	}
	MustCard("taskmaster").PlayAction(p, o, k)
	p.CardsInPlay = []string{"taskmaster"} // simulate the engine's append
	if p.Actions != 1 || p.Coins != 1 || len(p.DurationMat) != 0 {
		t.Fatalf("expected +1 Action/+$1 with no flag yet, actions=%d coins=%d mat=%v", p.Actions, p.Coins, p.DurationMat)
	}
	if !p.Gain(k, "silver", 1) {
		t.Fatal("expected silver gain to succeed")
	}
	if !p.Gain(k, "gold", 1) {
		t.Fatal("expected gold gain to succeed")
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected non-$5 gains not to flag taskmaster, mat=%v", p.DurationMat)
	}
	if !p.Gain(k, "duchy", 1) {
		t.Fatal("expected duchy gain to succeed")
	}
	if plunderCountDurationMat(p, "taskmaster") != 1 {
		t.Fatalf("expected $5 gain to flag taskmaster, mat=%v", p.DurationMat)
	}
	MustCard("taskmaster").DurationEffect(p, o, k)
	if p.Actions != 2 || p.Coins != 2 || len(p.DurationMat) != 0 {
		t.Fatalf("expected taskmaster repeat +1 Action/+$1, actions=%d coins=%d mat=%v", p.Actions, p.Coins, p.DurationMat)
	}
	// Chain: a $5 gain on the repeat turn re-flags it for the next turn.
	if !p.Gain(k, "duchy", 1) {
		t.Fatal("expected duchy gain to succeed")
	}
	MustCard("taskmaster").DurationEffect(p, o, k)
	if p.Actions != 3 || p.Coins != 3 {
		t.Fatalf("expected chained taskmaster repeat, actions=%d coins=%d", p.Actions, p.Coins)
	}
}

// Secluded Shrine (WatchGain): +$1 now, waits on the DurationMat; the
// first Treasure gain by the owner trashes up to 2 weakest hand cards
// and consumes the trigger.
func TestPlunderSecludedShrineWatchGainTrashesTwo(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"curse": 1, "estate": 1, "copper": 1}
	p.Cards = map[string]int{"curse": 1, "estate": 1, "copper": 1, "secluded_shrine": 1}
	MustCard("secluded_shrine").PlayAction(p, o, k)
	p.CardsInPlay = []string{"secluded_shrine"}
	if p.Coins != 1 || len(p.DurationMat) != 1 {
		t.Fatalf("expected +$1 and pending shrine, coins=%d mat=%v", p.Coins, p.DurationMat)
	}
	if !p.Gain(k, "silver", 1) {
		t.Fatal("expected silver gain to succeed")
	}
	if k.Trash["curse"] != 1 || k.Trash["estate"] != 1 || p.Hand["copper"] != 1 || totalInHand(p) != 1 {
		t.Fatalf("expected curse+estate trashed, trash=%v hand=%v", k.Trash, p.Hand)
	}
	if len(p.DurationMat) != 0 {
		t.Fatalf("expected shrine trigger consumed, mat=%v", p.DurationMat)
	}
	if !p.Gain(k, "gold", 1) {
		t.Fatal("expected gold gain to succeed")
	}
	if totalInHand(p) != 1 || p.Hand["copper"] != 1 {
		t.Fatalf("expected shrine to trigger only once, hand=%v", p.Hand)
	}
}

// Search (WatchGain pile-empty detection): a gain that leaves its
// Supply pile at 0 trashes the pending Search and gains a Loot, no
// matter who emptied the pile; gains that leave copies do nothing.
func TestPlunderSearchTriggersOnPileEmpty(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Cards["search"] = 1
	MustCard("search").PlayAction(p, o, k)
	p.CardsInPlay = []string{"search"}
	if p.Coins != 2 || len(p.DurationMat) != 1 {
		t.Fatalf("expected +$2 and pending search, coins=%d mat=%v", p.Coins, p.DurationMat)
	}
	if !p.Gain(k, "copper", 1) {
		t.Fatal("expected copper gain to succeed")
	}
	if plunderCountLoot(p) != 0 || len(p.DurationMat) != 1 {
		t.Fatalf("expected non-emptying gain not to trigger search, loot=%d mat=%v", plunderCountLoot(p), p.DurationMat)
	}
	if k.Supply["silver"] == nil {
		k.Supply["silver"] = &SupplyPile{CardID: "silver", Count: 1}
	} else {
		k.Supply["silver"].Count = 1
	}
	if !o.gainInternal(k, "silver", 1, p) {
		t.Fatal("expected opponent silver gain to succeed")
	}
	if plunderCountLoot(p) != 1 {
		t.Fatalf("expected 1 Loot from search trigger, loot=%d", plunderCountLoot(p))
	}
	if k.Trash["search"] != 1 || p.Cards["search"] != 0 || len(p.DurationMat) != 0 {
		t.Fatalf("expected search trashed on trigger, trash=%v cards[search]=%d mat=%v", k.Trash, p.Cards["search"], p.DurationMat)
	}
}

// Insignia (WatchGain, Loot): while in play this turn, each card the
// owner gains goes onto the top of their deck; gains by the opponent
// do not (self-only watch).
func TestPlunderInsigniaPutsGainedOnDeck(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "estate"}
	p.Cards["insignia"] = 1
	p.CardsInPlay = []string{"insignia"}
	if !p.Gain(k, "silver", 1) {
		t.Fatal("expected silver gain to succeed")
	}
	if len(p.Deck) == 0 || p.Deck[0] != "silver" {
		t.Fatalf("expected gained silver on top of deck, deck=%v discard=%v", p.Deck, p.Discard)
	}
	if p.Hand["silver"] != 0 || p.Cards["silver"] != 1 {
		t.Fatalf("expected silver owned but not in hand, hand=%v cards[silver]=%d", p.Hand, p.Cards["silver"])
	}
	if !o.gainInternal(k, "gold", 1, p) {
		t.Fatal("expected opponent gold gain to succeed")
	}
	if len(p.Deck) == 0 || p.Deck[0] != "silver" {
		t.Fatalf("expected opponent gain not to move p's deck, deck=%v", p.Deck)
	}
	found := false
	for _, id := range o.Discard {
		if id == "gold" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected opponent gold to stay in opponent discard, discard=%v", o.Discard)
	}
}

// Mining Road (WatchGain): the first Treasure gained this turn while
// it is in play is played immediately (moved out of discard into
// play), the Mining Road copy is consumed to the discard pile, and a
// second Treasure gain is not played.
func TestPlunderMiningRoadPlaysGainedTreasureOnce(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Cards["mining_road"] = 1
	p.CardsInPlay = []string{"mining_road"}
	if !p.Gain(k, "silver", 1) {
		t.Fatal("expected silver gain to succeed")
	}
	if p.Coins != 2 {
		t.Fatalf("expected gained silver played for +$2, coins=%d", p.Coins)
	}
	if countInPlay(p, "silver") != 1 || countInPlay(p, "mining_road") != 0 {
		t.Fatalf("expected silver in play and mining road consumed, inPlay=%v", p.CardsInPlay)
	}
	if p.Hand["silver"] != 0 {
		t.Fatalf("expected gained silver played out of hand, hand=%v", p.Hand)
	}
	if !p.Gain(k, "gold", 1) {
		t.Fatal("expected gold gain to succeed")
	}
	if p.Coins != 2 {
		t.Fatalf("expected mining road to play only one gained Treasure, coins=%d", p.Coins)
	}
	found := false
	for _, id := range p.Discard {
		if id == "gold" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected second gained gold to stay in discard, discard=%v", p.Discard)
	}
}

// --- Phase 6B: Plunder Traits (Wave 6) + HasCoinInText ---

var plunderTraitIDs = []string{
	"cheap", "cursed", "fated", "fawning", "friendly", "hasty",
	"inherited", "inspiring", "nearby", "patient", "pious",
	"reckless", "rich", "shy", "tireless",
}

// All 15 traits are registered as Trait-only $0 cards with no supply
// pile and no KingdomPileIDs slot. Only Cheap carries a cost mod
// (-1); only Cursed/Hasty/Nearby/Pious/Rich carry a TraitGainEffect;
// TraitBuyEffect is nil on all 15 (no trait text is buy-triggered).
// Phase 7B (Wave-7 lanes): Fated=TraitShuffle, Fawning=WatchGain,
// Friendly/Patient=TraitCleanupHand, Inspiring/Reckless=TraitPlay,
// Reckless/Tireless=TraitPostDraw, Shy=TraitTurnStartHand, and
// Patient+Hasty carry DurationEffect; Inherited is core setup
// (game.go) with no fields. Every other lane stays nil per trait.
func TestPlunderTraitsRegistered(t *testing.T) {
	if len(plunderTraitIDs) != 15 {
		t.Fatalf("expected 15 trait IDs, got %d", len(plunderTraitIDs))
	}
	withGain := map[string]bool{"cursed": true, "hasty": true, "nearby": true, "pious": true, "rich": true}
	withShuffle := map[string]bool{"fated": true}
	withWatchGain := map[string]bool{"fawning": true}
	withCleanupHand := map[string]bool{"friendly": true, "patient": true}
	withTurnStartHand := map[string]bool{"shy": true}
	withPostDraw := map[string]bool{"reckless": true, "tireless": true}
	withPlay := map[string]bool{"inspiring": true, "reckless": true}
	withDuration := map[string]bool{"hasty": true, "patient": true}
	for _, id := range plunderTraitIDs {
		if !IsCard(id) {
			t.Fatalf("trait %q not registered", id)
		}
		card := MustCard(id)
		if card.Cost != 0 || !card.HasType(CardTypeTrait) || len(card.Types.ToSlice()) != 1 {
			t.Fatalf("trait %q: cost=%d types=%v, want $0 Trait only", id, card.Cost, card.Types)
		}
		wantMod := 0
		if id == "cheap" {
			wantMod = -1
		}
		if card.TraitCostMod != wantMod {
			t.Fatalf("trait %q: TraitCostMod=%d, want %d", id, card.TraitCostMod, wantMod)
		}
		if (card.TraitGainEffect != nil) != withGain[id] {
			t.Fatalf("trait %q: TraitGainEffect set=%v, want %v", id, card.TraitGainEffect != nil, withGain[id])
		}
		if card.TraitBuyEffect != nil {
			t.Fatalf("trait %q: TraitBuyEffect must be nil (no buy-triggered trait)", id)
		}
		if (card.TraitShuffleEffect != nil) != withShuffle[id] {
			t.Fatalf("trait %q: TraitShuffleEffect set=%v, want %v", id, card.TraitShuffleEffect != nil, withShuffle[id])
		}
		if (card.WatchGainEffect != nil) != withWatchGain[id] {
			t.Fatalf("trait %q: WatchGainEffect set=%v, want %v", id, card.WatchGainEffect != nil, withWatchGain[id])
		}
		if (card.TraitCleanupHandEffect != nil) != withCleanupHand[id] {
			t.Fatalf("trait %q: TraitCleanupHandEffect set=%v, want %v", id, card.TraitCleanupHandEffect != nil, withCleanupHand[id])
		}
		if (card.TraitTurnStartHandEffect != nil) != withTurnStartHand[id] {
			t.Fatalf("trait %q: TraitTurnStartHandEffect set=%v, want %v", id, card.TraitTurnStartHandEffect != nil, withTurnStartHand[id])
		}
		if (card.TraitPostDrawEffect != nil) != withPostDraw[id] {
			t.Fatalf("trait %q: TraitPostDrawEffect set=%v, want %v", id, card.TraitPostDrawEffect != nil, withPostDraw[id])
		}
		if (card.TraitPlayEffect != nil) != withPlay[id] {
			t.Fatalf("trait %q: TraitPlayEffect set=%v, want %v", id, card.TraitPlayEffect != nil, withPlay[id])
		}
		if (card.DurationEffect != nil) != withDuration[id] {
			t.Fatalf("trait %q: DurationEffect set=%v, want %v", id, card.DurationEffect != nil, withDuration[id])
		}
	}
	// No supply piles (Kingdom.Initialize skips Trait cards)...
	k := NewKingdom(2)
	for _, id := range plunderTraitIDs {
		if _, present := k.Supply[id]; present {
			t.Fatalf("trait %q must not get a supply pile", id)
		}
	}
	// ...and no Kingdom selection slot.
	kingdomPileSet := map[string]bool{}
	for _, id := range KingdomPileIDs() {
		kingdomPileSet[id] = true
	}
	for _, id := range plunderTraitIDs {
		if kingdomPileSet[id] {
			t.Fatalf("trait %q must not appear in KingdomPileIDs", id)
		}
	}
	// Hasty's next-turn play rides on the trait card's DurationEffect.
	if MustCard("hasty").DurationEffect == nil {
		t.Fatal("hasty must carry a DurationEffect for its set-aside play")
	}
}

// Cheap: EffectiveCost is printed-1 and PurchasePhase charges the
// effective cost on a manually traited kingdom (Smithy $4 -> $3).
func TestPlunderTraitCheapEffectiveCostPurchase(t *testing.T) {
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p, o, k := newTestPlayers()
	k.Traits["smithy"] = "cheap"
	if got := k.EffectiveCost("smithy"); got != 3 {
		t.Fatalf("EffectiveCost(smithy) with Cheap=%d, want 3", got)
	}
	if got := k.EffectiveCost("village"); got != 3 {
		t.Fatalf("EffectiveCost(village) untraited=%d, want printed 3", got)
	}
	p.Priorities.BuyPriority = []CardCondition{{CardID: "smithy", Condition: always}}
	p.Buys = 1
	p.Coins = 2
	p.PurchasePhase(o, k)
	if p.Cards["smithy"] != 0 || p.Coins != 2 {
		t.Fatalf("2 coins must not buy a Cheap $3 Smithy: cards=%d coins=%d", p.Cards["smithy"], p.Coins)
	}
	p.Coins = 3
	p.PurchasePhase(o, k)
	if p.Cards["smithy"] != 1 || p.Coins != 0 {
		t.Fatalf("expected Smithy bought at effective $3: cards=%d coins=%d", p.Cards["smithy"], p.Coins)
	}
}

// Rich: each copy gained from the traited pile also gains a Silver.
func TestPlunderTraitRichGainsSilverPerCopy(t *testing.T) {
	p, _, k := newTestPlayers()
	k.Traits["smithy"] = "rich"
	if !p.Gain(k, "smithy", 2) {
		t.Fatal("expected smithy gain to succeed")
	}
	if p.Cards["smithy"] != 2 || p.Cards["silver"] != 2 {
		t.Fatalf("expected 2 Smithys + 2 Silvers from Rich, cards=%v", p.Cards)
	}
}

// Cursed: gaining from the traited pile also gains a Loot and a
// Curse (in that order; the nested gains' hooks are suppressed).
func TestPlunderTraitCursedGainsLootAndCurse(t *testing.T) {
	p, _, k := newTestPlayers()
	k.Traits["smithy"] = "cursed"
	if !p.Gain(k, "smithy", 1) {
		t.Fatal("expected smithy gain to succeed")
	}
	if p.Cards["smithy"] != 1 || plunderCountLoot(p) != 1 || p.Cards["curse"] != 1 {
		t.Fatalf("expected smithy+Loot+Curse, cards=%v loot=%d", p.Cards, plunderCountLoot(p))
	}
}

// Nearby: +1 Buy per copy gained from the traited pile.
func TestPlunderTraitNearbyBuyPerGain(t *testing.T) {
	p, _, k := newTestPlayers()
	k.Traits["smithy"] = "nearby"
	if !p.Gain(k, "smithy", 2) {
		t.Fatal("expected smithy gain to succeed")
	}
	if p.Buys != 2 {
		t.Fatalf("expected +2 Buys from Nearby (per copy), got %d", p.Buys)
	}
}

// Pious: gaining from the traited pile may trash a hand card —
// taken by default (beneficial-trash pick exists), refused under a
// MayPriority deny entry for "pious".
func TestPlunderTraitPiousMayDoGate(t *testing.T) {
	p, o, k := newTestPlayers()
	k.Traits["smithy"] = "pious"
	p.Hand = map[string]int{"estate": 1}
	p.Cards = map[string]int{"estate": 1}
	if !p.Gain(k, "smithy", 1) {
		t.Fatal("expected smithy gain to succeed")
	}
	_ = o
	if p.Hand["estate"] != 0 || k.Trash["estate"] != 1 {
		t.Fatalf("expected default Pious trash of estate: hand=%v trash=%v", p.Hand, k.Trash)
	}

	deny := func(_ *Player, _ *Player, _ *Kingdom) bool { return false }
	p2, _, k2 := newTestPlayers()
	k2.Traits["smithy"] = "pious"
	p2.Priorities.MayPriority = []CardCondition{{CardID: "pious", Condition: deny}}
	p2.Hand = map[string]int{"estate": 1}
	p2.Cards = map[string]int{"estate": 1}
	if !p2.Gain(k2, "smithy", 1) {
		t.Fatal("expected smithy gain to succeed")
	}
	if p2.Hand["estate"] != 1 || k2.Trash["estate"] != 0 {
		t.Fatalf("expected MayDo deny to keep estate: hand=%v trash=%v", p2.Hand, k2.Trash)
	}
}

// Hasty: the gained copy is set aside with a "hasty" DurationMat
// token; the trait card's DurationEffect (next Turn start) plays it
// free into CardsInPlay and consumes token and set-aside copy.
func TestPlunderTraitHastySetAsidePlaysNextTurn(t *testing.T) {
	p, o, k := newTestPlayers()
	k.Traits["smithy"] = "hasty"
	p.Deck = []string{"copper", "silver", "gold", "estate", "duchy"}
	if !p.Gain(k, "smithy", 1) {
		t.Fatal("expected smithy gain to succeed")
	}
	if p.Cards["smithy"] != 1 || len(p.SetAside) != 1 || p.SetAside[0] != "smithy" {
		t.Fatalf("expected gained smithy set aside, cards=%v setAside=%v discard=%v", p.Cards, p.SetAside, p.Discard)
	}
	if len(p.DurationMat) != 1 || p.DurationMat[0] != "hasty" {
		t.Fatalf("expected one hasty DurationMat token, got %v", p.DurationMat)
	}
	MustCard("hasty").DurationEffect(p, o, k)
	if len(p.SetAside) != 0 || len(p.DurationMat) != 0 {
		t.Fatalf("expected set-aside and token consumed, setAside=%v mat=%v", p.SetAside, p.DurationMat)
	}
	if countInPlay(p, "smithy") != 1 {
		t.Fatalf("expected hasty smithy played into CardsInPlay, inPlay=%v", p.CardsInPlay)
	}
	if totalInHand(p) != 3 || p.Actions != 0 {
		t.Fatalf("expected free Smithy play (+3 Cards, no Action): hand=%v actions=%d", p.Hand, p.Actions)
	}
	// A second firing with no token pending is a no-op.
	MustCard("hasty").DurationEffect(p, o, k)
	if totalInHand(p) != 3 || countInPlay(p, "smithy") != 1 {
		t.Fatalf("expected second hasty DurationEffect no-op: hand=%v inPlay=%v", p.Hand, p.CardsInPlay)
	}
}

// Fated (TraitShuffleEffect): a shuffle with Fated copies in the
// merged deck puts one copy on top of the shuffled deck (the
// Wave-7 shuffle step fires once per distinct traited pile).
func TestPlunderTraitFatedShuffleMovesToTop(t *testing.T) {
	p, _, k := newTestPlayers()
	k.Traits["smithy"] = "fated"
	p.lastKingdom = k
	p.Deck = []string{"copper", "estate"}
	p.Discard = []string{"smithy", "copper", "smithy", "duchy"}
	p.shuffle()
	if len(p.Deck) != 6 || len(p.Deck) == 0 || p.Deck[0] != "smithy" || countID(p.Deck, "smithy") != 2 {
		t.Fatalf("expected one smithy on top after shuffle, deck=%v", p.Deck)
	}
}

// Fawning (WatchGainEffect via the trait watcher zone): gaining a
// Province gains a copy of the Fawning-traited pile (mandatory);
// other gains do not.
func TestPlunderTraitFawningGainsOnProvince(t *testing.T) {
	p, _, k := newTestPlayers()
	k.Traits["smithy"] = "fawning"
	if !p.Gain(k, "silver", 1) {
		t.Fatal("expected silver gain to succeed")
	}
	if p.Cards["smithy"] != 0 {
		t.Fatalf("non-Province gain must not trigger fawning, cards=%v", p.Cards)
	}
	if !p.Gain(k, "province", 1) {
		t.Fatal("expected province gain to succeed")
	}
	if p.Cards["province"] != 1 || p.Cards["smithy"] != 1 {
		t.Fatalf("expected province + fawning smithy, cards=%v", p.Cards)
	}
	if !p.Gain(k, "province", 1) {
		t.Fatal("expected second province gain to succeed")
	}
	if p.Cards["smithy"] != 2 {
		t.Fatalf("expected second fawning smithy, cards=%v", p.Cards)
	}
}

// Friendly (TraitCleanupHandEffect): at cleanup, one hand copy is
// discarded and a Friendly copy gained — once per turn even with
// two copies in hand (LandmarkTokens marker), and the gain does
// not pollute the next turn's GainedThisTurn.
func TestPlunderTraitFriendlyOncePerTurnCleanup(t *testing.T) {
	p, o, k := newTestPlayers()
	k.Traits["smithy"] = "friendly"
	p.TurnNumber = 3
	p.Hand = map[string]int{"smithy": 2, "copper": 1}
	p.Cards = map[string]int{"smithy": 2, "copper": 1}
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	smithyPileBefore := k.Supply["smithy"].Count
	p.cleanup(o, k)
	if LandmarkTokenCount(p, "friendly:3") != 1 {
		t.Fatalf("expected friendly:3 turn marker set once, tokens=%v", p.LandmarkTokens)
	}
	// 2 hand smithies + 1 gained smithy all end in discard; the
	// hand is the 5 drawn coppers.
	if countID(p.Discard, "smithy") != 3 || countID(p.Discard, "copper") != 1 {
		t.Fatalf("expected 3 smithy + 1 copper in discard, discard=%v", p.Discard)
	}
	if p.Cards["smithy"] != 3 || k.Supply["smithy"].Count != smithyPileBefore-1 {
		t.Fatalf("expected one smithy gained (cards=%d supply=%d)", p.Cards["smithy"], k.Supply["smithy"].Count)
	}
	if totalInHand(p) != 5 || p.Hand["smithy"] != 0 {
		t.Fatalf("expected drawn 5-card hand, hand=%v", p.Hand)
	}
	if len(p.GainedThisTurn) != 0 {
		t.Fatalf("friendly gain must not pollute next turn tracking, gained=%v", p.GainedThisTurn)
	}
}

// Patient (TraitCleanupHandEffect + DurationEffect): the traited
// hand copy is set aside at cleanup (surviving the hand discard
// with a "patient" mat token) and played free at the next turn
// start by the trait card's DurationEffect.
func TestPlunderTraitPatientSetAsidePlaysNextTurn(t *testing.T) {
	p, o, k := newTestPlayers()
	k.Traits["smithy"] = "patient"
	p.Hand = map[string]int{"smithy": 1, "copper": 1}
	p.Cards = map[string]int{"smithy": 1, "copper": 1}
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	p.cleanup(o, k)
	if len(p.SetAside) != 1 || p.SetAside[0] != "smithy" {
		t.Fatalf("expected smithy set aside at cleanup, setAside=%v discard=%v", p.SetAside, p.Discard)
	}
	if len(p.DurationMat) != 1 || p.DurationMat[0] != "patient" {
		t.Fatalf("expected one patient token, mat=%v", p.DurationMat)
	}
	if countID(p.Discard, "smithy") != 0 || totalInHand(p) != 5 {
		t.Fatalf("expected smithy survived cleanup discard, discard=%v hand=%v", p.Discard, p.Hand)
	}
	MustCard("patient").DurationEffect(p, o, k)
	if len(p.SetAside) != 0 || len(p.DurationMat) != 0 {
		t.Fatalf("expected set-aside and token consumed, setAside=%v mat=%v", p.SetAside, p.DurationMat)
	}
	// Cleanup leaves Actions=1 for the next turn; the free
	// Patient play consumes none (Smithy grants none either).
	if countInPlay(p, "smithy") != 1 || totalInHand(p) != 8 || p.Actions != 1 {
		t.Fatalf("expected smithy played free (+3 Cards, no Action): inPlay=%v hand=%v actions=%d", p.CardsInPlay, p.Hand, p.Actions)
	}
	// A second firing (later snapshot entry) is a no-op.
	MustCard("patient").DurationEffect(p, o, k)
	if totalInHand(p) != 8 || countInPlay(p, "smithy") != 1 {
		t.Fatalf("expected second patient DurationEffect no-op: hand=%v inPlay=%v", p.Hand, p.CardsInPlay)
	}
}

// Inspiring (TraitPlayEffect): after the traited card resolves, a
// hand Action with no copy in play is played free; a same-name
// copy in hand is NOT eligible (the played copy is in play).
func TestPlunderTraitInspiringFreePlay(t *testing.T) {
	p, o, k := newTestPlayers()
	k.Traits["smithy"] = "inspiring"
	p.Hand = map[string]int{"smithy": 1, "village": 1}
	p.Cards = map[string]int{"smithy": 1, "village": 1}
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	p.Actions = 1
	if !p.PlayActionFromHand("smithy", o, k) {
		t.Fatal("expected smithy play to succeed")
	}
	if countInPlay(p, "smithy") != 1 || countInPlay(p, "village") != 1 {
		t.Fatalf("expected inspiring village played free, inPlay=%v", p.CardsInPlay)
	}
	if p.Hand["village"] != 0 || p.Hand["smithy"] != 0 || totalInHand(p) != 4 {
		t.Fatalf("expected village out of hand and draws landed, hand=%v", p.Hand)
	}
	if p.Actions != 2 {
		t.Fatalf("expected free village (+2 Actions, none consumed), actions=%d", p.Actions)
	}

	// Same-name exclusion: the remaining smithy copy stays in hand.
	p2, o2, k2 := newTestPlayers()
	k2.Traits["smithy"] = "inspiring"
	p2.Hand = map[string]int{"smithy": 2}
	p2.Cards = map[string]int{"smithy": 2}
	p2.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	p2.Actions = 1
	if !p2.PlayActionFromHand("smithy", o2, k2) {
		t.Fatal("expected smithy play to succeed")
	}
	if p2.Hand["smithy"] != 1 || countInPlay(p2, "smithy") != 1 || totalInHand(p2) != 4 {
		t.Fatalf("expected same-name copy kept in hand: hand=%v inPlay=%v", p2.Hand, p2.CardsInPlay)
	}
}

// Reckless (TraitPlayEffect + TraitPostDrawEffect): the played
// card's instructions resolve twice (still one card played), and
// the copy discarded from play at cleanup returns to its pile
// (ownership lost, supply count restored).
func TestPlunderTraitRecklessReplaysAndReturns(t *testing.T) {
	p, o, k := newTestPlayers()
	k.Traits["smithy"] = "reckless"
	p.Hand = map[string]int{"smithy": 1}
	p.Cards = map[string]int{"smithy": 1}
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	p.Actions = 1
	if !p.PlayActionFromHand("smithy", o, k) {
		t.Fatal("expected smithy play to succeed")
	}
	if totalInHand(p) != 6 || countInPlay(p, "smithy") != 1 || p.Actions != 0 {
		t.Fatalf("expected smithy instructions twice (6 cards, 1 played): hand=%v inPlay=%v actions=%d", p.Hand, p.CardsInPlay, p.Actions)
	}

	p2, o2, k2 := newTestPlayers()
	k2.Traits["smithy"] = "reckless"
	p2.Cards = map[string]int{"smithy": 1, "copper": 1}
	p2.CardsInPlay = []string{"smithy", "copper"}
	p2.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	pileBefore := k2.Supply["smithy"].Count
	p2.cleanup(o2, k2)
	if countID(p2.Discard, "smithy") != 0 || countID(p2.Discard, "copper") != 1 {
		t.Fatalf("expected smithy returned not discarded, discard=%v", p2.Discard)
	}
	if p2.Cards["smithy"] != 0 || k2.Supply["smithy"].Count != pileBefore+1 {
		t.Fatalf("expected smithy back in pile: cards=%d supply=%d (before %d)", p2.Cards["smithy"], k2.Supply["smithy"].Count, pileBefore)
	}
	if totalInHand(p2) != 5 || p2.Hand["smithy"] != 0 {
		t.Fatalf("expected drawn 5-card hand without smithy, hand=%v", p2.Hand)
	}
}

// Shy (TraitTurnStartHandEffect): discarding one Shy hand copy
// draws 2 — once per turn (LandmarkTokens marker), again next turn.
func TestPlunderTraitShyOncePerTurn(t *testing.T) {
	p, o, k := newTestPlayers()
	k.Traits["smithy"] = "shy"
	p.TurnNumber = 1
	p.Hand = map[string]int{"smithy": 2}
	p.Cards = map[string]int{"smithy": 2}
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	fn := MustCard("shy").TraitTurnStartHandEffect
	if fn == nil {
		t.Fatal("shy must carry TraitTurnStartHandEffect")
	}
	fn(p, o, k, "smithy")
	if p.Hand["smithy"] != 1 || totalInHand(p) != 3 || countID(p.Discard, "smithy") != 1 {
		t.Fatalf("expected one shy discard + draw 2: hand=%v discard=%v", p.Hand, p.Discard)
	}
	if LandmarkTokenCount(p, "shy:1") != 1 {
		t.Fatalf("expected shy:1 marker set, tokens=%v", p.LandmarkTokens)
	}
	fn(p, o, k, "smithy") // same turn: marker blocks
	if p.Hand["smithy"] != 1 || totalInHand(p) != 3 || countID(p.Discard, "smithy") != 1 {
		t.Fatalf("expected shy once per turn: hand=%v discard=%v", p.Hand, p.Discard)
	}
	p.TurnNumber = 2
	fn(p, o, k, "smithy") // next turn: fires again
	if p.Hand["smithy"] != 0 || totalInHand(p) != 4 || countID(p.Discard, "smithy") != 2 {
		t.Fatalf("expected shy fires again next turn: hand=%v discard=%v", p.Hand, p.Discard)
	}
}

// Tireless (TraitPostDrawEffect): a Tireless copy discarded from
// play is put on top of the deck AFTER the cleanup draw (the new
// hand is already drawn; the card is not in it).
func TestPlunderTraitTirelessTopdecksAfterDraw(t *testing.T) {
	p, o, k := newTestPlayers()
	k.Traits["smithy"] = "tireless"
	p.Cards = map[string]int{"smithy": 1, "copper": 1}
	p.CardsInPlay = []string{"smithy", "copper"}
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper", "copper"}
	p.cleanup(o, k)
	if len(p.Deck) == 0 || p.Deck[0] != "smithy" {
		t.Fatalf("expected tireless smithy on deck top after draw, deck=%v", p.Deck)
	}
	if totalInHand(p) != 5 || p.Hand["smithy"] != 0 {
		t.Fatalf("expected drawn hand without smithy, hand=%v", p.Hand)
	}
	if countID(p.Discard, "smithy") != 0 || countID(p.Discard, "copper") != 1 || p.Cards["smithy"] != 1 {
		t.Fatalf("expected smithy topdecked (owned), copper discarded: discard=%v cards=%v", p.Discard, p.Cards)
	}
}

// HasCoinInText pins the module-verified list (34): every Plunder
// Kingdom/Loot card whose text.en has a +$ amount or a worth-$
// value, and no other Plunder card.
func TestPlunderHasCoinInTextList(t *testing.T) {
	kingdomIDs := []string{
		"cabin_boy", "crew", "cutthroat", "enlarge", "first_mate", "flagship",
		"fortune_hunter", "frigate", "grotto", "harbor_village", "landing_party",
		"longship", "mapmaker", "maroon", "mining_road", "pilgrim",
		"quartermaster", "search", "secluded_shrine", "shaman", "siren",
		"stowaway", "swamp_shacks", "taskmaster", "trickster", "wealthy_village",
		"abundance", "buried_treasure", "cage", "crucible", "figurine",
		"gondola", "jewelled_egg", "kings_cache", "pendant", "pickaxe", "rope",
		"sack_of_loot", "silver_mine", "tools",
	}
	wantTrue := map[string]bool{}
	for _, id := range []string{
		"cabin_boy", "flagship", "fortune_hunter", "frigate", "harbor_village",
		"mining_road", "search", "secluded_shrine", "shaman", "taskmaster",
		"abundance", "buried_treasure", "crucible", "figurine", "gondola",
		"jewelled_egg", "pendant", "pickaxe", "rope", "sack_of_loot",
		"amphora", "doubloons", "endless_chalice", "figurehead", "hammer",
		"insignia", "jewels", "orb", "prize_goat", "puzzle_box", "sextant",
		"shield", "staff", "sword",
	} {
		wantTrue[id] = true
	}
	if len(wantTrue) != 34 {
		t.Fatalf("test fixture: wantTrue has %d entries, want 34", len(wantTrue))
	}
	all := append(append([]string(nil), kingdomIDs...), plunderLootIDs...)
	if len(all) != 55 {
		t.Fatalf("test fixture: %d kingdom+loot cards, want 55", len(all))
	}
	count := 0
	for _, id := range all {
		got := MustCard(id).HasCoinInText
		if got != wantTrue[id] {
			t.Fatalf("HasCoinInText(%q)=%v, want %v (module text.en coin check)", id, got, wantTrue[id])
		}
		if got {
			count++
		}
	}
	if count != 34 {
		t.Fatalf("HasCoinInText count=%d, want 34", count)
	}
}

// Capitalism sample: a HasCoinInText Action (Flagship, +$2) stays in
// hand without the project and plays as a Treasure with it — coins
// from its own effect, hand -> play, no Action consumed.
func TestPlunderCapitalismPlaysFlagshipAsTreasure(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand = map[string]int{"flagship": 1}
	p.Cards = map[string]int{"flagship": 1}
	p.PlayTreasures(o, k)
	if p.Hand["flagship"] != 1 || p.Coins != 0 {
		t.Fatalf("without Capitalism flagship must stay in hand: hand=%v coins=%d", p.Hand, p.Coins)
	}
	p.Projects = []string{"capitalism"}
	p.PlayTreasures(o, k)
	if p.Coins != 2 {
		t.Fatalf("expected Flagship +$2 via Capitalism, coins=%d", p.Coins)
	}
	if p.Hand["flagship"] != 0 || countInPlay(p, "flagship") != 1 {
		t.Fatalf("expected flagship hand->play: hand=%v inPlay=%v", p.Hand, p.CardsInPlay)
	}
	if p.Actions != 0 {
		t.Fatalf("Capitalism play must consume no Action, actions=%d", p.Actions)
	}
}
