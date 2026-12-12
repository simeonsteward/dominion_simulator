package core

import "testing"

// nocturnePresetDecks pins a kingdom's Boon/Hex decks (and marks them
// initialized so ensureBoonHexDecks does not refill them from the globals).
func nocturnePresetDecks(k *Kingdom, boons, hexes []string) {
	k.Boons = boons
	k.boonDeckOK = true
	k.Hexes = hexes
	k.hexDeckOK = true
}

func nocturneInPlayCount(p *Player, id string) int {
	return countInPlay(p, id)
}

func nocturneInDurationMat(p *Player, id string) bool {
	for _, x := range p.DurationMat {
		if x == id {
			return true
		}
	}
	return false
}

// Fate: Bard gives +$2 and receives a Boon drawn from the real Boon deck.
// With The Mountain's Gift on top, the Boon gains a Silver from supply.
func TestNocturneBardFateBoon(t *testing.T) {
	p, o, k := newTestPlayers()
	nocturnePresetDecks(k, []string{"the_mountains_gift"}, nil)
	if !MustCard("bard").HasType(CardTypeFate) {
		t.Fatal("bard should be a Fate card")
	}
	silverBefore := k.Supply["silver"].Count
	MustCard("bard").PlayAction(p, o, k)
	if p.Coins != 2 {
		t.Fatalf("expected +2 coins from Bard, got %d", p.Coins)
	}
	if p.Cards["silver"] != 1 {
		t.Fatalf("expected Mountain's Gift Boon to gain a Silver, silver=%d", p.Cards["silver"])
	}
	if k.Supply["silver"].Count != silverBefore-1 {
		t.Fatalf("expected silver supply decremented, got %d want %d", k.Supply["silver"].Count, silverBefore-1)
	}
	if len(k.Boons) != 0 {
		t.Fatalf("expected Boon deck popped empty, boons=%v", k.Boons)
	}
}

// Doom: Skulk gives +1 Buy and each other player receives the next Hex.
// With Fear on top and 5 cards in hand, the opponent discards their
// cheapest Action/Treasure (Copper).
func TestNocturneSkulkDoomHex(t *testing.T) {
	p, o, k := newTestPlayers()
	nocturnePresetDecks(k, nil, []string{"fear"})
	if !MustCard("skulk").HasType(CardTypeDoom) || !MustCard("skulk").HasType(CardTypeAttack) {
		t.Fatal("skulk should be Doom+Attack")
	}
	o.Hand = map[string]int{"copper": 1, "silver": 1, "gold": 1, "estate": 1, "smithy": 1}
	o.Deck = []string{"silver"}
	MustCard("skulk").PlayAction(p, o, k)
	if p.Buys != 1 {
		t.Fatalf("expected +1 Buy from Skulk, got %d", p.Buys)
	}
	if totalInHand(o) != 4 || o.Hand["copper"] != 0 {
		t.Fatalf("expected Fear Hex to make opponent discard their Copper (4 cards), got hand=%v", o.Hand)
	}
	if len(k.Hexes) != 0 {
		t.Fatalf("expected Hex deck popped empty, hexes=%v", k.Hexes)
	}
}

// DrawHex pops the next Hex ID, and nocturneHex applies that Hex's effect
// (Greed: gain a Copper onto the deck).
func TestNocturneDrawHexAppliesHex(t *testing.T) {
	p, o, k := newTestPlayers()
	nocturnePresetDecks(k, nil, []string{"greed"})
	id, ok := DrawHex(p, k)
	if !ok || id != "greed" {
		t.Fatalf("DrawHex = %q,%v want greed,true", id, ok)
	}
	if len(k.Hexes) != 0 {
		t.Fatalf("expected Hex deck empty after pop, hexes=%v", k.Hexes)
	}
	k.Hexes = []string{"greed"}
	nocturneHex(o, p, k)
	if len(o.Deck) != 1 || o.Deck[0] != "copper" {
		t.Fatalf("expected Greed to put a Copper on top of opponent deck, deck=%v", o.Deck)
	}
	if o.Cards["copper"] != 1 {
		t.Fatalf("expected opponent to own the gained Copper, cards=%v", o.Cards)
	}
}

// Heirloom treasure: Cursed Gold is worth $3 when played and gains a real
// Curse from supply (via PlayTreasureFull with kingdom context).
func TestNocturneCursedGoldTreasureValue(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["cursed_gold"] = 1
	p.Cards["cursed_gold"] = 1
	if !MustCard("cursed_gold").HasType(CardTypeHeirloom) {
		t.Fatal("cursed_gold should be an Heirloom")
	}
	curseBefore := k.Supply["curse"].Count
	if !p.playTreasureFromHand("cursed_gold", 1, o, k) {
		t.Fatal("expected to play cursed_gold")
	}
	if p.Coins != 3 {
		t.Fatalf("expected Cursed Gold to be worth 3, got %d", p.Coins)
	}
	if p.Cards["curse"] != 1 {
		t.Fatalf("expected played Cursed Gold to gain a Curse, got %d", p.Cards["curse"])
	}
	if k.Supply["curse"].Count != curseBefore-1 {
		t.Fatalf("expected curse supply decremented, got %d want %d", k.Supply["curse"].Count, curseBefore-1)
	}
}

