package core

import "testing"

func TestDarkAgesPoorHouseCoinMath(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["copper"] = 2
	p.Hand["silver"] = 1
	p.Hand["estate"] = 1
	MustCard("poor_house").PlayAction(p, o, k)
	// +$4 minus $1 per Treasure in hand (3 Treasures) = +$1.
	if p.Coins != 1 {
		t.Fatalf("expected poor house to give +1 coin with 3 treasures in hand, got %d", p.Coins)
	}

	p.Coins = 0
	p.Hand["gold"] = 2
	MustCard("poor_house").PlayAction(p, o, k)
	// 5 Treasures in hand: bonus floors at 0, never negative.
	if p.Coins != 0 {
		t.Fatalf("expected poor house bonus to floor at 0, got %d", p.Coins)
	}
}

func TestDarkAgesFeodumScoresBySilvers(t *testing.T) {
	p, _, _ := newTestPlayers()
	p.Cards["feodum"] = 2
	p.Cards["silver"] = 7
	if vp := MustCard("feodum").Points(p); vp != 2 {
		t.Fatalf("expected each feodum worth 2 VP with 7 silvers, got %d", vp)
	}
	if vp := p.VP(); vp != 4 {
		t.Fatalf("expected 2 feodums to score 4 VP with 7 silvers, got %d", vp)
	}
}

func TestDarkAgesSpoilsTreasureValue(t *testing.T) {
	p, _, _ := newTestPlayers()
	card := MustCard("spoils")
	if card.Cost != 0 || card.Coin != 3 || !card.HasType(CardTypeTreasure) {
		t.Fatalf("expected spoils cost 0, coin 3, treasure; got cost=%d coin=%d types=%v", card.Cost, card.Coin, card.Types)
	}
	p.Hand["spoils"] = 1
	p.Cards["spoils"] = 1
	if !p.PlayTreasureFromHand("spoils", 1) {
		t.Fatal("expected to play spoils")
	}
	if p.Coins != 3 {
		t.Fatalf("expected +3 coins from spoils, got %d", p.Coins)
	}
}

func TestDarkAgesKnightAttackTrashesCost3To6(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Deck = []string{"copper", "copper"}
	p.Cards["sir_destry"] = 1
	o.Deck = []string{"silver", "estate", "copper"}
	o.Cards["silver"] = 1
	o.Cards["estate"] = 1
	o.Cards["copper"] = 1

	MustCard("sir_destry").PlayAction(p, o, k)

	if o.Cards["silver"] != 0 || k.Trash["silver"] != 1 {
		t.Fatalf("expected knight to trash opponent's silver ($3); silver cards=%d trash=%d", o.Cards["silver"], k.Trash["silver"])
	}
	if len(o.Discard) != 1 || o.Discard[0] != "estate" {
		t.Fatalf("expected non-eligible estate to be discarded, discard=%v", o.Discard)
	}
	if vp := MustCard("dame_josephine").Points(o); vp != 2 {
		t.Fatalf("expected dame josephine worth 2 VP, got %d", vp)
	}
}

func TestDarkAgesHermitGainsUpTo3(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["hermit"] = 1
	p.Cards["hermit"] = 1
	p.Discard = []string{"estate"}
	p.Cards["estate"] = 1

	MustCard("hermit").PlayAction(p, o, k)

	if p.Cards["estate"] != 0 || k.Trash["estate"] != 1 {
		t.Fatalf("expected hermit to trash estate from discard; estate cards=%d trash=%d", p.Cards["estate"], k.Trash["estate"])
	}
	// Test buy priorities are province/gold/silver, so the up-to-$3 gain is
	// a Silver (cost $3) -- never anything costing more than $3.
	if p.Cards["silver"] != 1 || MustCard("silver").Cost > 3 {
		t.Fatalf("expected hermit to gain a card costing up to $3 (silver), silver cards=%d", p.Cards["silver"])
	}
	// Semantics changed in Phase 3: the Madman exchange no longer happens
	// at play time (the old totalInHand<=1 approximation is gone). It now
	// runs in CleanupEffect; see TestDarkAgesHermitCleanupGainsMadman.
	if p.Cards["madman"] != 0 {
		t.Fatalf("expected no madman from hermit PlayAction alone, got %d", p.Cards["madman"])
	}
}

func TestDarkAgesFortressReturnsToHandWhenTrashed(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Hand["fortress"] = 1
	p.Cards["fortress"] = 1

	// Junk-Dealer-like path: a direct TrashCardFromHand, which fires the
	// real OnTrashEffect hook (no Dark Ages helper involved).
	if !p.TrashCardFromHand(k, "fortress", 1) {
		t.Fatal("expected fortress trash to succeed")
	}
	// Fortress moves itself to hand: Hand and Cards are restored and the
	// trash pile copy is taken back.
	if p.Hand["fortress"] != 1 || p.Cards["fortress"] != 1 || k.Trash["fortress"] != 0 {
		t.Fatalf("expected fortress back in hand (hand=%d cards=%d trash=%d)", p.Hand["fortress"], p.Cards["fortress"], k.Trash["fortress"])
	}
}