// Faithful Hound (wiki-exact on play): +2 Cards, like Moat.
func TestNocturneFaithfulHoundDrawsTwo(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "silver", "gold", "estate"}
	if !MustCard("faithful_hound").HasType(CardTypeReaction) {
		t.Fatal("faithful_hound should be a Reaction")
	}
	MustCard("faithful_hound").PlayAction(p, o, k)
	if totalInHand(p) != 2 {
		t.Fatalf("expected Faithful Hound PlayAction to draw 2, got %d in hand", totalInHand(p))
	}
}

// Faithful Hound Reaction: discarding it from hand (OnDiscardEffect)
// topdecks it instead of leaving it in the discard pile.
func TestNocturneFaithfulHoundOnDiscardTopdecks(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Hand["faithful_hound"] = 1
	p.Cards["faithful_hound"] = 1
	p.Deck = []string{"silver"}
	if p.DiscardCardFromHand("faithful_hound", 1) != true {
		t.Fatal("expected to discard faithful_hound")
	}
	if p.Hand["faithful_hound"] != 0 {
		t.Fatalf("expected hound out of hand, hand=%v", p.Hand)
	}
	if len(p.Deck) == 0 || p.Deck[0] != "faithful_hound" {
		t.Fatalf("expected hound on top of deck after discard, deck=%v", p.Deck)
	}
	if p.Cards["faithful_hound"] != 1 {
		t.Fatalf("expected hound still owned, cards=%v", p.Cards)
	}
	for _, id := range p.Discard {
		if id == "faithful_hound" {
			t.Fatalf("expected hound not left in discard pile, discard=%v", p.Discard)
		}
	}
}

// Shepherd (wiki-exact): +1 Action; discard Victory cards for +2 Cards each.
func TestNocturneShepherdDiscardsVictoryForDraw(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "silver", "gold", "copper"}
	p.Hand = map[string]int{"estate": 2, "copper": 1}
	MustCard("shepherd").PlayAction(p, o, k)
	if p.Actions != 1 {
		t.Fatalf("expected +1 Action from Shepherd, got %d", p.Actions)
	}
	// 2 Estates discarded -> draw 4. Hand: 1 copper kept + 4 drawn = 5.
	if totalInHand(p) != 5 || p.Hand["estate"] != 0 {
		t.Fatalf("expected 5 cards in hand with Estates discarded, got hand=%v", p.Hand)
	}
}

// Necromancer plays a Zombie from the trash approximatively: with a Zombie
// Mason in trash it trashes the top deck card and gains up to $1 more.
func TestNocturneNecromancerPlaysZombieMasonFromTrash(t *testing.T) {
	p, o, k := newTestPlayers()
	k.Trash["zombie_mason"] = 1
	p.Deck = []string{"estate", "copper"}
	p.Hand = map[string]int{}
	MustCard("necromancer").PlayAction(p, o, k)
	if k.Trash["estate"] != 1 {
		t.Fatalf("expected Zombie Mason to trash top card (estate), trash=%v", k.Trash)
	}
	// Estate costs $2, so gain up to $3: Silver via buy priorities.
	if p.Cards["silver"] != 1 {
		t.Fatalf("expected Zombie Mason to gain a Silver, silver=%d", p.Cards["silver"])
	}
	if k.Trash["zombie_mason"] != 1 {
		t.Fatalf("expected zombie to stay in trash after being played, trash=%v", k.Trash)
	}
}

// Pure Night cards have no Action type: not playable via PlayActionFromHand,
// playable via PlayNightFromHand (consuming no Action) and via the
// NightPhase ActionPlayPriority fallback. Ghost Town's next-turn part
// lives on DurationMat and fires in DurationEffect. Werewolf, the sole
// Action-Night hybrid, keeps both types.
func TestNocturnePureNightNotActionPlayableButNightPlayable(t *testing.T) {
	if !MustCard("werewolf").HasType(CardTypeAction) || !MustCard("werewolf").HasType(CardTypeNight) {
		t.Fatal("werewolf should keep Action+Night (hybrid)")
	}
	p, o, k := newTestPlayers()
	gt := MustCard("ghost_town")
	if gt.HasType(CardTypeAction) || !gt.HasType(CardTypeNight) {
		t.Fatalf("ghost_town should be pure Night, types=%v", gt.Types)
	}
	p.Hand["ghost_town"] = 1
	p.Cards["ghost_town"] = 1
	p.Actions = 1
	p.Deck = []string{"copper"}
	if p.PlayActionFromHand("ghost_town", o, k) {
		t.Fatal("pure Night card must not be playable via PlayActionFromHand")
	}
	if p.Hand["ghost_town"] != 1 || p.Actions != 1 {
		t.Fatalf("rejected action play must not touch hand/Actions, hand=%v actions=%d", p.Hand, p.Actions)
	}
	if !p.PlayNightFromHand("ghost_town", o, k) {
		t.Fatal("expected PlayNightFromHand(ghost_town) to succeed")
	}
	if p.Actions != 1 {
		t.Fatalf("Night play must consume no Action, actions=%d", p.Actions)
	}
	if nocturneInPlayCount(p, "ghost_town") != 1 {
		t.Fatalf("expected ghost_town in play, CardsInPlay=%v", p.CardsInPlay)
	}
	if !nocturneInDurationMat(p, "ghost_town") {
		t.Fatalf("expected ghost_town on DurationMat, DurationMat=%v", p.DurationMat)
	}
	// Next-turn part fires from DurationEffect and removes the mat entry.
	MustCard("ghost_town").DurationEffect(p, o, k)
	if nocturneInDurationMat(p, "ghost_town") {
		t.Fatalf("expected ghost_town removed from DurationMat, DurationMat=%v", p.DurationMat)
	}
	if p.Hand["copper"] != 1 || p.Actions != 2 {
		t.Fatalf("expected Ghost Town DurationEffect +1 Card/+1 Action, hand=%v actions=%d", p.Hand, p.Actions)
	}
	// NightPhase fallback: listed only in ActionPlayPriority (no explicit
	// NightPlayPriority) still plays at Night.
	p2, o2, k2 := newTestPlayers()
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p2.Priorities = &PlayerPriorities{
		Name:               "p2",
		ActionPlayPriority: []CardCondition{{CardID: "ghost_town", Condition: always}},
	}
	p2.Hand["ghost_town"] = 1
	p2.Cards["ghost_town"] = 1
	p2.NightPhase(o2, k2)
	if nocturneInPlayCount(p2, "ghost_town") != 1 {
		t.Fatalf("expected NightPhase fallback to play ghost_town, CardsInPlay=%v", p2.CardsInPlay)
	}
}

// Guardian sits on DurationMat after being played at Night, so
// AttackBlocked(defender) is true; its DurationEffect removes the mat
// entry (the +$1 coin is on NextTurnCoins, applied by Turn).
func TestNocturneGuardianBlocksAttacks(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["guardian"] = 1
	p.Cards["guardian"] = 1
	if AttackBlocked(p) {
		t.Fatal("guardian in hand must not block attacks")
	}
	if !p.PlayNightFromHand("guardian", o, k) {
		t.Fatal("expected PlayNightFromHand(guardian) to succeed")
	}
	if !nocturneInDurationMat(p, "guardian") {
		t.Fatalf("expected guardian on DurationMat, DurationMat=%v", p.DurationMat)
	}
	if !AttackBlocked(p) {
		t.Fatal("expected guardian on DurationMat to block attacks")
	}
	if p.NextTurnCoins != 1 {
		t.Fatalf("expected guardian next-turn coin queued, NextTurnCoins=%d", p.NextTurnCoins)
	}
	MustCard("guardian").DurationEffect(p, o, k)
	if nocturneInDurationMat(p, "guardian") {
		t.Fatalf("expected guardian removed from DurationMat, DurationMat=%v", p.DurationMat)
	}
	p.Cleanup()
	if AttackBlocked(p) {
		t.Fatal("expected attacks unblocked after guardian duration ended and cleanup")
	}
}

// Vampire (pure Night): opponent receives the drawn Hex, owner gains a
// card up to $5, and the exchange approximation nets a Bat in discard
// with the Vampire ownership decremented and Bat supply decremented.
func TestNocturneVampireExchangesForBat(t *testing.T) {
	p, o, k := newTestPlayers()
	nocturnePresetDecks(k, nil, []string{"greed"})
	if MustCard("vampire").HasType(CardTypeAction) {
		t.Fatal("vampire should be pure Night (no Action)")
	}
	p.Hand["vampire"] = 1
	p.Cards["vampire"] = 1
	batBefore := k.Supply["bat"].Count
	MustCard("vampire").PlayAction(p, o, k)
	if len(o.Deck) == 0 || o.Deck[0] != "copper" {
		t.Fatalf("expected opponent to receive Greed Hex (Copper on deck), deck=%v", o.Deck)
	}
	if p.Cards["bat"] != 1 {
		t.Fatalf("expected exchange to gain a Bat, bat=%d", p.Cards["bat"])
	}
	if p.Cards["vampire"] != 0 {
		t.Fatalf("expected vampire ownership decremented by exchange, vampire=%d", p.Cards["vampire"])
	}
	if k.Supply["bat"].Count != batBefore-1 {
		t.Fatalf("expected bat supply decremented, got %d want %d", k.Supply["bat"].Count, batBefore-1)
	}
}