func TestDarkAgesFeodumOnTrashGainsThreeSilvers(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Hand["feodum"] = 1
	p.Cards["feodum"] = 1

	if !p.TrashCardFromHand(k, "feodum", 1) {
		t.Fatal("expected feodum trash to succeed")
	}
	if p.Cards["silver"] != 3 {
		t.Fatalf("expected feodum on-trash to gain 3 silvers, got %d", p.Cards["silver"])
	}
	if k.Trash["feodum"] != 1 {
		t.Fatalf("expected feodum in trash, got %d", k.Trash["feodum"])
	}
}

func TestDarkAgesDeathCartOnGainGainsTwoRuins(t *testing.T) {
	p, _, k := newTestPlayers()

	if !p.Gain(k, "death_cart", 1) {
		t.Fatal("expected death cart gain to succeed")
	}
	if p.Cards["death_cart"] != 1 {
		t.Fatalf("expected death cart owned, got %d", p.Cards["death_cart"])
	}
	// Fixed Ruins rotation (darkagesGainRuins): survivors, then
	// ruined_village.
	if p.Cards["survivors"] != 1 || p.Cards["ruined_village"] != 1 {
		t.Fatalf("expected on-gain to gain survivors+ruined_village, survivors=%d ruined_village=%d", p.Cards["survivors"], p.Cards["ruined_village"])
	}
}

func TestDarkAgesHermitCleanupGainsMadman(t *testing.T) {
	p, o, k := newTestPlayers()
	p.CardsInPlay = []string{"hermit"}
	p.Cards["hermit"] = 1
	// No buys this (direct-hook) turn: BoughtThisTurn is empty.

	MustCard("hermit").CleanupEffect(p, o, k)

	if p.Cards["hermit"] != 0 || k.Trash["hermit"] != 1 {
		t.Fatalf("expected hermit trashed at cleanup (cards=%d trash=%d)", p.Cards["hermit"], k.Trash["hermit"])
	}
	if p.Cards["madman"] != 1 {
		t.Fatalf("expected hermit cleanup to gain a madman, got %d", p.Cards["madman"])
	}
	if len(p.CardsInPlay) != 0 {
		t.Fatalf("expected hermit removed from play, got %v", p.CardsInPlay)
	}

	// With a buy recorded, a direct CleanupEffect call is a no-op. In a
	// real Turn the same guard now bites too: Wave-3 cleanup leaves
	// BoughtThisTurn intact during CleanupEffects (see
	// TestDarkAgesHermitFullTurnBuyBranches).
	p2, o2, k2 := newTestPlayers()
	p2.CardsInPlay = []string{"hermit"}
	p2.Cards["hermit"] = 1
	p2.BoughtThisTurn = []string{"silver"}
	MustCard("hermit").CleanupEffect(p2, o2, k2)
	if p2.Cards["madman"] != 0 || p2.Cards["hermit"] != 1 || k2.Trash["hermit"] != 0 {
		t.Fatalf("expected no exchange after a buy (madman=%d hermit=%d trash=%d)", p2.Cards["madman"], p2.Cards["hermit"], k2.Trash["hermit"])
	}
}

func TestDarkAgesCultistOnTrashDrawsThree(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Hand["cultist"] = 1
	p.Cards["cultist"] = 1
	p.Deck = []string{"copper", "copper", "copper", "copper", "copper"}

	if !p.TrashCardFromHand(k, "cultist", 1) {
		t.Fatal("expected cultist trash to succeed")
	}
	if p.Hand["cultist"] != 0 {
		t.Fatalf("expected cultist gone from hand, got %d", p.Hand["cultist"])
	}
	if p.Hand["copper"] != 3 {
		t.Fatalf("expected on-trash to draw 3 coppers, hand=%v", p.Hand)
	}
}

func TestDarkAgesCounterfeitTwicePlaysAndTrashesTreasure(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["counterfeit"] = 1
	p.Hand["gold"] = 1
	p.Cards["counterfeit"] = 1
	p.Cards["gold"] = 1
	// Only Counterfeit is played by PlayTreasures, with the real kingdom
	// threaded into PlayTreasureFull.
	always := func(_ *Player, _ *Player, _ *Kingdom) bool { return true }
	p.Priorities.TreasurePlayPriority = []CardCondition{{CardID: "counterfeit", Condition: always}}

	p.PlayTreasures(o, k)

	// Counterfeit +$1, then Gold played twice (+$3+$3), then Gold trashed.
	if p.Coins != 7 {
		t.Fatalf("expected counterfeit+gold twice = 7 coins, got %d", p.Coins)
	}
	if p.Cards["gold"] != 0 || k.Trash["gold"] != 1 || p.Hand["gold"] != 0 {
		t.Fatalf("expected gold trashed by counterfeit (cards=%d trash=%d hand=%d)", p.Cards["gold"], k.Trash["gold"], p.Hand["gold"])
	}
	if p.Buys != 1 {
		t.Fatalf("expected counterfeit to grant +1 buy (buys=%d, start 0)", p.Buys)
	}
}