// Magic Lamp: with 5 distinct singleton cards in play plus the Lamp
// itself (6 counting this), playing it trashes it and gains 3 Wishes
// to hand.
func TestNocturneMagicLampTrashesForWishes(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"copper", "silver", "gold", "estate", "smithy"}
	p.Hand["magic_lamp"] = 1
	p.Cards["magic_lamp"] = 1
	if !p.playTreasureFromHand("magic_lamp", 1, o, k) {
		t.Fatal("expected to play magic_lamp")
	}
	if p.Coins != 1 {
		t.Fatalf("expected Magic Lamp worth 1, got %d", p.Coins)
	}
	if k.Trash["magic_lamp"] != 1 || p.Cards["magic_lamp"] != 0 {
		t.Fatalf("expected lamp trashed, trash=%v cards=%v", k.Trash, p.Cards["magic_lamp"])
	}
	if p.Hand["magic_lamp"] != 0 {
		t.Fatalf("expected lamp out of hand, hand=%v", p.Hand)
	}
	if p.Hand["wish"] != 3 || p.Cards["wish"] != 3 {
		t.Fatalf("expected 3 Wishes gained to hand, hand=%v cards wish=%d", p.Hand, p.Cards["wish"])
	}
}

// Crypt roundtrip on the SetAside zone: in-play Treasures move to SetAside
// (Cards ownership unchanged, Exile untouched), one returns to hand per
// DurationEffect firing, and the DurationMat entry is removed once no
// Treasure remains set aside.
func TestNocturneCryptSetAsideRoundtrip(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"copper", "smithy", "silver", "gold"}
	for _, id := range []string{"copper", "silver", "gold", "smithy"} {
		p.Cards[id] = 1
	}
	// A genuinely exiled Treasure must NOT be returned by Crypt anymore
	// (the old Exile scratch-storage collision is gone).
	p.Exile = []string{"gold"}
	p.Cards["gold"] = 2
	p.Hand["crypt"] = 1
	p.Cards["crypt"] = 1
	if !p.PlayNightFromHand("crypt", o, k) {
		t.Fatal("expected PlayNightFromHand(crypt) to succeed")
	}
	// smithy (non-Treasure) stays in play; crypt appended by the night play.
	if len(p.CardsInPlay) != 2 || p.CardsInPlay[0] != "smithy" || p.CardsInPlay[1] != "crypt" {
		t.Fatalf("expected smithy+crypt in play after Crypt, CardsInPlay=%v", p.CardsInPlay)
	}
	if len(p.SetAside) != 3 || p.SetAside[0] != "copper" || p.SetAside[1] != "silver" || p.SetAside[2] != "gold" {
		t.Fatalf("expected copper,silver,gold set aside in play order, SetAside=%v", p.SetAside)
	}
	if p.Cards["copper"] != 1 || p.Cards["silver"] != 1 || p.Cards["gold"] != 2 {
		t.Fatalf("expected Cards ownership unchanged by set-aside, cards=%v", p.Cards)
	}
	if len(p.Exile) != 1 || p.Exile[0] != "gold" {
		t.Fatalf("expected genuinely exiled gold untouched, Exile=%v", p.Exile)
	}
	if !nocturneInDurationMat(p, "crypt") {
		t.Fatalf("expected crypt on DurationMat, DurationMat=%v", p.DurationMat)
	}
	// One Treasure per turn, in the order they were set aside.
	MustCard("crypt").DurationEffect(p, o, k)
	if p.Hand["copper"] != 1 || len(p.SetAside) != 2 || p.SetAside[0] != "silver" {
		t.Fatalf("expected copper returned first, hand=%v SetAside=%v", p.Hand, p.SetAside)
	}
	if !nocturneInDurationMat(p, "crypt") {
		t.Fatalf("expected crypt still on DurationMat with treasures remaining, DurationMat=%v", p.DurationMat)
	}
	MustCard("crypt").DurationEffect(p, o, k)
	if p.Hand["silver"] != 1 || len(p.SetAside) != 1 || p.SetAside[0] != "gold" {
		t.Fatalf("expected silver returned second, hand=%v SetAside=%v", p.Hand, p.SetAside)
	}
	MustCard("crypt").DurationEffect(p, o, k)
	if p.Hand["gold"] != 1 || len(p.SetAside) != 0 {
		t.Fatalf("expected gold returned last, hand=%v SetAside=%v", p.Hand, p.SetAside)
	}
	if nocturneInDurationMat(p, "crypt") {
		t.Fatalf("expected crypt removed from DurationMat once no treasures remain, DurationMat=%v", p.DurationMat)
	}
	if len(p.Exile) != 1 || p.Exile[0] != "gold" {
		t.Fatalf("expected genuinely exiled gold still untouched after roundtrip, Exile=%v", p.Exile)
	}
}