// Wave 3: Market Square's real WatchTrashEffect (Hand-zone watcher on the
// central trashCardFromHand path) discards it from hand and gains a Gold
// when the owner trashes any card — no Dark Ages helper is involved on
// this path (a direct TrashCardFromHand is used, as other files do).
func TestDarkAgesMarketSquareWatchTrashGainsGold(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Hand["market_square"] = 1
	p.Hand["copper"] = 1
	p.Cards["market_square"] = 1
	p.Cards["copper"] = 1

	if !p.TrashCardFromHand(k, "copper", 1) {
		t.Fatal("expected copper trash to succeed")
	}
	if p.Hand["copper"] != 0 || p.Cards["copper"] != 0 || k.Trash["copper"] != 1 {
		t.Fatalf("expected copper trashed (hand=%d cards=%d trash=%d)", p.Hand["copper"], p.Cards["copper"], k.Trash["copper"])
	}
	if p.Hand["market_square"] != 0 || p.Cards["market_square"] != 1 || countID(p.Discard, "market_square") != 1 {
		t.Fatalf("expected market_square discarded from hand (hand=%d cards=%d discard=%d)", p.Hand["market_square"], p.Cards["market_square"], countID(p.Discard, "market_square"))
	}
	if p.Cards["gold"] != 1 || countID(p.Discard, "gold") != 1 {
		t.Fatalf("expected market_square reaction to gain a gold (cards=%d discard=%d)", p.Cards["gold"], countID(p.Discard, "gold"))
	}

	// Only the owner's own trashes react: when the opponent trashes (real
	// opponent threaded, both players scanned), the watcher's Market
	// Square must stay in hand and no Gold is gained.
	p2, o2, k2 := newTestPlayers()
	o2.Hand["market_square"] = 1
	o2.Cards["market_square"] = 1
	p2.Hand["copper"] = 1
	p2.Cards["copper"] = 1
	p2.TrashUpToNCardsInHand(o2, k2, 1)
	if p2.Hand["copper"] != 0 || k2.Trash["copper"] != 1 {
		t.Fatalf("expected opponent copper trashed (hand=%d trash=%d)", p2.Hand["copper"], k2.Trash["copper"])
	}
	if o2.Hand["market_square"] != 1 || o2.Cards["gold"] != 0 || countID(o2.Discard, "market_square") != 0 {
		t.Fatalf("expected no reaction to opponent trash (hand=%d gold=%d discard=%d)", o2.Hand["market_square"], o2.Cards["gold"], countID(o2.Discard, "market_square"))
	}

	// One trash reacts once even with two Market Squares in hand (the
	// central path must not also run the helper fallback).
	p3, _, k3 := newTestPlayers()
	p3.Hand["market_square"] = 2
	p3.Hand["copper"] = 1
	p3.Cards["market_square"] = 2
	p3.Cards["copper"] = 1
	if !p3.TrashCardFromHand(k3, "copper", 1) {
		t.Fatal("expected copper trash to succeed")
	}
	if p3.Cards["gold"] != 1 || p3.Hand["market_square"] != 1 {
		t.Fatalf("expected exactly one reaction gold (gold=%d market hand=%d)", p3.Cards["gold"], p3.Hand["market_square"])
	}
}

// Wave 3: Hermit's CleanupEffect sees BoughtThisTurn intact in a FULL
// Turn (cleanup resets tracking only after CleanupEffects) and its copy
// is removed from the live CardsInPlay remainder, so a bought turn keeps
// the Hermit (discarded normally, no Madman) and a no-buy turn exchanges
// it for a Madman without also discarding the Hermit copy.
func TestDarkAgesHermitFullTurnBuyBranches(t *testing.T) {
	setup := func(buy bool) (*Player, *Player, *Kingdom) {
		_, o, k := newTestPlayers()
		cond := neverCond()
		if buy {
			cond = always()
		}
		prio := &PlayerPriorities{
			Name:                 "p",
			BuyPriority:          []CardCondition{{CardID: "silver", Condition: cond}},
			ActionPlayPriority:   []CardCondition{{CardID: "hermit", Condition: always()}},
			TreasurePlayPriority: []CardCondition{{CardID: "copper", Condition: always()}},
			TrashPriority:        []CardCondition{{CardID: "estate", Condition: always()}, {CardID: "copper", Condition: always()}},
		}
		p := hookPlayer("p", prio)
		p.Hand["hermit"] = 1
		p.Hand["copper"] = 3
		p.Cards["hermit"] = 1
		p.Cards["copper"] = 3
		p.Discard = []string{"estate"}
		p.Cards["estate"] = 1
		p.Deck = obsDeckOf("copper", 10)
		p.Actions = 1
		p.Buys = 1
		return p, o, k
	}

	// Buy nothing this turn: Hermit is trashed at cleanup for a Madman.
	p, o, k := setup(false)
	p.Turn(o, k)
	if p.Cards["madman"] != 1 {
		t.Fatalf("expected madman gained after a no-buy turn, got %d", p.Cards["madman"])
	}
	if p.Cards["hermit"] != 0 || k.Trash["hermit"] != 1 {
		t.Fatalf("expected hermit trashed at cleanup (cards=%d trash=%d)", p.Cards["hermit"], k.Trash["hermit"])
	}
	if countID(p.Discard, "hermit") != 0 {
		t.Fatalf("expected trashed hermit NOT also in discard (live remainder), discard=%v", p.Discard)
	}
	if len(p.CardsInPlay) != 0 || len(p.BoughtThisTurn) != 0 {
		t.Fatalf("expected empty play area and cleared tracking after turn (inPlay=%v bought=%v)", p.CardsInPlay, p.BoughtThisTurn)
	}

	// Buy a Silver this turn: BoughtThisTurn intact in CleanupEffect
	// blocks the exchange; the Hermit is discarded normally.
	p2, o2, k2 := setup(true)
	p2.Turn(o2, k2)
	if p2.Cards["madman"] != 0 {
		t.Fatalf("expected no madman after buying this turn, got %d", p2.Cards["madman"])
	}
	if p2.Cards["silver"] < 1 {
		t.Fatalf("expected silver bought/gained this turn, got %d", p2.Cards["silver"])
	}
	if p2.Cards["hermit"] != 1 || k2.Trash["hermit"] != 0 || countID(p2.Discard, "hermit") != 1 {
		t.Fatalf("expected hermit kept and discarded normally (cards=%d trash=%d discard=%d)", p2.Cards["hermit"], k2.Trash["hermit"], countID(p2.Discard, "hermit"))
	}
	if len(p2.BoughtThisTurn) != 0 {
		t.Fatalf("expected tracking cleared after cleanup effects ran, bought=%v", p2.BoughtThisTurn)
	}
}