// Ghost on SetAside+DurationMat: the deck reveal discards non-Actions, sets
// the first Action aside (Cards ownership unchanged), and DurationEffect
// plays it twice from SetAside as ONE CardsInPlay copy and clears the mat
// entry.
func TestNocturneGhostSetAsideReplayTwice(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["ghost"] = 1
	p.Cards["ghost"] = 1
	p.Cards["festival"] = 1
	p.Deck = []string{"copper", "festival", "estate"}
	if !p.PlayNightFromHand("ghost", o, k) {
		t.Fatal("expected PlayNightFromHand(ghost) to succeed")
	}
	if len(p.SetAside) != 1 || p.SetAside[0] != "festival" {
		t.Fatalf("expected festival set aside, SetAside=%v", p.SetAside)
	}
	if len(p.Discard) != 1 || p.Discard[0] != "copper" {
		t.Fatalf("expected revealed copper discarded, Discard=%v", p.Discard)
	}
	if len(p.Deck) != 1 || p.Deck[0] != "estate" {
		t.Fatalf("expected estate left on deck, Deck=%v", p.Deck)
	}
	if p.Cards["festival"] != 1 {
		t.Fatalf("expected festival ownership unchanged by set-aside, cards=%v", p.Cards)
	}
	if !nocturneInDurationMat(p, "ghost") {
		t.Fatalf("expected ghost on DurationMat, DurationMat=%v", p.DurationMat)
	}
	beforeActions, beforeBuys, beforeCoins := p.Actions, p.Buys, p.Coins
	MustCard("ghost").DurationEffect(p, o, k)
	// Festival played twice: +2 Actions/+1 Buy/+$2 each.
	if p.Actions != beforeActions+4 || p.Buys != beforeBuys+2 || p.Coins != beforeCoins+4 {
		t.Fatalf("expected Festival played twice (+4 Actions/+2 Buys/+$4), got actions=%d buys=%d coins=%d", p.Actions, p.Buys, p.Coins)
	}
	if len(p.SetAside) != 0 {
		t.Fatalf("expected SetAside emptied by replay, SetAside=%v", p.SetAside)
	}
	if nocturneInDurationMat(p, "ghost") {
		t.Fatalf("expected ghost removed from DurationMat, DurationMat=%v", p.DurationMat)
	}
	if nocturneInPlayCount(p, "festival") != 1 {
		t.Fatalf("expected exactly one physical festival copy in play (played twice), CardsInPlay=%v", p.CardsInPlay)
	}
	if p.Cards["festival"] != 1 {
		t.Fatalf("expected festival ownership unchanged by replay, cards=%v", p.Cards)
	}
}

// Pixie Wave-5 deny: a MayPriority "pixie" entry whose Condition is
// false prevents the self-trash/second Boon even with hand>=4, leaving
// exactly one Boon (The Mountain's Gift gains one Silver). The default
// (no MayPriority entry, hand>=4) still self-trashes and re-applies the
// Boon, preserving the pre-Wave-5 heuristic.
func TestNocturnePixieMayDenyPreventsSelfTrash(t *testing.T) {
	p, o, k := newTestPlayers()
	nocturnePresetDecks(k, []string{"the_mountains_gift"}, nil)
	p.Priorities = &PlayerPriorities{MayPriority: []CardCondition{
		{CardID: "pixie", Condition: neverCond()},
	}}
	p.Hand["pixie"], p.Cards["pixie"] = 1, 1
	p.Hand["copper"], p.Cards["copper"] = 2, 2
	p.Hand["estate"], p.Cards["estate"] = 1, 1
	p.Deck = []string{"copper", "silver"}
	MustCard("pixie").PlayAction(p, o, k)
	if p.Hand["pixie"] != 1 || p.Cards["pixie"] != 1 || k.Trash["pixie"] != 0 {
		t.Fatalf("pixie deny: expected no self-trash, hand=%v cards=%v trash=%v", p.Hand, p.Cards, k.Trash)
	}
	if p.Cards["silver"] != 1 {
		t.Fatalf("pixie deny: expected exactly one Boon (one Silver), silver=%d", p.Cards["silver"])
	}

	// Default allow: no MayPriority entry, hand>=4 after the draw.
	p2, o2, k2 := newTestPlayers()
	nocturnePresetDecks(k2, []string{"the_mountains_gift"}, nil)
	p2.Hand["pixie"], p2.Cards["pixie"] = 1, 1
	p2.Hand["copper"], p2.Cards["copper"] = 2, 2
	p2.Hand["estate"], p2.Cards["estate"] = 1, 1
	p2.Deck = []string{"copper", "silver"}
	MustCard("pixie").PlayAction(p2, o2, k2)
	if p2.Hand["pixie"] != 0 || p2.Cards["pixie"] != 0 || k2.Trash["pixie"] != 1 {
		t.Fatalf("pixie default: expected self-trash, hand=%v cards=%v trash=%v", p2.Hand, p2.Cards, k2.Trash)
	}
	if p2.Cards["silver"] != 2 {
		t.Fatalf("pixie default: expected Boon received twice (two Silvers), silver=%d", p2.Cards["silver"])
	}
}

// Faithful Hound Wave-5 deny: a MayPriority "faithful_hound" entry whose
// Condition is false leaves the discarded copy in the discard pile
// instead of topdecking it. The default-allow path (no entry) is
// covered by TestNocturneFaithfulHoundOnDiscardTopdecks.
func TestNocturneFaithfulHoundMayDenyLeavesInDiscard(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Priorities = &PlayerPriorities{MayPriority: []CardCondition{
		{CardID: "faithful_hound", Condition: neverCond()},
	}}
	p.Hand["faithful_hound"] = 1
	p.Cards["faithful_hound"] = 1
	p.Deck = []string{"silver"}
	if !p.DiscardCardFromHand("faithful_hound", 1) {
		t.Fatal("expected to discard faithful_hound")
	}
	if p.Hand["faithful_hound"] != 0 {
		t.Fatalf("expected hound out of hand, hand=%v", p.Hand)
	}
	if len(p.Deck) != 1 || p.Deck[0] != "silver" {
		t.Fatalf("hound deny: expected deck unchanged (no topdeck), deck=%v", p.Deck)
	}
	found := false
	for _, id := range p.Discard {
		if id == "faithful_hound" {
			found = true
		}
	}
	if !found {
		t.Fatalf("hound deny: expected hound left in discard pile, discard=%v", p.Discard)
	}
	if p.Cards["faithful_hound"] != 1 {
		t.Fatalf("expected hound still owned, cards=%v", p.Cards)
	}
}

// Werewolf Wave-5 override: a ModePriority "werewolf" entry forcing
// mode "hex" applies the Hex even with >=5 cards in hand (which would
// default to draw), and does not draw. The default with no entry and
// >=5 in hand still draws 3 and deals no Hex.
func TestNocturneWerewolfModeOverrideForcesHex(t *testing.T) {
	p, o, k := newTestPlayers()
	nocturnePresetDecks(k, nil, []string{"greed"})
	p.Priorities = &PlayerPriorities{ModePriority: []ModeChoice{
		{CardCondition: CardCondition{CardID: "werewolf", Condition: always()}, Mode: "hex"},
	}}
	p.Hand["copper"], p.Cards["copper"] = 5, 5
	p.Deck = []string{"silver", "gold", "estate"}
	MustCard("werewolf").PlayAction(p, o, k)
	if totalInHand(p) != 5 {
		t.Fatalf("werewolf hex override: expected no draw (5 in hand), got %d hand=%v", totalInHand(p), p.Hand)
	}
	if len(o.Deck) == 0 || o.Deck[0] != "copper" || o.Cards["copper"] != 1 {
		t.Fatalf("werewolf hex override: expected opponent Greed Copper on deck, deck=%v cards=%v", o.Deck, o.Cards)
	}
	if len(k.Hexes) != 0 {
		t.Fatalf("werewolf hex override: expected Hex deck popped, hexes=%v", k.Hexes)
	}

	// Default: same >=5 hand, no ModePriority entry -> draw, no Hex.
	p2, o2, k2 := newTestPlayers()
	nocturnePresetDecks(k2, nil, []string{"greed"})
	p2.Hand["copper"], p2.Cards["copper"] = 5, 5
	p2.Deck = []string{"silver", "gold", "estate"}
	MustCard("werewolf").PlayAction(p2, o2, k2)
	if totalInHand(p2) != 8 {
		t.Fatalf("werewolf default: expected draw to 8 in hand, got %d hand=%v", totalInHand(p2), p2.Hand)
	}
	if len(o2.Deck) != 0 || len(k2.Hexes) != 1 {
		t.Fatalf("werewolf default: expected no Hex dealt, oppDeck=%v hexes=%v", o2.Deck, k2.Hexes)
	}
}