// Forager's trash is bounded to junk/low-value: with only valuable cards
// (Gold/Province/Forager itself, all >$2) in hand it trashes nothing
// (printed text forces a trash; the simulator choice is documented),
// while a Copper in hand is still trashed for the distinct-Treasure coin.
func TestDarkAgesForagerBoundedTrash(t *testing.T) {
	p, o, k := newTestPlayers()
	p.Hand["forager"] = 1
	p.Hand["gold"] = 1
	p.Hand["province"] = 1
	p.Cards["forager"] = 1
	p.Cards["gold"] = 1
	p.Cards["province"] = 1

	MustCard("forager").PlayAction(p, o, k)

	if p.Hand["gold"] != 1 || p.Hand["province"] != 1 || p.Hand["forager"] != 1 {
		t.Fatalf("expected no trash with no junk/low-value card (hand=%v)", p.Hand)
	}
	if p.Cards["gold"] != 1 || p.Cards["province"] != 1 || k.Trash["gold"] != 0 || k.Trash["province"] != 0 {
		t.Fatalf("expected valuable cards kept (gold=%d province=%d trashGold=%d trashProvince=%d)", p.Cards["gold"], p.Cards["province"], k.Trash["gold"], k.Trash["province"])
	}
	if p.Coins != 0 || p.Actions != 1 || p.Buys != 1 {
		t.Fatalf("expected only +1 Action/+1 Buy and no trash coins (coins=%d actions=%d buys=%d)", p.Coins, p.Actions, p.Buys)
	}

	// Positive control: a Copper (junk/low-value) is trashed.
	p2, o2, k2 := newTestPlayers()
	p2.Hand["forager"] = 1
	p2.Hand["gold"] = 1
	p2.Hand["copper"] = 1
	p2.Cards["forager"] = 1
	p2.Cards["gold"] = 1
	p2.Cards["copper"] = 1

	MustCard("forager").PlayAction(p2, o2, k2)

	if p2.Hand["copper"] != 0 || p2.Cards["copper"] != 0 || k2.Trash["copper"] != 1 {
		t.Fatalf("expected copper trashed by forager (hand=%d cards=%d trash=%d)", p2.Hand["copper"], p2.Cards["copper"], k2.Trash["copper"])
	}
	if p2.Hand["gold"] != 1 || p2.Cards["gold"] != 1 {
		t.Fatalf("expected gold kept (hand=%d cards=%d)", p2.Hand["gold"], p2.Cards["gold"])
	}
	if p2.Coins != 1 {
		t.Fatalf("expected +1 coin for the distinct trashed Treasure (copper), got %d", p2.Coins)
	}
}