// Vampire gain-pick deviation lane (approved, docs/common-mechanics.md
// §3): the old fallback-only gain picker did not skip Potion/Debt
// cards, so with only University ($2+Potion) and Copper in supply a
// Vampire gained University; the canonical ChooseGainUpToCost picker
// (nil owner at this call site, preserving the no-priority shape)
// skips Potion/Debt cards and gains Copper instead.
func TestNocturneVampireGainSkipsPotionCard(t *testing.T) {
	p, o, k := newTestPlayers()
	nocturnePresetDecks(k, nil, nil)
	k.Supply = map[string]*SupplyPile{
		"university": {CardID: "university", Count: 10},
		"copper":     {CardID: "copper", Count: 10},
	}
	p.Hand["vampire"] = 1
	p.Cards["vampire"] = 1
	MustCard("vampire").PlayAction(p, o, k)
	if p.Cards["university"] != 0 {
		t.Fatalf("expected Potion card skipped by canonical picker, university=%d", p.Cards["university"])
	}
	if p.Cards["copper"] != 1 {
		t.Fatalf("expected Copper gained (highest eligible <=$5), copper=%d cards=%v", p.Cards["copper"], p.Cards)
	}
}

// Delusion Hex (Wave-6 states): the Hex target (opponent via
// nocturneHexOpponent) gains Deluded, the hexer does not, and the
// core Cleanup read site then draws 3 instead of 5.
func TestNocturneDelusionHexSetsDeluded(t *testing.T) {
	p, o, k := newTestPlayers()
	nocturnePresetDecks(k, nil, []string{"delusion"})
	nocturneHexOpponent(p, o, k)
	if !o.Deluded || o.Envious {
		t.Fatalf("expected target Deluded only, deluded=%v envious=%v", o.Deluded, o.Envious)
	}
	if p.Deluded || p.Envious {
		t.Fatalf("hexer must not gain a state, deluded=%v envious=%v", p.Deluded, p.Envious)
	}
	o.Deck = obsDeckOf("copper", 10)
	o.Cleanup()
	if got := totalInHand(o); got != 3 {
		t.Fatalf("Deluded cleanup hand=%d, want 3", got)
	}
}

// Envy Hex: the target gains Envious (Silver then worth $1 via the
// core playTreasureFromHand read site) and the hexer does not. The
// module guard ("if you don't have Deluded or Envious") also blocks
// Delusion on an already-Envious target.
func TestNocturneEnvyHexSetsEnvious(t *testing.T) {
	p, o, k := newTestPlayers()
	nocturnePresetDecks(k, nil, []string{"envy"})
	nocturneHexOpponent(p, o, k)
	if !o.Envious || o.Deluded {
		t.Fatalf("expected target Envious only, envious=%v deluded=%v", o.Envious, o.Deluded)
	}
	if p.Envious || p.Deluded {
		t.Fatalf("hexer must not gain a state, envious=%v deluded=%v", p.Envious, p.Deluded)
	}
	o.Hand["silver"] = 1
	o.Cards["silver"] = 1
	if !o.playTreasureFromHand("silver", 1, p, k) {
		t.Fatal("expected to play silver")
	}
	if o.Coins != 1 {
		t.Fatalf("expected Envious Silver worth 1 ($2-$1), got %d", o.Coins)
	}

	// Guard: already holding Envious, a Delusion Hex does nothing.
	p2, o2, k2 := newTestPlayers()
	nocturnePresetDecks(k2, nil, []string{"delusion"})
	o2.GainState("envious")
	nocturneHexOpponent(p2, o2, k2)
	if !o2.Envious || o2.Deluded {
		t.Fatalf("expected Envious kept and no Deluded, envious=%v deluded=%v", o2.Envious, o2.Deluded)
	}
}

// Misery Hex twice: first Miserable (-2 VP), second flips to Twice
// Miserable (-4 VP total, superseding); a third does nothing (module
// FAQ). VP() is the Wave-6 read site.
func TestNocturneMiseryHexTwiceMiserableVP(t *testing.T) {
	p, o, k := newTestPlayers()
	nocturnePresetDecks(k, nil, []string{"misery", "misery", "misery"})
	base := o.VP()
	nocturneHexOpponent(p, o, k)
	if !o.Miserable || o.TwiceMiserable {
		t.Fatalf("after 1st Misery: miserable=%v twice=%v, want true/false", o.Miserable, o.TwiceMiserable)
	}
	if got := o.VP(); got != base-2 {
		t.Fatalf("Miserable VP=%d, want %d", got, base-2)
	}
	nocturneHexOpponent(p, o, k)
	if !o.Miserable || !o.TwiceMiserable {
		t.Fatalf("after 2nd Misery: miserable=%v twice=%v, want true/true", o.Miserable, o.TwiceMiserable)
	}
	if got := o.VP(); got != base-4 {
		t.Fatalf("Twice Miserable VP=%d, want %d", got, base-4)
	}
	nocturneHexOpponent(p, o, k)
	if got := o.VP(); got != base-4 {
		t.Fatalf("3rd Misery VP=%d, want unchanged %d", got, base-4)
	}
	if p.Miserable || p.TwiceMiserable {
		t.Fatalf("hexer must not gain misery, miserable=%v twice=%v", p.Miserable, p.TwiceMiserable)
	}
}