// Regression: Knight/Rogue victim trashes from the deck fire the victim
// card's real OnTrashEffect — Sir Vander victim gains its owner a Gold,
// and a Sir Vander whose own attack trashes a Knight gains its owner a
// Gold when it trashes itself.
func TestDarkAgesSirVanderOnTrashGainsGoldRegression(t *testing.T) {
	// Victim Sir Vander trashed by another Knight.
	p, o, k := newTestPlayers()
	p.Deck = obsDeckOf("copper", 2)
	p.Cards["sir_destry"] = 1
	o.Deck = []string{"sir_vander", "copper"}
	o.Cards["sir_vander"] = 1
	o.Cards["copper"] = 1

	MustCard("sir_destry").PlayAction(p, o, k)

	if o.Cards["sir_vander"] != 0 || k.Trash["sir_vander"] != 1 {
		t.Fatalf("expected victim sir_vander trashed (cards=%d trash=%d)", o.Cards["sir_vander"], k.Trash["sir_vander"])
	}
	if o.Cards["gold"] != 1 || countID(o.Discard, "gold") != 1 {
		t.Fatalf("expected victim sir_vander on-trash to gain a gold (cards=%d discard=%d)", o.Cards["gold"], countID(o.Discard, "gold"))
	}
	// A Knight was trashed, so the attacking Knight trashes itself too.
	if p.Cards["sir_destry"] != 0 || k.Trash["sir_destry"] != 1 {
		t.Fatalf("expected attacking knight trashed itself (cards=%d trash=%d)", p.Cards["sir_destry"], k.Trash["sir_destry"])
	}

	// Sir Vander itself attacking and trashing a Knight victim.
	p2, o2, k2 := newTestPlayers()
	p2.Deck = obsDeckOf("copper", 2)
	p2.Cards["sir_vander"] = 1
	o2.Deck = []string{"sir_destry", "copper"}
	o2.Cards["sir_destry"] = 1
	o2.Cards["copper"] = 1

	MustCard("sir_vander").PlayAction(p2, o2, k2)

	if o2.Cards["sir_destry"] != 0 || k2.Trash["sir_destry"] != 1 {
		t.Fatalf("expected victim knight trashed (cards=%d trash=%d)", o2.Cards["sir_destry"], k2.Trash["sir_destry"])
	}
	if p2.Cards["sir_vander"] != 0 || k2.Trash["sir_vander"] != 1 {
		t.Fatalf("expected sir_vander trashed itself (cards=%d trash=%d)", p2.Cards["sir_vander"], k2.Trash["sir_vander"])
	}
	if p2.Cards["gold"] != 1 || countID(p2.Discard, "gold") != 1 {
		t.Fatalf("expected self-trashed sir_vander on-trash to gain a gold (cards=%d discard=%d)", p2.Cards["gold"], countID(p2.Discard, "gold"))
	}
}

// Wave-5B: Beggar reaction is MayDo("beggar", default true) on the
// victim. Default (no MayPriority entry) keeps the old always-take
// reaction; a false-condition entry denies it entirely.
func TestDarkAgesBeggarReactionChoicePolicy(t *testing.T) {
	setup := func(deny bool) (*Player, *Player, *Kingdom) {
		p, o, k := newTestPlayers()
		p.Deck = obsDeckOf("copper", 5)
		o.Hand["beggar"] = 1
		o.Cards["beggar"] = 1
		if deny {
			o.Priorities.MayPriority = []CardCondition{{CardID: "beggar", Condition: neverCond()}}
		}
		return p, o, k
	}

	// Default: Urchin attack -> victim discards Beggar, gains a Silver
	// to hand and a Silver on top of the deck.
	p, o, k := setup(false)
	MustCard("urchin").PlayAction(p, o, k)
	if o.Hand["beggar"] != 0 || countID(o.Discard, "beggar") != 1 {
		t.Fatalf("default beggar reaction must discard the beggar (hand=%d discard=%v)", o.Hand["beggar"], o.Discard)
	}
	if o.Hand["silver"] != 1 || o.Cards["silver"] != 2 || len(o.Deck) == 0 || o.Deck[0] != "silver" {
		t.Fatalf("default beggar reaction must gain silver to hand + topdeck (hand=%v cards=%d deck=%v)", o.Hand, o.Cards["silver"], o.Deck)
	}

	// Deny: first MayPriority entry for beggar is false -> no reaction.
	p2, o2, k2 := setup(true)
	MustCard("urchin").PlayAction(p2, o2, k2)
	if o2.Hand["beggar"] != 1 || o2.Cards["silver"] != 0 || countID(o2.Discard, "beggar") != 0 || len(o2.Deck) != 0 {
		t.Fatalf("denied beggar reaction must keep the beggar and gain nothing (hand=%v cards=%v discard=%v deck=%v)", o2.Hand, o2.Cards, o2.Discard, o2.Deck)
	}
}

// Wave-5B: Market Square reaction is MayDo("market_square", default
// true) in darkagesMarketSquareReaction (reached here via the real
// WatchTrashEffect path). A false-condition entry denies it.
func TestDarkAgesMarketSquareChoicePolicyDeny(t *testing.T) {
	p, _, k := newTestPlayers()
	p.Priorities.MayPriority = []CardCondition{{CardID: "market_square", Condition: neverCond()}}
	p.Hand["market_square"] = 1
	p.Hand["copper"] = 1
	p.Cards["market_square"] = 1
	p.Cards["copper"] = 1

	if !p.TrashCardFromHand(k, "copper", 1) {
		t.Fatal("expected copper trash to succeed")
	}
	if p.Hand["copper"] != 0 || k.Trash["copper"] != 1 {
		t.Fatalf("expected copper trashed (hand=%d trash=%d)", p.Hand["copper"], k.Trash["copper"])
	}
	if p.Hand["market_square"] != 1 || p.Cards["market_square"] != 1 || countID(p.Discard, "market_square") != 0 || p.Cards["gold"] != 0 {
		t.Fatalf("denied market_square reaction must keep the card and gain no gold (hand=%v cards=%v discard=%v)", p.Hand, p.Cards, p.Discard)
	}
}