// Fool / Lost in the Woods (module texts, local cache): playing Fool
// while holding Lost in the Woods does nothing (no Boons drawn); a
// non-holder takes the state and 3 Boons, stealing it from the
// previous holder (flag + DurationMat watcher cleared there); the
// holder's turn-start watcher discards a card to receive a Boon and
// clears the retained phantom Fool copy.
func TestNocturneFoolLostInTheWoods(t *testing.T) {
	// Suppression: holder plays Fool -> Boon deck and hand unchanged.
	p, o, k := newTestPlayers()
	nocturnePresetDecks(k, []string{"the_mountains_gift", "the_mountains_gift", "the_mountains_gift"}, nil)
	p.GainState("lost_in_the_woods")
	p.Hand["copper"] = 2
	p.Cards["copper"] = 2
	MustCard("fool").PlayAction(p, o, k)
	if len(k.Boons) != 3 {
		t.Fatalf("holder Fool must not draw Boons, boons=%v", k.Boons)
	}
	if p.Cards["silver"] != 0 || totalInHand(p) != 2 {
		t.Fatalf("holder Fool must change nothing, silver=%d hand=%v", p.Cards["silver"], p.Hand)
	}

	// Take + steal: opponent takes it first (state + 3 Boons +
	// watcher), then p2 plays Fool and steals all of it.
	p2, o2, k2 := newTestPlayers()
	nocturnePresetDecks(k2, []string{"the_mountains_gift", "the_mountains_gift", "the_mountains_gift"}, nil)
	MustCard("fool").PlayAction(o2, p2, k2)
	if !o2.LostInTheWoods || o2.Cards["silver"] != 3 || !nocturneInDurationMat(o2, "fool") {
		t.Fatalf("first Fool: lost=%v silver=%d watcher=%v", o2.LostInTheWoods, o2.Cards["silver"], o2.DurationMat)
	}
	nocturnePresetDecks(k2, []string{"the_mountains_gift", "the_mountains_gift", "the_mountains_gift"}, nil)
	MustCard("fool").PlayAction(p2, o2, k2)
	if !p2.LostInTheWoods || o2.LostInTheWoods {
		t.Fatalf("steal: p2 lost=%v o2 lost=%v, want true/false", p2.LostInTheWoods, o2.LostInTheWoods)
	}
	if p2.Cards["silver"] != 3 || !nocturneInDurationMat(p2, "fool") || nocturneInDurationMat(o2, "fool") {
		t.Fatalf("steal: p2 silver=%d watcher=%v, o2 watcher=%v", p2.Cards["silver"], p2.DurationMat, o2.DurationMat)
	}

	// Turn-start watcher: phantom Fool discarded, one hand card
	// discarded for a Boon (Mountain's Gift gains a Silver), state
	// and watcher persist.
	nocturnePresetDecks(k2, []string{"the_mountains_gift"}, nil)
	p2.Hand["copper"] = 2
	p2.Cards["copper"] = 2
	p2.Hand["estate"] = 1
	p2.Cards["estate"] = 1
	p2.CardsInPlay = []string{"fool"}
	MustCard("fool").DurationEffect(p2, o2, k2)
	if nocturneInPlayCount(p2, "fool") != 0 {
		t.Fatalf("expected phantom Fool removed from play, CardsInPlay=%v", p2.CardsInPlay)
	}
	found := false
	for _, id := range p2.Discard {
		if id == "fool" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected phantom Fool in discard, discard=%v", p2.Discard)
	}
	if totalInHand(p2) != 2 || p2.Cards["silver"] != 4 || len(k2.Boons) != 0 {
		t.Fatalf("turn-start: hand=%v silver=%d boons=%v, want 2 cards discarded-to +1 Silver and Boon popped", p2.Hand, p2.Cards["silver"], k2.Boons)
	}
	if !p2.LostInTheWoods || !nocturneInDurationMat(p2, "fool") {
		t.Fatalf("state must persist turn after turn, lost=%v watcher=%v", p2.LostInTheWoods, p2.DurationMat)
	}
}

// HasCoinInText (Wave-6 Capitalism): set only on Nocturne Action
// cards whose module text carries a +[] amount; Idol is a Treasure.
func TestNocturneHasCoinInTextFlags(t *testing.T) {
	for _, id := range []string{"bard", "sacred_grove", "tracker", "tormentor", "conclave", "secret_cave"} {
		if !MustCard(id).HasCoinInText {
			t.Fatalf("%s module text has a +[] amount, HasCoinInText must be true", id)
		}
	}
	for _, id := range []string{"fool", "pixie", "faithful_hound", "idol", "werewolf"} {
		if MustCard(id).HasCoinInText {
			t.Fatalf("%s has no +[] amount in module text, HasCoinInText must be false", id)
		}
	}
}