// Wave-5B: Count's two choices. Default junk==1 cascade preserved;
// a "copper" entry drives the first choice while the second choice
// (same key, disjoint vocabulary) falls back to its heuristic; a
// "coins" entry does the reverse against the default Duchy branch.
func TestDarkAgesCountChoicePolicy(t *testing.T) {
	// Default (junk==1): discard the junk Estate, then topdeck the
	// Silver, then second choice +$3 (hand<5, no Province owned).
	p, o, k := newTestPlayers()
	p.Hand["estate"] = 1
	p.Hand["silver"] = 1
	p.Cards["estate"] = 1
	p.Cards["silver"] = 1
	p.Deck = []string{"copper", "copper"}
	MustCard("count").PlayAction(p, o, k)
	if totalInHand(p) != 0 || countID(p.Discard, "estate") != 1 || len(p.Deck) == 0 || p.Deck[0] != "silver" || p.Coins != 3 {
		t.Fatalf("default count junk==1 cascade changed: hand=%v discard=%v deck=%v coins=%d", p.Hand, p.Discard, p.Deck, p.Coins)
	}

	// First-choice override "copper" (hand has 2 junk, so the default
	// would be discard2): gain a Copper, keep the hand; the same entry
	// is unknown to the second switch, which falls back to +$3.
	p2, o2, k2 := newTestPlayers()
	p2.Priorities.ModePriority = []ModeChoice{{CardCondition: CardCondition{CardID: "count", Condition: always()}, Mode: "copper"}}
	p2.Hand["estate"] = 2
	p2.Hand["silver"] = 1
	p2.Cards["estate"] = 2
	p2.Cards["silver"] = 1
	p2.Deck = []string{"copper", "gold"}
	MustCard("count").PlayAction(p2, o2, k2)
	if p2.Hand["estate"] != 2 || p2.Hand["silver"] != 1 || p2.Cards["copper"] != 1 || countID(p2.Discard, "copper") != 1 || len(p2.Deck) != 2 || p2.Deck[0] != "copper" {
		t.Fatalf("count copper override: hand=%v cards=%v discard=%v deck=%v", p2.Hand, p2.Cards, p2.Discard, p2.Deck)
	}
	if p2.Coins != 3 {
		t.Fatalf("count copper override second-choice fallback must give +$3, got %d", p2.Coins)
	}

	// Second-choice set-up: Province owned, so the default second
	// choice is Duchy (after a default topdeck of the Silver).
	setupDuchy := func(mode string) (*Player, *Player, *Kingdom) {
		pp, oo, kk := newTestPlayers()
		if mode != "" {
			pp.Priorities.ModePriority = []ModeChoice{{CardCondition: CardCondition{CardID: "count", Condition: always()}, Mode: mode}}
		}
		pp.Hand["silver"] = 1
		pp.Hand["gold"] = 1
		pp.Cards["silver"] = 1
		pp.Cards["gold"] = 1
		pp.Cards["province"] = 1
		pp.Deck = []string{"copper", "copper"}
		return pp, oo, kk
	}

	// Default: topdeck Silver, then gain a Duchy.
	p3, o3, k3 := setupDuchy("")
	MustCard("count").PlayAction(p3, o3, k3)
	if p3.Cards["duchy"] != 1 || p3.Coins != 0 || p3.Hand["gold"] != 1 || len(p3.Deck) == 0 || p3.Deck[0] != "silver" {
		t.Fatalf("default count duchy branch changed: cards=%v coins=%d hand=%v deck=%v", p3.Cards, p3.Coins, p3.Hand, p3.Deck)
	}

	// Second-choice override "coins": unknown to the first switch (so
	// the legacy topdeck cascade runs), then +$3 instead of a Duchy.
	p4, o4, k4 := setupDuchy("coins")
	MustCard("count").PlayAction(p4, o4, k4)
	if p4.Cards["duchy"] != 0 || p4.Coins != 3 || p4.Hand["gold"] != 1 || len(p4.Deck) == 0 || p4.Deck[0] != "silver" {
		t.Fatalf("count coins override: cards=%v coins=%d hand=%v deck=%v", p4.Cards, p4.Coins, p4.Hand, p4.Deck)
	}
}

// Wave-5B: Storeroom amounts are ChooseAmount("storeroom", ...) for
// both rounds (same entry supplies both — see the card comment).
// Defaults are the junk counts; overrides follow the chosen amount.
func TestDarkAgesStoreroomChoicePolicy(t *testing.T) {
	setup := func(amount int, override bool) (*Player, *Player, *Kingdom) {
		p, o, k := newTestPlayers()
		if override {
			p.Priorities.AmountPriority = []AmountChoice{{CardCondition: CardCondition{CardID: "storeroom", Condition: always()}, Amount: amount}}
		}
		p.Hand["estate"] = 2
		p.Hand["silver"] = 1
		p.Cards["estate"] = 2
		p.Cards["silver"] = 1
		p.Deck = obsDeckOf("copper", 10)
		return p, o, k
	}

	// Default: discard both junk Estates, draw 2 Coppers, then no
	// junk remains in hand for the coins round.
	p, o, k := setup(0, false)
	MustCard("storeroom").PlayAction(p, o, k)
	if p.Buys != 1 || p.Coins != 0 || p.Hand["estate"] != 0 || p.Hand["silver"] != 1 || p.Hand["copper"] != 2 || countID(p.Discard, "estate") != 2 {
		t.Fatalf("default storeroom changed: buys=%d coins=%d hand=%v discard=%v", p.Buys, p.Coins, p.Hand, p.Discard)
	}

	// Override amount=0: discard nothing in either round.
	p2, o2, k2 := setup(0, true)
	MustCard("storeroom").PlayAction(p2, o2, k2)
	if p2.Buys != 1 || p2.Coins != 0 || p2.Hand["estate"] != 2 || p2.Hand["silver"] != 1 || p2.Hand["copper"] != 0 || len(p2.Discard) != 0 || len(p2.Deck) != 10 {
		t.Fatalf("storeroom amount=0 override: buys=%d coins=%d hand=%v discard=%v deckLen=%d", p2.Buys, p2.Coins, p2.Hand, p2.Discard, len(p2.Deck))
	}

	// Override amount=1: same entry drives both rounds — discard 1
	// Estate and draw 1, then discard the other Estate for +$1.
	p3, o3, k3 := setup(1, true)
	MustCard("storeroom").PlayAction(p3, o3, k3)
	if p3.Coins != 1 || p3.Hand["estate"] != 0 || p3.Hand["silver"] != 1 || p3.Hand["copper"] != 1 || countID(p3.Discard, "estate") != 2 {
		t.Fatalf("storeroom amount=1 override: coins=%d hand=%v discard=%v", p3.Coins, p3.Hand, p3.Discard)
	}

	// Override amount=3 with only 1 junk: junk-first, then the
	// remaining discards via chooseDiscardCard; same amount again
	// in the coins round (discarding the 3 drawn Coppers).
	p4, o4, k4 := newTestPlayers()
	p4.Priorities.AmountPriority = []AmountChoice{{CardCondition: CardCondition{CardID: "storeroom", Condition: always()}, Amount: 3}}
	for _, id := range []string{"estate", "silver", "gold", "copper"} {
		p4.Hand[id] = 1
		p4.Cards[id] = 1
	}
	p4.Deck = obsDeckOf("copper", 10)
	MustCard("storeroom").PlayAction(p4, o4, k4)
	if p4.Buys != 1 || p4.Coins != 3 || p4.Hand["gold"] != 1 || p4.Hand["copper"] != 0 || p4.Hand["silver"] != 0 || p4.Hand["estate"] != 0 {
		t.Fatalf("storeroom amount=3 override: buys=%d coins=%d hand=%v", p4.Buys, p4.Coins, p4.Hand)
	}
	if countID(p4.Discard, "estate") != 1 || countID(p4.Discard, "silver") != 1 || countID(p4.Discard, "copper") != 4 {
		t.Fatalf("storeroom amount=3 discard pile: %v", p4.Discard)
	}
}

// Wave-5B: Squire is ChooseMode("squire", ...) over
// "actions"/"buys"/"silver" with the old Actions->Buys->Silver
// heuristic as default.
func TestDarkAgesSquireChoicePolicy(t *testing.T) {
	// Default with Actions and Buys available: Silver branch.
	p, o, k := newTestPlayers()
	p.Actions = 1
	p.Buys = 1
	MustCard("squire").PlayAction(p, o, k)
	if p.Coins != 1 || p.Actions != 1 || p.Buys != 1 || p.Cards["silver"] != 1 {
		t.Fatalf("default squire (actions&buys) must gain silver: coins=%d actions=%d buys=%d silver=%d", p.Coins, p.Actions, p.Buys, p.Cards["silver"])
	}

	// Default with no Actions: +2 Actions branch.
	p2, o2, k2 := newTestPlayers()
	MustCard("squire").PlayAction(p2, o2, k2)
	if p2.Coins != 1 || p2.Actions != 2 || p2.Buys != 0 || p2.Cards["silver"] != 0 {
		t.Fatalf("default squire (no actions) must give +2 actions: coins=%d actions=%d buys=%d silver=%d", p2.Coins, p2.Actions, p2.Buys, p2.Cards["silver"])
	}

	// Override "actions" even though the default would take Silver.
	p3, o3, k3 := newTestPlayers()
	p3.Priorities.ModePriority = []ModeChoice{{CardCondition: CardCondition{CardID: "squire", Condition: always()}, Mode: "actions"}}
	p3.Actions = 1
	p3.Buys = 1
	MustCard("squire").PlayAction(p3, o3, k3)
	if p3.Coins != 1 || p3.Actions != 3 || p3.Buys != 1 || p3.Cards["silver"] != 0 {
		t.Fatalf("squire actions override: coins=%d actions=%d buys=%d silver=%d", p3.Coins, p3.Actions, p3.Buys, p3.Cards["silver"])
	}
}

// Wave-5B: Catacombs is ChooseMode("catacombs", ...) over
// "hand"/"discard_draw" with the weak-reveal heuristic as default.
func TestDarkAgesCatacombsChoicePolicy(t *testing.T) {
	deck := func() []string { return []string{"silver", "gold", "copper", "copper", "copper", "copper"} }

	// Default: no weak revealed card -> all three into hand.
	p, o, k := newTestPlayers()
	p.Deck = deck()
	MustCard("catacombs").PlayAction(p, o, k)
	if p.Hand["silver"] != 1 || p.Hand["gold"] != 1 || p.Hand["copper"] != 1 || len(p.Discard) != 0 || len(p.Deck) != 3 {
		t.Fatalf("default catacombs must take revealed into hand: hand=%v discard=%v deckLen=%d", p.Hand, p.Discard, len(p.Deck))
	}

	// Override "discard_draw": discard the revealed three, draw 3.
	p2, o2, k2 := newTestPlayers()
	p2.Priorities.ModePriority = []ModeChoice{{CardCondition: CardCondition{CardID: "catacombs", Condition: always()}, Mode: "discard_draw"}}
	p2.Deck = deck()
	MustCard("catacombs").PlayAction(p2, o2, k2)
	if countID(p2.Discard, "silver") != 1 || countID(p2.Discard, "gold") != 1 || countID(p2.Discard, "copper") != 1 || p2.Hand["copper"] != 3 || p2.Hand["silver"] != 0 || p2.Hand["gold"] != 0 {
		t.Fatalf("catacombs discard_draw override: hand=%v discard=%v", p2.Hand, p2.Discard)
	}
}

// Wave-5B: Graverobber is ChooseMode("graverobber", ...) over
// "gain_trash"/"trash_gain" with gain-from-trash as the default
// preference when a trash pick exists.
func TestDarkAgesGraverobberChoicePolicy(t *testing.T) {
	// Default: a $3-$6 trash pick exists -> gain it onto the deck.
	p, o, k := newTestPlayers()
	k.AddTrash("silver", 1)
	p.Deck = []string{"copper"}
	MustCard("graverobber").PlayAction(p, o, k)
	if k.Trash["silver"] != 0 || p.Cards["silver"] != 1 || len(p.Deck) != 2 || p.Deck[0] != "silver" {
		t.Fatalf("default graverobber must gain trash pick onto deck: trash=%d silverCards=%d deck=%v", k.Trash["silver"], p.Cards["silver"], p.Deck)
	}

	// Override "trash_gain": trash the Village and gain up to $6
	// (Gold via the test buy priorities); the trash Silver stays.
	p2, o2, k2 := newTestPlayers()
	p2.Priorities.ModePriority = []ModeChoice{{CardCondition: CardCondition{CardID: "graverobber", Condition: always()}, Mode: "trash_gain"}}
	k2.AddTrash("silver", 1)
	p2.Hand["village"] = 1
	p2.Cards["village"] = 1
	MustCard("graverobber").PlayAction(p2, o2, k2)
	if p2.Hand["village"] != 0 || k2.Trash["village"] != 1 || k2.Trash["silver"] != 1 || p2.Cards["gold"] != 1 || countID(p2.Discard, "gold") != 1 {
		t.Fatalf("graverobber trash_gain override: hand=%v trash=%v cards=%v discard=%v", p2.Hand, k2.Trash, p2.Cards, p2.Discard)
	}
}

// Wave-5B: Ironmonger's discard-the-revealed may is MayDo with the
// old junk-type heuristic as defaultAllow.
func TestDarkAgesIronmongerChoicePolicy(t *testing.T) {
	setup := func(deny bool) (*Player, *Player, *Kingdom) {
		p, o, k := newTestPlayers()
		if deny {
			p.Priorities.MayPriority = []CardCondition{{CardID: "ironmonger", Condition: neverCond()}}
		}
		// Draw the Copper, reveal the Estate (Victory: draws the last
		// Copper too), then the may decision applies to the Estate.
		p.Deck = []string{"copper", "estate", "copper"}
		return p, o, k
	}

	// Default: discard the revealed Estate.
	p, o, k := setup(false)
	MustCard("ironmonger").PlayAction(p, o, k)
	if countID(p.Discard, "estate") != 1 || len(p.Deck) != 0 || p.Hand["copper"] != 2 || p.Actions != 1 {
		t.Fatalf("default ironmonger must discard revealed estate: discard=%v deck=%v hand=%v actions=%d", p.Discard, p.Deck, p.Hand, p.Actions)
	}

	// Deny: put the Estate back on top instead.
	p2, o2, k2 := setup(true)
	MustCard("ironmonger").PlayAction(p2, o2, k2)
	if countID(p2.Discard, "estate") != 0 || len(p2.Deck) != 1 || p2.Deck[0] != "estate" || p2.Hand["copper"] != 2 {
		t.Fatalf("denied ironmonger must topdeck revealed estate: discard=%v deck=%v hand=%v", p2.Discard, p2.Deck, p2.Hand)
	}
}
